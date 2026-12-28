// The phone app's stand-in for the Wails runtime (ADR 0050). The mobile
// build (vite --mode mobile) loads install.ts before main.ts; it puts
// window.go.app.App and window.runtime in place, so the generated
// wailsjs modules and lib/api run unchanged and call the Go core
// (cmd/mobilecore) through the Capacitor plugin DavishCore instead of Wails.
// The desktop build never includes this file.

/** The part of window.Capacitor (its native bridge) this file uses. */
export interface NativeBridge {
  nativePromise(plugin: string, method: string, options: unknown): Promise<unknown>
  addListener(plugin: string, event: string, callback: (data: unknown) => void): unknown
}

export const PLUGIN = 'DavishCore'

/** The event Android's Back button becomes (lib/api/mobile/system.ts). */
export const BACK_EVENT = 'mobile:back'

/** The event text shared from another app becomes, with the text. */
export const SHARE_EVENT = 'mobile:share'

/** The event files shared from another app become, with their paths here. */
export const SHARE_FILES_EVENT = 'mobile:shareFiles'

/** The event a launcher shortcut becomes, with the app it opens. */
export const OPEN_EVENT = 'mobile:open'

/** The event a change of the phone's default network becomes. */
export const NETWORK_EVENT = 'mobile:network'

/** The event a davish:// link becomes, with the link (lib/deeplink.svelte.ts). */
export const LINK_EVENT = 'mobile:link'

/** The event a tapped alert notification becomes, with its id and server. */
export const OPEN_ALERT_EVENT = 'mobile:openAlert'

type Callback = (...data: unknown[]) => void
interface Listener {
  callback: Callback
  /** Calls left; -1 for no limit. */
  left: number
}

/**
 * The events from Go, kept per name the way the Wails runtime keeps them:
 * a listener can be limited to a number of calls and removed by the
 * function it got back.
 */
export class Events {
  private listeners = new Map<string, Listener[]>()

  on(name: string, callback: Callback, max: number): () => void {
    const l: Listener = { callback, left: max }
    this.listeners.set(name, [...(this.listeners.get(name) ?? []), l])
    return () => this.remove(name, l)
  }

  off(...names: string[]) {
    for (const n of names) this.listeners.delete(n)
  }

  offAll() {
    this.listeners.clear()
  }

  emit(name: string, ...data: unknown[]) {
    for (const l of this.listeners.get(name) ?? []) {
      if (l.left > 0) l.left--
      if (l.left === 0) this.remove(name, l)
      try {
        l.callback(...data)
      } catch (e) {
        console.error(`event ${name}:`, e)
      }
    }
  }

  private remove(name: string, l: Listener) {
    const rest = (this.listeners.get(name) ?? []).filter((x) => x !== l)
    if (rest.length) this.listeners.set(name, rest)
    else this.listeners.delete(name)
  }
}

/** One event from the plugin: Go's payload as JSON text. */
interface NativeEvent {
  name: string
  payload: string
}

function isNativeEvent(d: unknown): d is NativeEvent {
  return (
    typeof d === 'object' &&
    d !== null &&
    typeof (d as NativeEvent).name === 'string' &&
    typeof (d as NativeEvent).payload === 'string'
  )
}

/**
 * Calls the binding method with args. Like Wails, a failed call rejects
 * with an Error whose message is the {code,message} JSON lib/api/errors.ts
 * reads.
 */
export async function call(
  native: NativeBridge,
  method: string,
  args: unknown[],
): Promise<unknown> {
  let res: unknown
  try {
    res = await native.nativePromise(PLUGIN, 'call', { method, args: JSON.stringify(args) })
  } catch (e) {
    throw new Error(e instanceof Error ? e.message : String(e), { cause: e })
  }
  const text = (res as { result?: unknown } | null)?.result
  return typeof text === 'string' && text !== '' ? JSON.parse(text) : null
}

/** window.go.app.App: every name is a binding. */
export function bindings(
  native: NativeBridge,
): Record<string, (...args: unknown[]) => Promise<unknown>> {
  return new Proxy(
    {},
    {
      get: (_t, name) =>
        typeof name === 'string' ? (...args: unknown[]) => call(native, name, args) : undefined,
    },
  )
}

/**
 * window.runtime: the part of the Wails runtime lib/api uses. Window
 * controls and file drops do nothing on a phone.
 */
export function runtime(native: NativeBridge, events: Events) {
  native.addListener(PLUGIN, 'event', (d) => {
    if (!isNativeEvent(d)) return
    let payload: unknown
    try {
      payload = JSON.parse(d.payload)
    } catch {
      return
    }
    events.emit(d.name, payload)
  })
  // Android's Back button, for the phone's shell (system.ts).
  native.addListener(PLUGIN, 'back', () => events.emit(BACK_EVENT))
  native.addListener(PLUGIN, 'share', (d) => {
    const text = (d as { text?: unknown } | null)?.text
    if (typeof text === 'string') events.emit(SHARE_EVENT, text)
  })
  native.addListener(PLUGIN, 'shareFiles', (d) => {
    const paths = (d as { paths?: unknown } | null)?.paths
    if (Array.isArray(paths) && paths.every((p) => typeof p === 'string') && paths.length > 0)
      events.emit(SHARE_FILES_EVENT, paths)
  })
  native.addListener(PLUGIN, 'network', () => events.emit(NETWORK_EVENT))
  native.addListener(PLUGIN, 'link', (d) => {
    const url = (d as { url?: unknown } | null)?.url
    if (typeof url === 'string') events.emit(LINK_EVENT, url)
  })
  native.addListener(PLUGIN, 'openAlert', (d) => {
    const a = d as { id?: unknown; serverID?: unknown } | null
    if (typeof a?.id === 'string' && a.id)
      events.emit(OPEN_ALERT_EVENT, a.id, typeof a.serverID === 'string' ? a.serverID : '')
  })
  native.addListener(PLUGIN, 'open', (d) => {
    const app = (d as { app?: unknown } | null)?.app
    if (typeof app === 'string') events.emit(OPEN_EVENT, app)
  })
  const nothing = () => {}
  return {
    EventsOnMultiple: (name: string, cb: Callback, max: number) => events.on(name, cb, max),
    EventsOff: (...names: string[]) => events.off(...names),
    EventsOffAll: () => events.offAll(),
    EventsEmit: (name: string, ...data: unknown[]) => events.emit(name, ...data),
    // The phone's browser, not the webview: Davish's page stays as it was.
    BrowserOpenURL: (url: string) =>
      void native.nativePromise(PLUGIN, 'openUrl', { url }).catch(() => {}),
    // A webview may not read the clipboard (Android denies it): the plugin does.
    ClipboardGetText: () =>
      native
        .nativePromise(PLUGIN, 'clipboardRead', {})
        .then((r) => String((r as { text?: unknown } | null)?.text ?? '')),
    ClipboardSetText: (text: string) =>
      navigator.clipboard.writeText(text).then(
        () => true,
        () => false,
      ),
    OnFileDrop: nothing,
    OnFileDropOff: nothing,
    Quit: nothing,
    WindowMinimise: nothing,
    WindowToggleMaximise: nothing,
    WindowIsMaximised: () => Promise.resolve(false),
    WindowSetBackgroundColour: nothing,
    LogPrint: nothing,
    LogTrace: nothing,
    LogDebug: nothing,
    LogInfo: nothing,
    LogWarning: nothing,
    LogError: nothing,
    LogFatal: nothing,
  }
}
