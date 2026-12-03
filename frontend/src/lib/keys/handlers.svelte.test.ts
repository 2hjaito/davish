import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Menu } from '../shell/menus.svelte'

// macOS, with the default keys: ⌘D downloads in Files, ⌘W closes a window,
// ⌘T opens a terminal tab.
vi.mock('../shell/platform', () => ({ isMac: true, isLinux: false }))
vi.mock('../stores/servers.svelte', () => ({ servers: { activeId: 's1' } }))
// What the menu bar holds; each test sets its own.
let menus: Menu[] = []
vi.mock('../shell/menuModel.svelte', () => ({ buildMenus: () => menus }))

const { wm } = await import('../wm/windowManager.svelte')
const { bindings } = await import('./bindings.svelte')
const {
  attachCommands,
  contextOf,
  dispatchKey,
  registerGlobalCommands,
  resolve,
  resolveCommand,
  trackCommands,
} = await import('./handlers.svelte')

/** Enough of a DOM element for contextOf and the walk up to attached handlers. */
interface FakeElement {
  tagName: string
  className: string
  role: string
  open: boolean
  isContentEditable: boolean
  /** data-window */
  window: string
  parentElement: FakeElement | null
  closest(selector: string): FakeElement | null
}

function element(
  tagName: string,
  parentElement: FakeElement | null = null,
  { className = '', isContentEditable = false, role = '', open = false, window = '' } = {},
): FakeElement {
  // The selectors contextOf asks for: a class, dialog[open], [role="x"],
  // [data-window="x"], and a comma list of those.
  const matches = (n: FakeElement, selector: string): boolean => {
    if (selector.startsWith('.')) return n.className.split(' ').includes(selector.slice(1))
    if (selector === 'dialog[open]') return n.tagName === 'DIALOG' && n.open
    const role = /^\[role="(.+)"\]$/.exec(selector)
    if (role) return n.role === role[1]
    const win = /^\[data-window="(.+)"\]$/.exec(selector)
    return !!win && n.window === win[1]
  }
  const closest = (selector: string): FakeElement | null => {
    const parts = selector.split(',').map((x) => x.trim())
    for (let n: FakeElement | null = el; n; n = n.parentElement)
      if (parts.some((x) => matches(n as FakeElement, x))) return n
    return null
  }
  const el: FakeElement = {
    tagName: tagName.toUpperCase(),
    className,
    role,
    open,
    isContentEditable,
    window,
    parentElement,
    closest,
  }
  return el
}

interface Press {
  target?: unknown
  defaultPrevented?: boolean
  /** The AltGraph modifier state. */
  altGraph?: boolean
  /** KeyboardEvent.key and code, when not the key string's letter or digit. */
  key?: string
  code?: string
}

/** A keydown for a key string such as 'cmd+d' (a letter or a digit unless key and code say). */
function press(
  key: string,
  { target = element('div'), defaultPrevented, altGraph, ...typed }: Press = {},
) {
  const mods = key.split('+')
  const k = mods.pop() ?? ''
  return {
    type: 'keydown',
    key: typed.key ?? k,
    code: typed.code ?? (/^[0-9]$/.test(k) ? `Digit${k}` : `Key${k.toUpperCase()}`),
    metaKey: mods.includes('cmd'),
    ctrlKey: mods.includes('ctrl'),
    altKey: mods.includes('alt'),
    shiftKey: mods.includes('shift'),
    target,
    defaultPrevented: defaultPrevented ?? false,
    getModifierState: (m: string) => m === 'AltGraph' && !!altGraph,
    preventDefault: vi.fn(),
  } as unknown as KeyboardEvent & { preventDefault: ReturnType<typeof vi.fn> }
}

const SIZE = { title: '', size: { w: 400, h: 300 } }

