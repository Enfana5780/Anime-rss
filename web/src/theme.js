export const THEME_STORAGE_KEY = 'animerss-theme'

export function normalizeTheme(value) {
  return value === 'dark' ? 'dark' : 'light'
}

export function applyTheme(value) {
  const theme = normalizeTheme(value)
  const root = document.documentElement
  root.dataset.theme = theme
  root.classList.toggle('dark', theme === 'dark')
  try {
    localStorage.setItem(THEME_STORAGE_KEY, theme)
  } catch {
    // localStorage can be unavailable in restricted browsing contexts.
  }
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) {
    meta.setAttribute('content', theme === 'dark' ? '#080f1c' : '#f2f8ff')
  }
  return theme
}

export function cachedTheme() {
  try {
    return normalizeTheme(localStorage.getItem(THEME_STORAGE_KEY))
  } catch {
    return 'light'
  }
}
