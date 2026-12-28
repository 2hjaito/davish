import { load, save } from '../stores/persist'
import { clampRect, fitRect, type Rect, type SnapZone, zoneRect } from './geometry'
import { recentApps } from '../stores/recentApps.svelte'

export interface WindowState {
  id: string
  appId: string
  serverID: string
  title: string
  /**
   * Which window of its app on its server: 1 for the first, 2 for a second
   * one opened beside it (#557), and so on. The lowest free number is reused.
   */
  seq: number
  /** Normal (unsnapped, unmaximized) geometry. */
  rect: Rect
  /**
   * The size it was saved with, if the screen was too small to open it that
   * way — a cold start measures the window a moment later. refit() grows it
   * back when there is room; moving or resizing it drops this.
   */
  wanted?: Rect
  z: number
  minimized: boolean
  /** 'top' means maximized. */
  snap: SnapZone | null
  /** True briefly after a snap/maximize so geometry changes are animated. */
  animating: boolean
}

export interface OpenOptions {
  title: string
  size: { w: number; h: number }
  /** Preferred position when the app has no saved geometry. */
  at?: { x: number; y: number }
}

/** How an app's window looked when last used, to open it the same way. */
export interface SavedWindow {
  rect: Rect
  snap: SnapZone | null
}

/** One window of a server's layout, as it was left. */
export interface LayoutWindow {
  appId: string
  rect: Rect
  snap: SnapZone | null
  minimized: boolean
}

/** Older versions saved only the rect. */
function toSaved(v: Rect | SavedWindow): SavedWindow {
  return 'rect' in v ? v : { rect: v, snap: null }
}

/** Offset between windows opened one after another, like macOS. */
const CASCADE = 28

let nextId = 1
/** Slightly longer than --dur-slow so the CSS transition can finish. */
const ANIMATION_MS = 320

export class WindowManager {
  windows = $state<WindowState[]>([])
  area = $state<Rect>({ x: 0, y: 30, w: 1280, h: 670 })
  /** Everything under the menu bar, the Dock's place included: windows may go under it. */
  screen = $state<Rect>({ x: 0, y: 30, w: 1280, h: 670 })
  snapPreview = $state<Rect | null>(null)
  /** The outline that follows the pointer in the outline drag mode, until the window is put there. */
  dragOutline = $state<Rect | null>(null)
  /** True while a window is dragged in the simple mode: the desktop paints its light look. */
  dragLite = $state(false)

  /**
   * Geometry by app ("files") and by server and app ("s1/files"): a server
   * opens an app where it last had it, else where the app was last used.
   */
  #saved: Record<string, SavedWindow>
  /** The windows each server had open, back to front. */
  #layouts: Record<string, LayoutWindow[]>
  /** Apps whose windows belong in a layout; the rest need context to reopen. */
  #inLayout: (appId: string) => boolean = () => true
  /** Apps that may have more than one window on a server (#557). */
  #many: (appId: string) => boolean = () => false
  // Plain records: guards and timer handles are bookkeeping, not UI state.
  #guards: Record<string, () => boolean> = {}
  #animTimers: Record<string, ReturnType<typeof setTimeout>> = {}

  constructor(
    saved: Record<string, Rect | SavedWindow> = {},
    layouts: Record<string, LayoutWindow[]> = {},
  ) {
    this.#saved = Object.fromEntries(Object.entries(saved).map(([k, v]) => [k, toSaved(v)]))
    this.#layouts = layouts
  }

  #allowed: (appId: string, serverID: string) => boolean = () => true

  /**
   * Tells which apps may open on which server (a Windows server has no
   * Docker app). A blocked app never opens, whoever asks.
   */
  allowApp(pred: (appId: string, serverID: string) => boolean) {
    this.#allowed = pred
  }

  /** Tells which apps a server's layout keeps (see restoreLayout). */
  keepInLayout(pred: (appId: string) => boolean) {
    this.#inLayout = pred
  }