describe('the dispatcher', () => {
  const undo: (() => unknown)[] = []
  const track = (stop: () => unknown) => undo.push(stop)

  beforeEach(() => {
    menus = []
  })

  afterEach(async () => {
    while (undo.length) await undo.pop()?.()
    for (const w of [...wm.windows]) wm.close(w.id, { force: true })
  })

  it('runs the handler of the focused window only', () => {
    const one = wm.open('files', 's1', SIZE)
    const two = wm.open('files', 's1', SIZE)
    const ran: string[] = []
    track(trackCommands(one.id, { 'files.download': () => ran.push('one') }))
    track(trackCommands(two.id, { 'files.download': () => ran.push('two') }))

    expect(dispatchKey(press('cmd+d'))).toBe(true)
    wm.focus(one.id)
    expect(dispatchKey(press('cmd+d'))).toBe(true)
    expect(ran).toEqual(['two', 'one'])
  })

  it('gives a window handler that does not apply over to the menu item', () => {
    const win = wm.open('files', 's1', SIZE)
    const ran: string[] = []
    let selected = false
    track(
      trackCommands(win.id, {
        'files.download': { run: () => ran.push('window'), when: () => selected },
      }),
    )
    menus = [
      {
        id: 'app',
        label: 'Files',
        items: [{ label: 'Download', command: 'files.download', run: () => ran.push('menu') }],
      },
    ]

    dispatchKey(press('cmd+d'))
    selected = true
    dispatchKey(press('cmd+d'))
    expect(ran).toEqual(['menu', 'window'])
  })

  it('skips a disabled menu item', () => {
    const ran: string[] = []
    menus = [
      {
        id: 'file',
        label: 'File',
        items: [
          null,
          {
            label: 'Close window',
            command: 'global.closeWindow',
            run: () => ran.push('menu'),
            disabled: true,
          },
        ],
      },
    ]
    expect(resolve(press('cmd+w'))).toBeNull()

    track(registerGlobalCommands({ 'global.closeWindow': () => ran.push('global') }))
    expect(dispatchKey(press('cmd+w'))).toBe(true)
    expect(ran).toEqual(['global'])
  })

  it('prevents the default only when it ran something', () => {
    const unbound = press('cmd+j')
    expect(dispatchKey(unbound)).toBe(false)
    expect(unbound.preventDefault).not.toHaveBeenCalled()

    const nobodyHandles = press('cmd+w')
    expect(dispatchKey(nobodyHandles)).toBe(false)
    expect(nobodyHandles.preventDefault).not.toHaveBeenCalled()

    const run = vi.fn()
    track(registerGlobalCommands({ 'global.closeWindow': run }))
    const handled = press('cmd+w')
    expect(dispatchKey(handled)).toBe(true)
    expect(handled.preventDefault).toHaveBeenCalledOnce()
    expect(run).toHaveBeenCalledOnce()
  })

  it('prefers the nearest attached element to the window', () => {
    const win = wm.open('files', 's1', SIZE)
    const ran: string[] = []
    const outer = element('div')
    const inner = element('div', outer)
    const target = element('span', inner)
    track(trackCommands(win.id, { 'files.download': () => ran.push('window') }))
    track(
      attachCommands(outer as unknown as Element, { 'files.download': () => ran.push('outer') }),
    )
    const stopInner = attachCommands(inner as unknown as Element, {
      'files.download': () => ran.push('inner'),
    })

    dispatchKey(press('cmd+d', { target }))
    stopInner()
    dispatchKey(press('cmd+d', { target }))
    dispatchKey(press('cmd+d'))
    expect(ran).toEqual(['inner', 'outer', 'window'])
  })

  it('forgets handlers once they are removed', () => {
    const win = wm.open('files', 's1', SIZE)
    const run = vi.fn()
    trackCommands(win.id, { 'files.download': run })()
    registerGlobalCommands({ 'global.closeWindow': run })()

    expect(dispatchKey(press('cmd+d'))).toBe(false)
    expect(dispatchKey(press('cmd+w'))).toBe(false)
    expect(run).not.toHaveBeenCalled()
  })

  it('resolves without running anything, for any kind of key event', () => {
    const run = vi.fn()
    track(registerGlobalCommands({ 'global.closeWindow': run }))
    const keyup = { ...press('cmd+w'), type: 'keyup' } as KeyboardEvent

    const found = resolveCommand(keyup)
    expect(found?.command.id).toBe('global.closeWindow')
    expect(found?.command.group).toBe('global')
    expect(resolve(keyup)).toBeTypeOf('function')
    expect(run).not.toHaveBeenCalled()
  })

  it('goes on to Global when the app command has no handler', async () => {
    await bindings.set('global.refresh', ['cmd+d'])
    track(() => bindings.resetAll())
    const win = wm.open('files', 's1', SIZE)
    const ran: string[] = []
    track(registerGlobalCommands({ 'global.refresh': () => ran.push('global') }))

    expect(resolveCommand(press('cmd+d'))?.command.id).toBe('global.refresh')
    track(trackCommands(win.id, { 'files.download': () => ran.push('window') }))
    expect(resolveCommand(press('cmd+d'))?.command.id).toBe('files.download')
    dispatchKey(press('cmd+d'))
    expect(ran).toEqual(['window'])
  })

  it('lets a key through when no candidate has a handler', () => {
    // ⌘T: Terminal's new tab, and nothing in Global.
    wm.open('terminal', 's1', SIZE)
    expect(resolveCommand(press('cmd+t'))).toBeNull()
  })

  describe('in a modal', () => {
    const ran: string[] = []
    beforeEach(() => {
      ran.length = 0
      const win = wm.open('files', 's1', SIZE)
      track(trackCommands(win.id, { 'files.download': () => ran.push('files.download') }))
      track(registerGlobalCommands({ 'global.closeWindow': () => ran.push('closeWindow') }))
    })

    it('keeps Files commands out of an open native dialog and runs Global', () => {
      const target = element('input', element('dialog', null, { open: true }))
      expect(resolveCommand(press('cmd+d', { target }))).toBeNull()
      expect(dispatchKey(press('cmd+d', { target }))).toBe(false)
      expect(dispatchKey(press('cmd+w', { target }))).toBe(true)
      expect(ran).toEqual(['closeWindow'])
    })

    it('keeps attached element handlers out of it too', () => {
      const dialog = element('dialog', null, { open: true })
      track(
        attachCommands(dialog as unknown as Element, { 'files.download': () => ran.push('el') }),
      )
      expect(dispatchKey(press('cmd+d', { target: element('input', dialog) }))).toBe(false)
      expect(ran).toEqual([])
    })

    it('keeps app commands in a role="dialog" overlay', () => {
      const target = element('input', element('div', null, { role: 'dialog' }))
      expect(resolveCommand(press('cmd+d', { target }))?.command.id).toBe('files.download')
    })

    it('gives only Global in a menu', () => {
      const target = element('div', element('div', null, { role: 'menu' }))
      expect(resolveCommand(press('cmd+d', { target }))).toBeNull()
      expect(resolveCommand(press('cmd+w', { target }))?.command.id).toBe('global.closeWindow')
    })
  })

  describe('with AltGr', () => {
    // Windows reports AltGr as Ctrl+Alt, and the real Ctrl and Alt keys as
    // AltGr too. Its keys here, as off macOS.
    const ran: string[] = []
    beforeEach(async () => {
      ran.length = 0
      await bindings.set('files.copyToServer', ['ctrl+alt+s', 'ctrl+alt+q'])
      track(() => bindings.resetAll())
      const win = wm.open('files', 's1', SIZE)
      track(trackCommands(win.id, { 'files.copyToServer': () => ran.push('copyToServer') }))
    })

    it('leaves a character typed with AltGr alone', () => {
      // German AltGr+Q types @, Polish AltGr+S types ś.
      const at = press('ctrl+alt+q', { key: '@', code: 'KeyQ', altGraph: true })
      const s = press('ctrl+alt+s', { key: 'ś', code: 'KeyS', altGraph: true })
      for (const e of [at, s]) {
        expect(dispatchKey(e)).toBe(false)
        expect(e.preventDefault).not.toHaveBeenCalled()
      }
      expect(ran).toEqual([])
    })

    it('runs Ctrl+Alt with a key that types no other character', () => {
      const e = press('ctrl+alt+s', { key: 's', code: 'KeyS', altGraph: true })
      expect(resolveCommand(e)?.command.id).toBe('files.copyToServer')
      expect(dispatchKey(e)).toBe(true)
      expect(ran).toEqual(['copyToServer'])
    })
  })

  it('leaves a key something else already handled alone', () => {
    const run = vi.fn()
    track(registerGlobalCommands({ 'global.closeWindow': run }))
    expect(resolveCommand(press('cmd+w', { defaultPrevented: true }))).toBeNull()
    expect(dispatchKey(press('cmd+w', { defaultPrevented: true }))).toBe(false)
    expect(run).not.toHaveBeenCalled()
  })

  it('leaves ⌘↑ to Spotlight, which moves its selection with it', () => {
    const win = wm.open('files', 's1', SIZE)
    const up = vi.fn()
    track(trackCommands(win.id, { 'files.up': up }))
    const target = element('input', element('div', null, { role: 'dialog' }))
    const press_ = (defaultPrevented: boolean) =>
      press('cmd+up', { target, key: 'ArrowUp', code: 'ArrowUp', defaultPrevented })

    expect(dispatchKey(press_(true))).toBe(false)
    expect(up).not.toHaveBeenCalled()
    expect(resolveCommand(press_(false))?.command.id).toBe('files.up')
  })

  describe('Delete outside the focused window', () => {
    const del = (target: FakeElement) => press('delete', { target, key: 'Delete', code: 'Delete' })

    it('goes to Files only from inside its window', () => {
      const win = wm.open('files', 's1', SIZE)
      const remove = vi.fn()
      track(trackCommands(win.id, { 'files.delete': remove }))
      const list = element('div', element('section', null, { window: win.id }))
      // A desktop icon, a Dock tile: not in the window.
      const icon = element('button', element('ul'))

      expect(resolveCommand(del(icon))).toBeNull()
      expect(dispatchKey(del(icon))).toBe(false)
      expect(remove).not.toHaveBeenCalled()
      expect(resolveCommand(del(list))?.command.id).toBe('files.delete')
    })

    it('does not count another window as the focused one', () => {
      const one = wm.open('files', 's1', SIZE)
      const two = wm.open('files', 's1', SIZE)
      track(trackCommands(two.id, { 'files.delete': () => {} }))
      const inOne = element('div', element('section', null, { window: one.id }))
      expect(resolveCommand(del(inOne))).toBeNull()
    })
  })
})

