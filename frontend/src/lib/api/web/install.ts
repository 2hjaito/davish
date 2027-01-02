// Loaded before main.ts in the web build only (vite.config.ts): puts the
// calls to cmd/davish-web in the place of the Wails runtime. See bridge.ts.
import { WebBridge } from './bridge'

const KEY = 'davish-token'

// The link Davish prints carries the token after the #, which the browser
// never sends. It moves to this tab's storage and out of the address bar,
// and not to a cookie: every port of localhost shares those.
const given = /^#token=([\w-]+)$/.exec(location.hash)?.[1]
if (given) {
  sessionStorage.setItem(KEY, given)
  history.replaceState(null, '', location.pathname)
}
const token = sessionStorage.getItem(KEY)

/** Without #app, main.ts stops before it draws anything. */
function signIn(why: string) {
  sessionStorage.removeItem(KEY)
  document.getElementById('app')?.remove()
  location.replace(`/signin${why}`)
}

if (token) {
  const bridge = new WebBridge(token, {
    refused: () => signIn('#refused'),
    reset: () => location.reload(),
  })
  const w = window as unknown as { go?: unknown; runtime?: unknown }
  w.go = { app: { App: bridge.bindings() } }
  w.runtime = bridge.runtime()
  void bridge.listen()
} else {
  signIn('')
}
