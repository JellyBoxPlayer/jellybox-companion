import * as tus from 'tus-js-client'

const CHUNK = 32 * 1024 * 1024

export function uploadFile(entry, onProgress) {
  return new Promise((resolve, reject) => {
    const upload = new tus.Upload(entry.file, {
      endpoint: '/api/v1/uploads/',
      chunkSize: CHUNK,
      retryDelays: [0, 1000, 3000, 5000, 10000, 20000],
      removeFingerprintOnSuccess: true,
      headers: { 'X-Jellybox-Companion': '1' },
      metadata: {
        filename: entry.file.name,
        relativePath: entry.path,
        filetype: entry.file.type || 'application/octet-stream',
      },
      onProgress: (sent, total) => onProgress(sent, total),
      onError: (err) => reject(err),
      onSuccess: () => resolve(upload.url.split('/').filter(Boolean).pop()),
    })
    upload.findPreviousUploads().then((previous) => {
      if (previous.length) upload.resumeFromPreviousUpload(previous[0])
      upload.start()
    }, reject)
  })
}

export async function filesFromDrop(dataTransfer) {
  const items = [...(dataTransfer.items || [])]
  const entries = items.map((i) => i.webkitGetAsEntry?.()).filter(Boolean)
  if (!entries.length) {
    return [...dataTransfer.files].map((file) => ({ file, path: file.name }))
  }
  const out = []
  for (const entry of entries) await walk(entry, '', out)
  return out
}

async function walk(entry, prefix, out) {
  const path = prefix ? `${prefix}/${entry.name}` : entry.name
  if (entry.isFile) {
    const file = await new Promise((res, rej) => entry.file(res, rej))
    out.push({ file, path })
    return
  }
  if (!entry.isDirectory) return
  const reader = entry.createReader()
  for (;;) {
    const batch = await new Promise((res, rej) => reader.readEntries(res, rej))
    if (!batch.length) break
    for (const child of batch) await walk(child, path, out)
  }
}

export function filesFromInput(fileList) {
  return [...fileList].map((file) => ({ file, path: file.webkitRelativePath || file.name }))
}

const junk = /(^|\/)(\.DS_Store|Thumbs\.db|desktop\.ini|\._[^/]*)$/i

export function withoutJunk(files) {
  return files.filter((f) => !junk.test(f.path) && !f.path.startsWith('__MACOSX/'))
}
