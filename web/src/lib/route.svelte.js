function read() {
  const [path, query = ''] = location.hash.replace(/^#/, '').split('?')
  return { path: path || '/import', query: new URLSearchParams(query) }
}

export const route = $state(read())

window.addEventListener('hashchange', () => {
  Object.assign(route, read())
})

export function go(path) {
  location.hash = path
}

export function dropQuery() {
  history.replaceState(null, '', '#' + route.path)
  route.query = new URLSearchParams()
}