  /** Tells which apps may open a second window on the same server. */
  allowMany(pred: (appId: string) => boolean) {
    this.#many = pred
  }

  /** Whether appId may have more than one window on a server. */
  many(appId: string): boolean {
    return this.#many(appId)
  }

  /** Whether serverID ever had a layout saved, even an empty one. */
  hasLayout(serverID: string): boolean {
    return serverID in this.#layouts
  }

  /** The windows serverID had open when last seen, back to front. */
  layoutOf(serverID: string): readonly LayoutWindow[] {
    return this.#layouts[serverID] ?? []
  }

  /**
   * Reopens serverID's windows as they were left, unless the workspace
   * already has windows. options gives each app's title and size, or
   * undefined for an app that no longer exists. Returns how many opened.
   */
  restoreLayout(serverID: string, options: (appId: string) => OpenOptions | undefined): number {
    if (this.visible(serverID).length > 0) return 0
    let n = 0
    for (const l of this.layoutOf(serverID)) {
      const o = options(l.appId)
      if (!o || (this.isOpen(l.appId, serverID) && !this.#many(l.appId))) continue
      const w = this.open(l.appId, serverID, o)
      w.rect = fitRect(l.rect, this.area)
      if (w.rect.w !== l.rect.w || w.rect.h !== l.rect.h) w.wanted = { ...l.rect }
      else delete w.wanted
      w.snap = l.snap
      w.minimized = l.minimized
      n++
    }
    this.#saveLayout(serverID)
    return n
  }

  /** Effective on-screen geometry, accounting for snap and maximize. */
  frame(w: WindowState): Rect {
    // Clamped without storing it: a smaller OS window must not strand a window
    // off screen, and it returns to its place once there is room again.
    return w.snap ? zoneRect(w.snap, this.area) : clampRect(w.rect, this.area, this.screen)
  }

  /**
   * Gives back the size a window was saved with, for those that had to open
   * smaller: the desktop starts with a guess at its own size and is measured a
   * moment later, and without this a window saved at 1110×912 comes back at
   * 1110×664 on every cold start, until it is dragged again. A window the user
   * has moved or resized in the meantime is not touched.
   */
  refit() {
    for (const w of this.windows) {
      const wanted = w.wanted
      if (!wanted) continue
      const fit = fitRect(wanted, this.area)
      if (fit.w > w.rect.w || fit.h > w.rect.h) w.rect = fit
      if (fit.w === wanted.w && fit.h === wanted.h) w.wanted = undefined
    }
  }

  visible(serverID: string): WindowState[] {
    return this.windows.filter((w) => w.serverID === serverID)
  }

  focused(serverID: string): WindowState | undefined {
    let top: WindowState | undefined
    for (const w of this.windows) {
      if (w.serverID !== serverID || w.minimized) continue
      if (!top || w.z > top.z) top = w
    }
    return top
  }

  isOpen(appId: string, serverID: string): boolean {
    return this.windows.some((w) => w.appId === appId && w.serverID === serverID)
  }

  /** The app's frontmost window on this server, the one asks to the app go to. */
  front(appId: string, serverID: string): WindowState | undefined {
    let top: WindowState | undefined
    for (const w of this.windows) {
      if (w.appId !== appId || w.serverID !== serverID) continue
      if (!top || w.z > top.z) top = w
    }
    return top
  }

  /**
   * Focuses the app's frontmost window on this server, or opens one. Returns
   * the window, or undefined when the app may not open there.
   */
  reveal(appId: string, serverID: string, opts: OpenOptions): WindowState | undefined {
    // Every way the user opens an app comes through here; restored windows do not.
    recentApps.touch(appId)
    const existing = this.front(appId, serverID)
    if (existing) {
      this.focus(existing.id)
      return existing
    }
    if (!this.#allowed(appId, serverID)) return undefined
    return this.open(appId, serverID, opts)
  }

  /** Focuses the app's window on this server, or opens a new one. Returns true if opened. */
  openOrFocus(appId: string, serverID: string, opts: OpenOptions): boolean {
    const before = this.front(appId, serverID)
    const w = this.reveal(appId, serverID, opts)
    return !!w && w !== before
  }

  /**
   * The Dock's click on an app's icon: the app in front goes out of the way
   * (each of its windows on this server is minimized), an app whose windows
   * are all minimized comes back with all of them, and any other app is
   * focused or opened as openOrFocus does. Returns true if a window opened.
   */
  toggleApp(appId: string, serverID: string, opts: OpenOptions): boolean {
    const mine = this.windows.filter((w) => w.appId === appId && w.serverID === serverID)
    if (this.focused(serverID)?.appId === appId) {
      for (const w of mine) w.minimized = true
      this.#saveLayout(serverID)
      return false
    }
    if (mine.length > 0 && mine.every((w) => w.minimized)) {
      recentApps.touch(appId)
      // Back in their order, the one that was in front on top.
      for (const w of [...mine].sort((a, b) => a.z - b.z)) this.focus(w.id)
      return false
    }
    return this.openOrFocus(appId, serverID, opts)
  }

  /**
   * Opens another window of an app that may have several (#557), even when
   * one is open. Returns undefined for any other app.
   */
  openNew(appId: string, serverID: string, opts: OpenOptions): WindowState | undefined {
    if (!this.#many(appId) || !this.#allowed(appId, serverID)) return undefined
    recentApps.touch(appId)
    return this.open(appId, serverID, opts)
  }

  /**
   * Opens the app's window as it was last left (size, place, maximized or
   * snapped), otherwise at its default size in the middle of the screen.
   * Either way it starts fully on screen and does not cover a window of
   * this workspace at the exact same spot.
   */
  open(appId: string, serverID: string, opts: OpenOptions): WindowState {
    const saved = this.#saved[`${serverID}/${appId}`] ?? this.#saved[appId]
    const wanted = saved ? { ...saved.rect } : undefined
    let rect = fitRect(wanted ?? this.#defaultRect(opts), this.area)
    const taken = (r: Rect) =>
      this.visible(serverID).some((w) => w.rect.x === r.x && w.rect.y === r.y)
    for (let i = 0; i < 10 && taken(rect); i++) {
      rect = fitRect({ ...rect, x: rect.x + CASCADE, y: rect.y + CASCADE }, this.area)
    }
    const seq = this.#freeSeq(appId, serverID)
    const win: WindowState = {
      id: `w${nextId++}`,
      appId,
      serverID,
      // The first keeps the app's name; the next ones are told apart by number.
      title: seq === 1 ? opts.title : `${opts.title} ${seq}`,
      seq,
      rect,
      z: this.#topZ() + 1,
      minimized: false,
      snap: saved?.snap ?? null,
      animating: false,
    }
    // Opened smaller than it was left, because the screen is smaller right now:
    // it keeps the size it wanted for when there is room again.
    if (wanted && (wanted.w !== rect.w || wanted.h !== rect.h)) win.wanted = wanted
    this.windows.push(win)
    this.#saveLayout(serverID)
    // The pushed object is wrapped in a proxy; hand back that one, so changes
    // made through it show.
    return this.windows[this.windows.length - 1] ?? win
  }

  #freeSeq(appId: string, serverID: string): number {
    const used = this.windows
      .filter((w) => w.appId === appId && w.serverID === serverID)
      .map((w) => w.seq)
    let n = 1
    while (used.includes(n)) n++
    return n
  }

  #defaultRect(opts: OpenOptions): Rect {
    const { w, h } = opts.size
    return {
      x: opts.at?.x ?? Math.round(this.area.x + (this.area.w - w) / 2),
      y: opts.at?.y ?? Math.round(this.area.y + (this.area.h - h) / 2),
      w,
      h,
    }
  }

  /**
   * Closes the window. A guard registered by its app may keep it open (to
   * ask about unsaved work); the app then closes it with force.
   */
  close(id: string, { force = false } = {}) {
    if (!force && this.#guards[id]?.() === false) return
    delete this.#guards[id]
    const w = this.#get(id)
    if (w) this.#remember(w)
    this.windows = this.windows.filter((w) => w.id !== id)
    if (w) this.#saveLayout(w.serverID)
  }

  /** Lets an app veto closing its window: guard returns false to keep it. */
  guardClose(id: string, guard: () => boolean): () => void {
    this.#guards[id] = guard
    return () => {
      if (this.#guards[id] === guard) delete this.#guards[id]
    }
  }

  focus(id: string) {
    const w = this.#get(id)
    if (!w) return
    const changed = w.minimized || w.z !== this.#topZ()
    w.minimized = false
    if (w.z !== this.#topZ()) w.z = this.#topZ() + 1
    if (changed) this.#saveLayout(w.serverID)
  }

  minimize(id: string) {
    const w = this.#get(id)
    if (!w) return
    w.minimized = true
    this.#saveLayout(w.serverID)
  }

  toggleMaximize(id: string) {
    const w = this.#get(id)
    if (w) this.snap(id, w.snap === 'top' ? null : 'top')
  }

  /** Snaps with an animated transition between the old and new frame. */
  snap(id: string, zone: SnapZone | null) {
    const w = this.#get(id)
    if (!w || w.snap === zone) return
    w.snap = zone
    w.animating = true
    this.#remember(w)
    clearTimeout(this.#animTimers[id])
    this.#animTimers[id] = setTimeout(() => {
      const cur = this.#get(id)
      if (cur) cur.animating = false
    }, ANIMATION_MS)
  }

  /** Leaves snap/maximize keeping the current frame, e.g. before a resize. */
  unsnapInPlace(id: string) {
    const w = this.#get(id)
    if (!w?.snap) return
    w.rect = this.frame(w)
    w.snap = null
    w.animating = false
  }

  setRect(id: string, rect: Rect) {
    const w = this.#get(id)
    if (w) w.rect = rect
  }

  /** Persists the window's normal geometry for the next time its app opens. */
  commit(id: string) {
    const w = this.#get(id)
    if (!w) return
    delete w.wanted
    w.rect = clampRect(w.rect, this.area, this.screen)
    this.#remember(w)
  }

  /**
   * Leaves snap/maximize at the start of a drag, keeping the pointer at the
   * same relative spot on the title bar. Returns the new normal rect.
   */
  unsnapForDrag(id: string, px: number): Rect | undefined {
    const w = this.#get(id)
    if (!w?.snap) return w?.rect
    const f = this.frame(w)
    const ratio = (px - f.x) / f.w
    w.rect = { ...w.rect, x: Math.round(px - w.rect.w * ratio), y: f.y }
    w.snap = null
    w.animating = false
    return w.rect
  }

  #get(id: string) {
    return this.windows.find((w) => w.id === id)
  }

  #topZ() {
    return this.windows.reduce((m, w) => Math.max(m, w.z), 0)
  }

  #remember(w: WindowState) {
    const saved = { rect: { ...w.rect }, snap: w.snap }
    this.#saved[w.appId] = saved
    this.#saved[`${w.serverID}/${w.appId}`] = saved
    save('windows', this.#saved)
    this.#saveLayout(w.serverID)
  }

  #saveLayout(serverID: string) {
    const layout = this.visible(serverID)
      .filter((w) => this.#inLayout(w.appId))
      .sort((a, b) => a.z - b.z)
      .map((w) => ({ appId: w.appId, rect: { ...w.rect }, snap: w.snap, minimized: w.minimized }))
    const before = JSON.stringify(this.#layouts[serverID] ?? [])
    if (JSON.stringify(layout) === before) return
    this.#layouts[serverID] = layout
    save('layouts', this.#layouts)
  }
}

export const wm = new WindowManager(
  load<Record<string, Rect | SavedWindow>>('windows', {}),
  load<Record<string, LayoutWindow[]>>('layouts', {}),
)
