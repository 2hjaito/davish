// What each command does right now, handed in by whoever can do it, and
// the one dispatcher that turns a key press into a run of it.
import { onDestroy } from 'svelte'

import { buildMenus } from '../shell/menuModel.svelte'
import { PerWindow, type MenuItem } from '../shell/menus.svelte'
import { servers } from '../stores/servers.svelte'
import { getWindowContext } from '../wm/context'
import { wm } from '../wm/windowManager.svelte'
import { bindings } from './bindings.svelte'
import type { CommandDef } from './commands'
import { candidates, type KeyContext } from './dispatch'
import { codeChar, currentOS, keyFromEvent } from './keys'

/** Runs a command; one with when() applies only while when() is true. */
export type Handler = (() => void) | { run: () => void; when: () => boolean }

type Handlers = Record<string, Handler>

/**
 * One call's handlers. Each call gets its own, so removing it never takes
 * away another call's, even with the same handlers object.
 */
interface Registration {
  handlers: Handlers
}

const byWindow = new PerWindow<Registration>()
const byElement = new WeakMap<Element, Registration[]>()
let globals: Registration[] = []

/**
 * Handles commands for winId while it is the focused window, and returns
 * what stops it. useCommands does this for a component of a window.
 */
export function trackCommands(winId: string, handlers: Handlers): () => void {
  return byWindow.add(winId, { handlers })
}

/**
 * Handles commands while this component's window is focused, until the
 * component goes. Call it during component setup, inside a window.
 */
export function useCommands(handlers: Handlers): void {
  const { win } = getWindowContext()
  onDestroy(trackCommands(win.id, handlers))
}

/**
 * Handles commands for keys pressed inside el (a terminal view), in any
 * window, and returns what stops it.
 */
export function attachCommands(el: Element, handlers: Handlers): () => void {
  const r: Registration = { handlers }
  byElement.set(el, [...(byElement.get(el) ?? []), r])
  return () => {
    const rest = (byElement.get(el) ?? []).filter((x) => x !== r)
    if (rest.length) byElement.set(el, rest)
    else byElement.delete(el)
  }
}

/** Handles commands whatever is focused, and returns what stops it. */
export function registerGlobalCommands(handlers: Handlers): () => void {
  const r: Registration = { handlers }
  globals = [...globals, r]
  return () => {
    globals = globals.filter((x) => x !== r)
  }
}

/** The event's target, when it is an element. */
function elementOf(e: Event): Element | null {
  const t = e.target as Partial<Element> | null
  return t && typeof t.closest === 'function' ? (t as Element) : null
}

function isTextField(el: Element): boolean {
  return (
    el.tagName === 'INPUT' ||
    el.tagName === 'TEXTAREA' ||
    (el as Partial<HTMLElement>).isContentEditable === true
  )
}

/**
 * True when e was pressed with AltGr and typed a character its key does not
 * type alone: German AltGr+Q's @, Polish AltGr+S's ś. Windows reports the
 * left Ctrl and Alt as AltGr too, and Ctrl+Alt+S types s.
 */
function typedWithAltGraph(e: KeyboardEvent): boolean {
  if (!(e.getModifierState?.('AltGraph') ?? false)) return false
  return e.key.length === 1 && e.key.toLowerCase() !== codeChar(e.code)
}

/** Where e was pressed. Reads the event only, of any type. */
export function contextOf(e: KeyboardEvent): KeyContext {
  const el = elementOf(e)
  const win = wm.focused(servers.activeId)
  return {
    os: currentOS(),
    app: win?.appId ?? null,
    inTerminal: !!el?.closest('.xterm'),
    inTextField: !!el && isTextField(el),
    handled: e.defaultPrevented,
    // Native dialogs and popup menus only; role="dialog" overlays (Spotlight,
    // Launchpad, snippet palette) keep their app commands.
    inModal: !!el?.closest('dialog[open], [role="menu"]'),
    // Window.svelte marks its element with the window's id.
    inFocusedWindow: !!win && !!el?.closest(`[data-window="${win.id}"]`),
    altGraph: typedWithAltGraph(e),
  }
}

/** What runs id in registrations, the last added first; null when none applies. */
function runnerIn(registrations: readonly Registration[], id: string): (() => void) | null {
  for (let i = registrations.length - 1; i >= 0; i--) {
    const h = registrations[i]?.handlers[id]
    if (!h) continue
    if (typeof h === 'function') return h
    if (h.when()) return () => h.run()
  }
  return null
}

/**
 * What runs id for a key pressed on el: a handler attached to el or its
 * nearest ancestor, the focused window's, its enabled menu item, a global
 * handler. null when none applies.
 */
function runnerFor(id: string, el: Element | null, menu: () => MenuItem[]): (() => void) | null {
  for (let n = el; n; n = n.parentElement) {
    const run = runnerIn(byElement.get(n) ?? [], id)
    if (run) return run
  }
  const win = wm.focused(servers.activeId)
  const run = win && runnerIn(byWindow.of(win.id), id)
  if (run) return run
  const item = menu().find((it) => it.command === id && !it.disabled)
  if (item) return () => item.run()
  return runnerIn(globals, id)
}

/**
 * The command e runs and what runs it, or null when the key is not for
 * Davish. Runs nothing, so it may look at any key event.
 */
export function resolveCommand(e: KeyboardEvent): { command: CommandDef; run: () => void } | null {
  const ctx = contextOf(e)
  const key = keyFromEvent(e, ctx.os)
  if (!key) return null
  const el = elementOf(e)
  // Built once, and only when a candidate gets that far.
  let items: MenuItem[] | undefined
  const menu = () =>
    (items ??= buildMenus()
      .flatMap((m) => m.items)
      .filter((it) => it !== null))
  for (const command of candidates(key, ctx, (k) => bindings.commandsWith(k))) {
    const run = runnerFor(command.id, el, menu)
    if (run) return { command, run }
  }
  return null
}

/** What e runs, or null when the key is not for Davish. Runs nothing. */
export function resolve(e: KeyboardEvent): (() => void) | null {
  return resolveCommand(e)?.run ?? null
}

/** Runs what e resolves to and prevents its default; false when nothing ran. */
export function dispatchKey(e: KeyboardEvent): boolean {
  const run = resolve(e)
  if (!run) return false
  e.preventDefault()
  run()
  return true
}
