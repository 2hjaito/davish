import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { KeybindingsFile } from '../api/keybindings'

// keybindings.json as Go would hand it over; a save writes it.
let file: KeybindingsFile = { text: '', exists: false, error: null }
const saved: string[] = []
let unreadable: unknown = null
const reveal = vi.fn<() => Promise<void>>()

vi.mock('../shell/platform', () => ({ isMac: true, isLinux: false }))
vi.mock('../api/runtime', () => ({ hasRuntime: true }))
vi.mock('../api/keybindings', () => ({
  keybindingsLoad: () => (unreadable ? Promise.reject(unreadable) : Promise.resolve({ ...file })),
  keybindingsSave: (text: string) => {
    saved.push(text)
    file = { text, exists: true, error: null }
    return Promise.resolve()
  },
  keybindingsReveal: () => reveal(),
}))

const { bindings, serverKeys, titled } = await import('./bindings.svelte')

const write = (text: string) => (file = { text, exists: true, error: null })
const entries = (text: string | undefined) => JSON.parse(text ?? 'null') as unknown

describe('bindings', () => {
  beforeEach(async () => {
    saved.length = 0
    reveal.mockReset()
    unreadable = null
    file = { text: '', exists: false, error: null }
    await bindings.load()
  })

  it('starts from the defaults without a file', () => {
    expect(bindings.keys('terminal.newTab')).toEqual(['cmd+t'])
    expect(bindings.changed('terminal.newTab')).toBe(false)
    expect(bindings.syntax).toBeNull()
    expect(bindings.problems).toEqual([])
  })

  it('takes the keys the file gives', async () => {
    write(
      '[{ "key": "cmd+n", "command": "terminal.newTab" }, { "key": "", "command": "files.delete" }]',
    )
    await bindings.load()
    expect(bindings.keys('terminal.newTab')).toEqual(['cmd+n'])
    expect(bindings.changed('terminal.newTab')).toBe(true)
    expect(bindings.keys('files.delete')).toEqual([])
    expect(bindings.label('files.delete')).toBe('')
    expect(bindings.changed('files.download')).toBe(false)
  })

  it('labels the first key, or all of them', () => {
    expect(bindings.label('files.delete')).toBe('⌘⌫')
    expect(bindings.labels('files.delete')).toBe('⌘⌫ / ⌦')
    expect(bindings.label('nope.nope')).toBe('')
  })

  it('finds the commands a key runs', () => {
    expect(bindings.commandsWith('cmd+t').map((c) => c.id)).toEqual([
      'terminal.newTab',
      'files.openTerminal',
    ])
    // Each app closes its own tabs with it; the focused app's runs.
    expect(bindings.commandsWith('Shift+Cmd+W').map((c) => c.id)).toEqual([
      'terminal.closeTab',
      'files.closeTab',
    ])
    expect(bindings.commandsWith('cmd+zz')).toEqual([])
  })

  it('lists the entries it skipped', async () => {
    write('[{ "key": "cmd+q", "command": "files.download" }]')
    await bindings.load()
    expect(bindings.problems).toEqual([
      { kind: 'entry', index: 0, command: 'files.download', key: 'cmd+q', reason: 'reserved' },
    ])
    expect(bindings.keys('files.download')).toEqual(['cmd+d'])
  })

  it('changes nothing when the text is the same as last time', async () => {
    write('[{ "key": "cmd+q", "command": "files.download" }]')
    await bindings.load()
    const problems = bindings.problems
    await bindings.load()
    expect(bindings.problems).toBe(problems)
  })

  describe('with a syntax error', () => {
    beforeEach(async () => {
      write('[{ "key": "cmd+n", "command": "terminal.newTab" }]')
      await bindings.load()
      file = {
        text: '[{ "key": "cmd+n",\n',
        exists: true,
        error: { line: 3, column: 5, message: 'x' },
      }
      await bindings.load()
    })

    it('keeps the keys that worked', () => {
      expect(bindings.syntax).toEqual({ kind: 'syntax', line: 3, column: 5, message: 'x' })
      expect(bindings.keys('terminal.newTab')).toEqual(['cmd+n'])
    })

    it('refuses to change a key, and writes nothing', async () => {
      await expect(bindings.set('files.download', ['cmd+j'])).rejects.toThrow()
      await expect(bindings.reset('terminal.newTab')).rejects.toThrow()
      expect(saved).toEqual([])
    })

    it('still resets everything', async () => {
      await bindings.resetAll()
      expect(saved).toEqual(['[]\n'])
      expect(bindings.syntax).toBeNull()
      expect(bindings.keys('terminal.newTab')).toEqual(['cmd+t'])
    })
  })

  it('writes nothing over a file it cannot read', async () => {
    write('[{ "key": "cmd+n", "command": "terminal.newTab" }]')
    await bindings.load()
    unreadable = { code: 'INVALID_INPUT', message: 'keybindings.json is too large' }
    await bindings.load()
    expect(bindings.syntax).toMatchObject({ message: 'keybindings.json is too large' })
    expect(bindings.keys('terminal.newTab')).toEqual(['cmd+n'])
    await expect(bindings.set('files.download', ['cmd+j'])).rejects.toThrow()
    expect(saved).toEqual([])
    unreadable = null
    await bindings.load()
    expect(bindings.syntax).toBeNull()
  })

  it('re-reads the file before writing', async () => {
    write('[{ "key": "cmd+n", "command": "terminal.newTab" }]')
    await bindings.load()
    // Edited by hand meanwhile.
    write('[{ "key": "", "command": "files.delete" }]')
    await bindings.set('files.download', ['cmd+j'])
    expect(entries(saved[0])).toEqual([
      { key: '', command: 'files.delete' },
      { key: 'cmd+j', command: 'files.download' },
    ])
    expect(bindings.keys('files.download')).toEqual(['cmd+j'])
    expect(bindings.keys('terminal.newTab')).toEqual(['cmd+t'])
    expect(bindings.keys('files.delete')).toEqual([])
  })

  it('keeps entries it cannot use when writing', async () => {
    write('[{ "key": "cmd+n", "command": "nope.nope" }]')
    await bindings.set('files.download', ['cmd+j'])
    expect(entries(saved[0])).toEqual([
      { key: 'cmd+j', command: 'files.download' },
      { key: 'cmd+n', command: 'nope.nope' },
    ])
  })

  it('keeps a mistyped entry and a refused key as written', async () => {
    const typo = { key: 'cmd+n', comand: 'files.download' }
    const refused = { key: 'cmd+q', command: 'files.download', note: 'x' }
    write(JSON.stringify([typo, refused, 42]))
    await bindings.set('files.delete', ['cmd+j'])
    expect(entries(saved[0])).toEqual([
      { key: 'cmd+j', command: 'files.delete' },
      typo,
      refused,
      42,
    ])
  })

  it('takes a key from the commands that had it', async () => {
    await bindings.set('files.download', ['cmd+['], ['files.back'])
    expect(entries(saved[0])).toEqual([
      { key: '', command: 'files.back' },
      { key: 'cmd+[', command: 'files.download' },
    ])
    expect(bindings.keys('files.back')).toEqual([])
  })

  it('leaves the other keys of a command it takes a key from', async () => {
    write(
      '[{ "key": "cmd+[", "command": "files.back" }, { "key": "cmd+b", "command": "files.back" }]',
    )
    await bindings.set('files.download', ['cmd+['], ['files.back'])
    expect(entries(saved[0])).toEqual([
      { key: 'cmd+b', command: 'files.back' },
      { key: 'cmd+[', command: 'files.download' },
    ])
  })

  it('resets one command', async () => {
    write(
      '[{ "key": "cmd+n", "command": "terminal.newTab" }, { "key": "", "command": "files.delete" }]',
    )
    await bindings.reset('terminal.newTab')
    expect(saved).toEqual(['[\n  { "key": "", "command": "files.delete" }\n]\n'])
    expect(bindings.keys('terminal.newTab')).toEqual(['cmd+t'])
    expect(bindings.changed('terminal.newTab')).toBe(false)
  })

  it('refuses a command it does not know', async () => {
    await expect(bindings.set('nope.nope', ['cmd+j'])).rejects.toThrow()
    expect(saved).toEqual([])
  })

  it('names the keys in a title, or nothing when unbound', async () => {
    expect(titled('New tab', 'terminal.newTab')).toBe('New tab (⌘T)')
    await bindings.set('terminal.newTab', [])
    expect(titled('New tab', 'terminal.newTab')).toBe('New tab')
  })

  it('names the server keys as a range, or nothing unless all nine match', async () => {
    expect(serverKeys()).toBe('⌘1…⌘9')
    await bindings.set('servers.select9', [])
    expect(serverKeys()).toBe('')
    await bindings.set('servers.select9', ['ctrl+9'])
    await bindings.set('servers.select1', [])
    expect(serverKeys()).toBe('')
  })

  it('shows no range when a key in the middle is unbound', async () => {
    await bindings.set('servers.select5', [])
    expect(serverKeys()).toBe('')
  })

  it('shows no range when a key in the middle is rebound', async () => {
    await bindings.set('servers.select5', ['cmd+shift+5'])
    expect(serverKeys()).toBe('')
  })

  it('shows no range when the modifiers differ between the ends', async () => {
    await bindings.set('servers.select1', ['ctrl+1'])
    expect(serverKeys()).toBe('')
  })

  it('shows the file', async () => {
    reveal.mockResolvedValue()
    await bindings.reveal()
    expect(reveal).toHaveBeenCalledOnce()
  })
})

