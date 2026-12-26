// Loaded before main.ts in the mobile build only (vite.config.ts): puts
// the Go core in the place of the Wails runtime. See bridge.ts.
import { bindings, Events, runtime, type NativeBridge } from './bridge'

const w = window as unknown as {
  Capacitor?: NativeBridge
  go?: unknown
  runtime?: unknown
}

if (w.Capacitor) {
  w.go = { app: { App: bindings(w.Capacitor) } }
  w.runtime = runtime(w.Capacitor, new Events())
} else {
  console.error('davish: no Capacitor bridge; the app runs as a browser preview')
}
