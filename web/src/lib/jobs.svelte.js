import { api } from './api.js'
import { uploadFile, withoutJunk } from './upload.js'
import { canAdd } from './album.js'

const PARALLEL = 3

export const store = $state({ jobs: [], batches: [], error: '', loaded: false })

let source = null

export async function loadJobs() {
  try {
    store.jobs = await api('GET', '/jobs')
    store.loaded = true
  } catch (e) {
    store.error = e.message
  }
}

function upsert(job) {
  const i = store.jobs.findIndex((j) => j.id === job.id)
  if (i >= 0) store.jobs[i] = job
  else store.jobs = [job, ...store.jobs]
}

export function connect() {
  if (source) return () => {}
  loadJobs()
  const open = () => {
    source = new EventSource('/api/v1/events')
    source.addEventListener('job', (e) => upsert(JSON.parse(e.data)))
    source.addEventListener('job_deleted', (e) => {
      const { id } = JSON.parse(e.data)
      store.jobs = store.jobs.filter((j) => j.id !== id)
    })
    source.onerror = () => {
      if (source.readyState === EventSource.CLOSED) {
        source = null
        setTimeout(open, 3000)
      }
    }
  }
  open()
  return () => {
    source?.close()
    source = null
  }
}

export async function removeJob(job) {
  try {
    await api('DELETE', '/jobs/' + job.id)
    store.jobs = store.jobs.filter((j) => j.id !== job.id)
  } catch (e) {
    store.error = e.message
  }
}

function describe(files) {
  const tops = new Set(files.map((f) => f.path.split('/')[0]))
  return tops.size === 1 ? [...tops][0] : `${files.length} files`
}

let lastBatch = 0

export async function startUpload(files) {
  files = withoutJunk(files)
  if (!files.length) return
  store.error = ''
  store.batches.unshift({
    id: ++lastBatch,
    label: describe(files),
    total: files.reduce((n, f) => n + f.file.size, 0),
    sent: files.map(() => 0),
    done: 0,
    count: files.length,
    error: '',
  })
  const batch = store.batches[0]
  const ids = new Array(files.length)
  let next = 0
  const worker = async () => {
    while (next < files.length) {
      const i = next++
      ids[i] = await uploadFile(files[i], (sent) => (batch.sent[i] = sent))
      batch.sent[i] = files[i].file.size
      batch.done++
    }
  }
  try {
    await Promise.all(Array.from({ length: Math.min(PARALLEL, files.length) }, worker))
    upsert(await api('POST', '/jobs', { uploads: ids }))
    store.batches = store.batches.filter((b) => b.id !== batch.id)
  } catch (e) {
    batch.error = e.message || 'The upload failed.'
  }
}

export const isFinished = (j) => j.state === 'done'
export const waitingAlbums = () =>
  store.jobs.filter((j) => !isFinished(j)).reduce((n, j) => n + j.albums.filter(canAdd).length, 0)
