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
  parentElement: FakeElement | null
  closest(selector: string): FakeElement | null
}

function element(
  tagName: string,
  parentElement: FakeElement | null = null,
  { className = '', isContentEditable = false, role = '', open = false } = {},
): FakeElement {
  // The selectors contextOf asks for: a class, dialog[open], [role="x"], and
  // a comma list of those.
  const matches = (n: FakeElement, selector: string): boolean => {
    if (selector.startsWith('.')) return n.className.split(' ').includes(selector.slice(1))
    if (selector === 'dialog[open]') return n.tagName === 'DIALOG' && n.open
    const role = /^\[role="(.+)"\]$/.exec(selector)
    return !!role && n.role === role[1]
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
    parentElement,
    closest,
  }
  return el
}

interface Press {
  target?: unknown
  defaultPrevented?: boolean
  altGraph?: boolean
}

/** A keydown for a key string such as 'cmd+d' (a letter or a digit). */
function press(key: string, { target = element('div'), defaultPrevented, altGraph }: Press = {}) {
  const mods = key.split('+')
  const k = mods.pop() ?? ''
  return {
    type: 'keydown',
    key: k,
    code: /^[0-9]$/.test(k) ? `Digit${k}` : `Key${k.toUpperCase()}`,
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

  it('leaves a key pressed with AltGr alone', () => {
    const run = vi.fn()
    track(registerGlobalCommands({ 'global.closeWindow': run }))
    const e = press('cmd+w', { altGraph: true })
    expect(dispatchKey(e)).toBe(false)
    expect(e.preventDefault).not.toHaveBeenCalled()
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
      inEditor: false,
      editorHandled: false,
      inModal: false,
      altGraph: false,
    })
  })

  it('tells the editor and what it handled', () => {
    const editor = element('div', null, { className: 'cm-editor' })
    const content = element('div', editor, { isContentEditable: true })
    const c = contextOf(press('cmd+s', { target: content, defaultPrevented: true, altGraph: true }))
    expect(c).toMatchObject({
      app: null,
      inTerminal: false,
      inTextField: true,
      inEditor: true,
      editorHandled: true,
      altGraph: true,
    })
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
      expect(c).toMatchObject({ inTerminal: false, inTextField: false, inEditor: false })
    }
  })
})
