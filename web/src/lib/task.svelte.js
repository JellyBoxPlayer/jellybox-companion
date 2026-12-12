export class Task {
  busy = $state(false)
  error = $state('')

  async run(fn) {
    this.busy = true
    this.error = ''
    try {
      await fn()
    } catch (e) {
      this.error = e.message
    } finally {
      this.busy = false
    }
  }
}
