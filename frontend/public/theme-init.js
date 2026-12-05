// Runs before first paint to avoid a theme/direction flash. Loaded from <head>
// as a same-origin script, so the CSP (`script-src 'self'`) still holds.
;(function () {
  try {
    var root = document.documentElement

    // Theme: mirror useTheme()'s resolution (light | dark | system).
    var storedTheme = localStorage.getItem('passbookii.theme')
    var prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
    var isDark = storedTheme === 'dark' || ((storedTheme === 'system' || !storedTheme) && prefersDark)
    if (isDark) root.classList.add('dark')

    // Language direction: avoids an RTL flash before the app mounts.
    var lang = localStorage.getItem('passbookii.lang')
    if (!lang) {
      var nav = (navigator.languages && navigator.languages[0]) || navigator.language || ''
      if (/^ar/i.test(nav)) lang = 'ar'
    }
    if (lang) {
      root.lang = lang
      root.dir = lang === 'ar' ? 'rtl' : 'ltr'
    }
  } catch (e) {
    /* localStorage may be unavailable (private mode); ignore */
  }
})()
