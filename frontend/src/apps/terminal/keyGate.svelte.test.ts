import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Menu } from '../../lib/shell/menus.svelte'

// Linux, with the default keys: Ctrl+Shift+P inserts a saved command,
// Ctrl+Shift+C and V copy and paste in a terminal, Ctrl+T is the shell's.
vi.mock('../../lib/shell/platform', () => ({ isMac: false, isLinux: true }))
vi.mock('../../lib/stores/servers.svelte', () => ({ servers: { activeId: 's1' } }))
let menus: Menu[] = []
vi.mock('../../lib/shell/menuModel.svelte', () => ({ buildMenus: () => menus }))

const { wm } = await import('../../lib/wm/windowManager.svelte')
const { attachCommands, dispatchKey, resolve } = await import('../../lib/keys/handlers.svelte')
const { shellKeys } = await import('./keyGate')

type Kind = 'keydown' | 'keypress' | 'keyup'

/** A key event of kind for code, such as 'KeyP', with ctrl and shift held. */
function event(type: Kind, code: string, target: unknown = null) {
  return {
    type,
    key: code.replace(/^Key/, '').toLowerCase(),
    code,
    metaKey: false,
    ctrlKey: true,
    altKey: false,
    shiftKey: true,
    target,
    defaultPrevented: false,
    getModifierState: () => false,
    preventDefault: vi.fn(),
  } as unknown as KeyboardEvent & { preventDefault: ReturnType<typeof vi.fn> }
}

describe('shellKeys', () => {
  const isCommand = vi.fn((e: KeyboardEvent) => e.code === 'KeyP')
  beforeEach(() => {
    isCommand.mockClear()
  })

  it("keeps a command's keydown, keypress and keyup from the shell", () => {
    const forShell = shellKeys(isCommand)
    expect(forShell(event('keydown', 'KeyP'))).toBe(false)
    expect(forShell(event('keypress', 'KeyP'))).toBe(false)
    expect(forShell(event('keyup', 'KeyP'))).toBe(false)
  })

  it('gives every other key to the shell', () => {
    const forShell = shellKeys(isCommand)
    expect(forShell(event('keydown', 'KeyT'))).toBe(true)
    expect(forShell(event('keypress', 'KeyT'))).toBe(true)
    expect(forShell(event('keyup', 'KeyT'))).toBe(true)
  })

  it('looks up keydowns only', () => {
    const forShell = shellKeys(isCommand)
    forShell(event('keydown', 'KeyP'))
    forShell(event('keypress', 'KeyP'))
    forShell(event('keyup', 'KeyP'))
    expect(isCommand).toHaveBeenCalledOnce()
  })

  it("lets go of a command's key once it is up, or another key goes down", () => {
    const forShell = shellKeys(isCommand)
    forShell(event('keydown', 'KeyP'))
    expect(forShell(event('keyup', 'KeyT'))).toBe(true)
    forShell(event('keyup', 'KeyP'))
    expect(forShell(event('keypress', 'KeyP'))).toBe(true)

    forShell(event('keydown', 'KeyP'))
    forShell(event('keydown', 'KeyT'))
    expect(forShell(event('keyup', 'KeyP'))).toBe(true)
  })
})

/** Enough of an element for the dispatcher: a class and the walk up. */
interface FakeElement {
  tagName: string
  className: string
  isContentEditable: boolean
  parentElement: FakeElement | null
  closest(selector: string): FakeElement | null
}

function element(tagName: string, parentElement: FakeElement | null, className = ''): FakeElement {
  const el: FakeElement = {
    tagName: tagName.toUpperCase(),
    className,
    isContentEditable: false,
    parentElement,
    closest: (selector) => {
      for (let n: FakeElement | null = el; n; n = n.parentElement)
        if (n.className.split(' ').includes(selector.slice(1))) return n
      return null
    },
  }
  return el
}

const SIZE = { title: '', size: { w: 400, h: 300 } }

describe('a terminal view off macOS, as XTerm.svelte wires it', () => {
  // XTerm's host, xterm's own element and the textarea it types into.
  const host = element('div', null, 'host')
  const textarea = element('textarea', element('div', host, 'xterm'))
  const forShell = shellKeys((e) => resolve(e) !== null)
  const undo: (() => unknown)[] = []

  afterEach(() => {
    while (undo.length) undo.pop()?.()
    for (const w of [...wm.windows]) wm.close(w.id, { force: true })
    menus = []
  })

  it('opens the saved-command picker once for Ctrl+Shift+P', () => {
    wm.open('terminal', 's1', SIZE)
    const pick = vi.fn()
    menus = [
      {
        id: 'app',
        label: 'Terminal',
        items: [{ label: 'Insert', command: 'terminal.insertSnippet', run: pick }],
      },
    ]

    const down = event('keydown', 'KeyP', textarea)
    // xterm leaves it alone, and nothing runs yet...
    expect(forShell(down)).toBe(false)
    expect(pick).not.toHaveBeenCalled()
    // ...until it bubbles to Desktop.
    expect(dispatchKey(down)).toBe(true)
    expect(forShell(event('keyup', 'KeyP', textarea))).toBe(false)
    expect(pick).toHaveBeenCalledOnce()
  })

  it('gives Ctrl+T to the shell', () => {
    wm.open('terminal', 's1', SIZE)
    const t = { ...event('keydown', 'KeyT', textarea), shiftKey: false } as KeyboardEvent
    expect(forShell(t)).toBe(true)
  })

  it('copies with Ctrl+Shift+C only with a selection, in any window', () => {
    // The run output in All servers, which has no Terminal window.
    wm.open('servers', 's1', SIZE)
    let selected = false
    const copy = vi.fn()
    undo.push(
      attachCommands(host as unknown as Element, {
        'terminal.copy': { run: copy, when: () => selected },
        'terminal.paste': () => {},
      }),
    )

    expect(forShell(event('keydown', 'KeyC', textarea))).toBe(true)
    expect(forShell(event('keydown', 'KeyV', textarea))).toBe(false)
    selected = true
    const down = event('keydown', 'KeyC', textarea)
    expect(forShell(down)).toBe(false)
    dispatchKey(down)
    expect(copy).toHaveBeenCalledOnce()
    expect(down.preventDefault).toHaveBeenCalledOnce()
  })
})