describe('contextOf', () => {
  afterEach(() => {
    for (const w of [...wm.windows]) wm.close(w.id, { force: true })
  })

  it('reads the focused app and where the key was pressed', () => {
    wm.open('files', 's1', SIZE)
    wm.open('git', 'other-server', SIZE)
    const xterm = element('div', null, { className: 'xterm' })
    const helper = element('textarea', xterm)

    expect(contextOf(press('ctrl+c', { target: helper }))).toEqual({
      os: 'mac',
      app: 'files',
      inTerminal: true,
      inTextField: true,
      handled: false,
      inModal: false,
      inFocusedWindow: false,
      altGraph: false,
    })
  })

  it('tells what was already handled', () => {
    const editor = element('div', null, { className: 'cm-editor' })
    const content = element('div', editor, { isContentEditable: true })
    const c = contextOf(press('cmd+s', { target: content, defaultPrevented: true }))
    expect(c).toMatchObject({ app: null, inTerminal: false, inTextField: true, handled: true })
    expect(contextOf(press('cmd+s')).handled).toBe(false)
  })

  it('tells a key pressed in the focused window', () => {
    const one = wm.open('files', 's1', SIZE)
    const two = wm.open('git', 's1', SIZE)
    const inWindow = (id: string) =>
      contextOf(press('a', { target: element('input', element('section', null, { window: id })) }))
        .inFocusedWindow
    expect(inWindow(two.id)).toBe(true)
    expect(inWindow(one.id)).toBe(false)
    expect(contextOf(press('a')).inFocusedWindow).toBe(false)
  })

  it('tells AltGr only when it typed another character', () => {
    const altGraph = (key: string, code: string) =>
      contextOf(press('ctrl+alt+x', { key, code, altGraph: true })).altGraph
    expect(altGraph('@', 'KeyQ')).toBe(true)
    expect(altGraph('ś', 'KeyS')).toBe(true)
    expect(altGraph('{', 'Digit7')).toBe(true)
    expect(altGraph('\\', 'Minus')).toBe(true)
    expect(altGraph('s', 'KeyS')).toBe(false)
    expect(altGraph('S', 'KeyS')).toBe(false)
    expect(altGraph('7', 'Digit7')).toBe(false)
    expect(altGraph('-', 'Minus')).toBe(false)
    expect(altGraph('Delete', 'Delete')).toBe(false)
    expect(contextOf(press('ctrl+alt+q', { key: '@', code: 'KeyQ' })).altGraph).toBe(false)
  })

  it('tells an open native dialog and a menu, not a role="dialog" overlay', () => {
    const inModal = (host: FakeElement) =>
      contextOf(press('a', { target: element('input', host) })).inModal
    expect(inModal(element('dialog', null, { open: true }))).toBe(true)
    expect(inModal(element('dialog'))).toBe(false)
    expect(inModal(element('div', null, { role: 'menu' }))).toBe(true)
    expect(inModal(element('div', null, { role: 'dialog' }))).toBe(false)
    expect(inModal(element('div'))).toBe(false)
  })

  it('tells an input from other elements', () => {
    expect(contextOf(press('a', { target: element('input') })).inTextField).toBe(true)
    expect(contextOf(press('a', { target: element('button') })).inTextField).toBe(false)
  })

  it('takes a target that is not an element', () => {
    for (const target of [null, {}, { tagName: 'INPUT' }]) {
      const c = contextOf(press('a', { target }))
      expect(c).toMatchObject({ inTerminal: false, inTextField: false, inFocusedWindow: false })
    }
  })
})
