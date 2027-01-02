// The page in front of Davish: sets the first password, asks for it, or
// changes it. The token it gets stays in this tab's storage and not in a
// cookie: every port of localhost shares those.
const KEY = 'davish-token'
const MIN = 8
const $ = (id) => document.getElementById(id)
const form = document.querySelector('form')
const submit = form.querySelector('button')

const VIEWS = {
  create: {
    title: 'Set a password for Davish',
    text: `It opens Davish and encrypts the server passwords you save. At least ${MIN} characters. Keep it somewhere safe: it cannot be recovered.`,
    button: 'Set password',
  },
  enter: { title: 'Open Davish', text: 'Type your Davish password.', button: 'Open', other: 'Change password' },
  change: {
    title: 'Change the password',
    text: `At least ${MIN} characters. Saved server passwords stay. Other open tabs have to sign in again.`,
    button: 'Change password',
    other: 'Back',
  },
}
const ERRORS = {
  short: `The password needs at least ${MIN} characters.`,
  wrong: 'That password is not right.',
  exists: 'A password was already set. Type it to open Davish.',
  damaged: 'The password file is damaged or was written by another version of Davish.',
  failed: 'Davish could not do that. See: docker logs <container>',
}

let view

function show(name) {
  view = name
  const v = VIEWS[name]
  $('title').textContent = v.title
  $('text').textContent = v.text
  submit.textContent = v.button
  $('current').hidden = name === 'create'
  $('current').querySelector('span').textContent = name === 'change' ? 'Current password' : 'Password'
  $('next').hidden = $('again').hidden = name === 'enter'
  $('next').querySelector('span').textContent = name === 'create' ? 'Password' : 'New password'
  $('more').hidden = name === 'create'
  $('switch').textContent = v.other ?? ''
  form.reset()
  fail('')
  document.querySelector('main').hidden = false
  form.elements[name === 'create' ? 'new' : 'password'].focus()
}

function fail(text) {
  $('error').textContent = text
  $('error').hidden = !text
}

async function ask(url, body) {
  try {
    const res = await fetch(url, body && { method: 'POST', body: JSON.stringify(body) })
    return await res.json()
  } catch {
    return { error: 'failed' }
  }
}

const message = (a) =>
  a.error === 'wait' ? `Too many wrong passwords. Try again in ${a.wait} s.` : (ERRORS[a.error] ?? ERRORS.failed)

$('switch').addEventListener('click', () => show(view === 'enter' ? 'change' : 'enter'))

form.addEventListener('submit', async (e) => {
  e.preventDefault()
  const password = form.elements.password.value
  const next = form.elements.new.value
  if (view !== 'enter') {
    // Counted as Go counts them, by code point.
    if ([...next].length < MIN) return fail(ERRORS.short)
    if (next !== form.elements.again.value) return fail('The two passwords are not the same.')
  }
  submit.disabled = true
  fail('')
  const body = { create: { new: next }, enter: { password }, change: { password, new: next } }[view]
  const a = await ask(view === 'change' ? '/api/password' : '/api/session', body)
  submit.disabled = false
  if (a.token) {
    sessionStorage.setItem(KEY, a.token)
    return location.replace('/')
  }
  if (a.error === 'exists') show('enter')
  fail(message(a))
})

const state = await ask('/api/session')
show(state.new ? 'create' : 'enter')
if (state.error) fail(message(state))
else if (location.hash === '#refused' && !state.new) fail('Davish was restarted or its password was changed. Sign in again.')
