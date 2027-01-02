// The browser's stand-in for the Wails runtime (ADR 0061), as
// lib/api/mobile/bridge.ts is the phone's: cmd/davish-web serves the page,
// runs the calls as HTTP requests and streams the events. Only the web build
// (vite build --mode web) includes this file.
import { Events } from '../mobile/bridge'
import { collect, FILE_EVENT, onFileDrop, pick, PICK_EVENT, type PickAsk } from './files'

/** What the page may do when the server no longer takes its token. */
export interface Hooks {
  refused: () => void
  /** Events were lost: the page has to start over. */
  reset: () => void
}

/**
 * Bindings whose calls must arrive in the order they were made, by their
 * first argument. Requests go over several connections, so two keystrokes
 * sent together could swap.
 */
const ORDERED = new Set(['TermWrite', 'TermResize', 'TermClose'])

const RETRY_MS = 1000

/** Names a finished slow call (internal/webui/pending.go). */
const DONE_EVENT = 'web:done'

const internal = (message: string) => JSON.stringify({ code: 'INTERNAL', message })

export class WebBridge {
  readonly events = new Events()
  private token: string
  private hooks: Hooks
  private queues = new Map<string, Promise<unknown>>()
  /** Slow calls by id, and those whose event came before their 202 did. */
  private waiting = new Map<string, () => void>()
  private early = new Set<string>()
  /** The number of the last event seen; null before the stream opened. */
  private last: string | null = null
  private opened: () => void = () => {}
  private stopDrop: () => void = () => {}
  private ready = new Promise<void>((r) => (this.opened = r))

  constructor(token: string, hooks: Hooks) {
    this.token = token
    this.hooks = hooks
  }

  /** window.go.app.App: every name is a binding. */
  bindings(): Record<string, (...args: unknown[]) => Promise<unknown>> {
    return new Proxy(
      {},
      {
        get: (_t, name) =>
          typeof name === 'string' ? (...args: unknown[]) => this.call(name, args) : undefined,
      },
    )
  }

  call(method: string, args: unknown[]): Promise<unknown> {
    if (!ORDERED.has(method)) return this.send(method, args)
    const key = String(args[0])
    const turn = (this.queues.get(key) ?? Promise.resolve()).then(() => this.send(method, args))
    const settled = turn.catch(() => {})
    this.queues.set(key, settled)
    void settled.then(() => {
      if (this.queues.get(key) === settled) this.queues.delete(key)
    })
    return turn
  }

  /**
   * Like Wails, a failed call rejects with an Error whose message is the
   * {code,message} JSON lib/api/errors.ts reads.
   */
  private async send(method: string, args: unknown[]): Promise<unknown> {
    // An event the call causes must find the stream open.
    await this.ready
    const url = `/api/call/${encodeURIComponent(method)}`
    let res = await this.request(url, { method: 'POST', body: JSON.stringify(args) })
    if (res.status === 202) {
      // A slow call gives its connection back; an event says it is done.
      const id = await res.text()
      if (!this.early.delete(id)) await new Promise<void>((r) => this.waiting.set(id, r))
      res = await this.request(`/api/result/${id}`)
    }
    const text = await res.text()
    if (res.ok) return text === '' ? null : JSON.parse(text)
    throw new Error(res.status === 422 ? text : internal(text.trim()))
  }

  private request = async (url: string, init: RequestInit = {}): Promise<Response> => {
    let res: Response
    try {
      res = await fetch(url, { ...init, headers: { Authorization: `Bearer ${this.token}` } })
    } catch (e) {
      throw new Error(internal('Davish is not answering'), { cause: e })
    }
    if (res.status === 401) this.hooks.refused()
    return res
  }

  /** Reads the events for as long as the page is open. */
  async listen(): Promise<void> {
    for (;;) {
      try {
        const res = await fetch(
          this.last === null ? '/api/events' : `/api/events?after=${this.last}`,
          {
            headers: { Authorization: `Bearer ${this.token}` },
          },
        )
        if (res.status === 401) {
          this.hooks.refused()
          return
        }
        if (res.ok && res.body) await this.read(res.body)
      } catch {
        // The container stopped or is starting; ask again.
      }
      await new Promise((r) => setTimeout(r, RETRY_MS))
    }
  }

  private async read(body: ReadableStream<Uint8Array>): Promise<void> {
    const reader = body.getReader()
    const decoder = new TextDecoder()
    let buf = ''
    for (;;) {
      const { done, value } = await reader.read()
      if (done) return
      buf += decoder.decode(value, { stream: true })
      let end: number
      while ((end = buf.indexOf('\n\n')) >= 0) {
        this.take(buf.slice(0, end))
        buf = buf.slice(end + 2)
      }
    }
  }

  private take(block: string) {
    const f: Record<string, string> = {}
    for (const line of block.split('\n')) {
      const i = line.indexOf(': ')
      if (i > 0) f[line.slice(0, i)] = line.slice(i + 2)
    }
    if (!f.event || f.data === undefined) return
    if (f.event === 'reset') return this.hooks.reset()
    this.last = f.id ?? this.last
    if (f.event === 'hello') return this.opened()
    const data: unknown = JSON.parse(f.data)
    if (f.event === DONE_EVENT) return this.finish(String(data))
    if (f.event === PICK_EVENT) return pick(this.request, data as PickAsk)
    if (f.event === FILE_EVENT) return void collect(this.request, String(data)).catch(() => {})
    this.events.emit(f.event, data)
  }

  private finish(id: string) {
    const go = this.waiting.get(id)
    if (!go) return void this.early.add(id)
    this.waiting.delete(id)
    go()
  }

  /** window.runtime: the part of the Wails runtime lib/api uses. */
  runtime() {
    const nothing = () => {}
    const events = this.events
    return {
      EventsOnMultiple: (name: string, cb: (...d: unknown[]) => void, max: number) =>
        events.on(name, cb, max),
      EventsOff: (...names: string[]) => events.off(...names),
      EventsOffAll: () => events.offAll(),
      EventsEmit: (name: string, ...data: unknown[]) => events.emit(name, ...data),
      BrowserOpenURL: (url: string) => void window.open(url, '_blank', 'noopener,noreferrer'),
      ClipboardGetText: () => navigator.clipboard.readText(),
      ClipboardSetText: (text: string) =>
        navigator.clipboard.writeText(text).then(
          () => true,
          () => false,
        ),
      OnFileDrop: (cb: (x: number, y: number, paths: string[]) => void) => {
        this.stopDrop()
        this.stopDrop = onFileDrop(this.request, cb)
      },
      OnFileDropOff: () => this.stopDrop(),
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
}
