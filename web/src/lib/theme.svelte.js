const KEY = 'jbx-theme'

function read() {
  try {
    return localStorage.getItem(KEY) === 'leica' ? 'leica' : 'oxblood'
  } catch {
    return 'oxblood'
  }
}

export const theme = $state({ id: read() })

export function setTheme(id) {
  theme.id = id
  document.documentElement.dataset.theme = id
  try {
    localStorage.setItem(KEY, id)
  } catch {}
}

export function toggleTheme() {
  setTheme(theme.id === 'leica' ? 'oxblood' : 'leica')
}