describe('bindings in the browser preview', () => {
  const store = new Map<string, string>()

  beforeEach(() => {
    store.clear()
    saved.length = 0
    vi.stubGlobal('localStorage', {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    })
  })

  async function fresh() {
    vi.resetModules()
    vi.doMock('../api/runtime', () => ({ hasRuntime: false }))
    return (await import('./bindings.svelte')).bindings
  }

  it('keeps the text in localStorage', async () => {
    const b = await fresh()
    await b.load()
    await b.set('terminal.newTab', ['cmd+n'])
    expect(store.get('davish:keybindings')).toBe(
      '[\n  { "key": "cmd+n", "command": "terminal.newTab" }\n]\n',
    )
    expect(saved).toEqual([])
  })

  it('reads text that does not parse as a syntax error on line 1', async () => {
    store.set('davish:keybindings', '[{ "key": "cmd+n", "command": "terminal.newTab" }]')
    const b = await fresh()
    await b.load()
    expect(b.keys('terminal.newTab')).toEqual(['cmd+n'])
    store.set('davish:keybindings', '[{ "key": "cmd+n",')
    await b.load()
    expect(b.syntax).toMatchObject({ kind: 'syntax', line: 1, column: 1 })
    expect(b.keys('terminal.newTab')).toEqual(['cmd+n'])
  })
})
