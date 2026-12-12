const read = () => location.hash.replace(/^#/, '') || '/import'

export const route = $state({ path: read() })

window.addEventListener('hashchange', () => {
  route.path = read()
})

export function go(path) {
  location.hash = path
}
