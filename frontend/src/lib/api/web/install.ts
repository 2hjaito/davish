// Loaded before main.ts in the web build only (vite.config.ts): puts the
// calls to cmd/davish-web in the place of the Wails runtime. See bridge.ts.
import { WebBridge } from './bridge'

const KEY = 'davish-token'

// Put there by the sign-in page (internal/webui/signin.js).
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
