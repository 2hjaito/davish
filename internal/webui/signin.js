const input = document.querySelector('input')
const error = document.getElementById('error')
// The page was sent back here because its token was refused.
if (location.hash === '#refused') error.hidden = false
document.querySelector('form').addEventListener('submit', (e) => {
  e.preventDefault()
  const text = input.value.trim()
  const code = text.includes('#token=') ? text.slice(text.indexOf('#token=') + 7) : text
  if (/^[\w-]{32,}$/.test(code)) location.replace('/#token=' + code)
  else error.hidden = false
})
