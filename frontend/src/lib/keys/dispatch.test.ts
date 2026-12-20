import { describe, expect, it } from 'vitest'

import { COMMANDS, defaultsFor, type CommandDef, type Group } from './commands'
import { candidates, type KeyContext } from './dispatch'
import type { OS } from './keys'

const def = (
  id: string,
  group: Group,
  more: Pick<CommandDef, 'whileTyping' | 'scope' | 'overTerminal'> = {},
): CommandDef => ({ id, group, label: () => id, defaults: { mac: [], other: [] }, ...more })

const spotlight = def('global.spotlight', 'global')
const refresh = def('global.refresh', 'global')
const globalFind = def('global.find', 'global')
const filesSearch = def('files.search', 'files')
const rename = def('files.rename', 'files', { whileTyping: false })
const remove = def('files.remove', 'files')
const copyPath = def('files.copyPath', 'files', { whileTyping: false })
const up = def('files.up', 'files')
const download = def('files.download', 'files')
const newTab = def('terminal.newTab', 'terminal')
const closeTab = def('terminal.closeTab', 'terminal')
const copy = def('terminal.copy', 'terminal', { scope: 'terminal' })
const save = def('editor.save', 'editor')
const nextWindow = def('global.nextWindow', 'global', { overTerminal: true })

// A small registry: who each key is bound to, Global listed first so the
// order candidates gives is its own.
const HOLDERS: Record<string, CommandDef[]> = {
  'cmd+f': [globalFind, filesSearch],
  'ctrl+f': [globalFind, filesSearch],
  'cmd+k': [spotlight],
  'cmd+up': [up],
  'cmd+d': [download],
  'ctrl+k': [spotlight],
  'cmd+t': [newTab],
  'ctrl+shift+t': [spotlight, newTab],
  'ctrl+shift+w': [closeTab],
  'ctrl+shift+c': [copy],
  f2: [remove],
  f5: [refresh, remove],
  delete: [remove],
  'cmd+backspace': [remove],
  'alt+backspace': [remove],
  'ctrl+backspace': [remove],
  'cmd+alt+c': [copyPath],
  'ctrl+alt+s': [rename],
  'cmd+s': [save],
  'ctrl+tab': [nextWindow],
}

const holders = (key: string) => HOLDERS[key] ?? []

const ctx = (over: Partial<KeyContext> = {}): KeyContext => ({
  os: 'mac',
  app: null,
  inTerminal: false,
  inTextField: false,
  handled: false,
  inModal: false,
  inFocusedWindow: true,
  altGraph: false,
  ...over,
})

const ids = (key: string, c: KeyContext) => candidates(key, c, holders).map((x) => x.id)

describe('candidates', () => {
  it('gives only Global in an open dialog or a menu', () => {
    const modal = ctx({ app: 'files', inModal: true })
    expect(ids('cmd+up', modal)).toEqual([])
    expect(ids('cmd+d', modal)).toEqual([])
    expect(ids('cmd+k', modal)).toEqual(['global.spotlight'])
    expect(ids('cmd+f', modal)).toEqual(['global.find'])
    expect(ids('cmd+up', ctx({ app: 'files' }))).toEqual(['files.up'])
  })

  it('gives no terminal command in a modal either', () => {
    const modal = ctx({ app: 'terminal', inTerminal: true, inModal: true })
    expect(ids('cmd+t', modal)).toEqual([])
    expect(ids('ctrl+shift+c', { ...modal, os: 'windows' })).toEqual([])
  })

  it('puts the focused app before Global for the same key', () => {
    expect(ids('cmd+f', ctx({ app: 'files' }))).toEqual(['files.search', 'global.find'])
  })

  it('gives Global in another app', () => {
    expect(ids('cmd+f', ctx({ app: 'docker' }))).toEqual(['global.find'])
    expect(ids('cmd+f', ctx())).toEqual(['global.find'])
  })

  it('keeps only Terminal commands in a terminal off macOS', () => {
    const term = ctx({ os: 'linux', app: 'terminal', inTerminal: true })
    expect(ids('ctrl+shift+t', term)).toEqual(['terminal.newTab'])
    expect(ids('ctrl+k', term)).toEqual([])
    expect(ids('ctrl+k', ctx({ os: 'linux', app: 'terminal' }))).toEqual(['global.spotlight'])
  })

  it('lets a command that takes the key over the shell run in a terminal', () => {
    for (const os of ['mac', 'linux', 'windows'] as const) {
      const term = ctx({ os, app: 'terminal', inTerminal: true })
      expect(ids('ctrl+tab', term)).toEqual(['global.nextWindow'])
    }
  })

  it('also lets ⌘ keys through in a terminal on macOS', () => {
    const term = ctx({ app: 'terminal', inTerminal: true })
    expect(ids('cmd+k', term)).toEqual(['global.spotlight'])
    expect(ids('cmd+t', term)).toEqual(['terminal.newTab'])
    expect(ids('ctrl+k', term)).toEqual([])
  })

  it('gives a terminal-scope command in a terminal view of another app', () => {
    const allServers = ctx({ os: 'windows', app: 'servers', inTerminal: true })
    expect(ids('ctrl+shift+c', allServers)).toEqual(['terminal.copy'])
    // The other Terminal commands need a Terminal window.
    expect(ids('ctrl+shift+w', allServers)).toEqual([])
    expect(ids('ctrl+shift+c', ctx({ os: 'windows', app: 'servers' }))).toEqual([])
  })

  it('gives a terminal-scope command only inside a terminal view', () => {
    // An input in a Terminal window keeps Ctrl+Shift+C.
    expect(ids('ctrl+shift+c', ctx({ os: 'windows', app: 'terminal' }))).toEqual([])
    expect(ids('ctrl+shift+c', ctx({ os: 'windows', app: 'terminal', inTerminal: true }))).toEqual([
      'terminal.copy',
    ])
  })

  it('gives no key without ⌘, Ctrl or Alt in a text field', () => {
    const field = ctx({ app: 'files', inTextField: true })
    expect(ids('f2', field)).toEqual([])
    expect(ids('delete', field)).toEqual([])
    expect(ids('f2', ctx({ app: 'files' }))).toEqual(['files.remove'])
  })

  it('gives no key that edits text in a text field', () => {
    expect(ids('cmd+backspace', ctx({ app: 'files', inTextField: true }))).toEqual([])
    expect(ids('alt+backspace', ctx({ app: 'files', inTextField: true }))).toEqual([])
    expect(ids('cmd+backspace', ctx({ app: 'files' }))).toEqual(['files.remove'])
    expect(ids('ctrl+backspace', ctx({ os: 'linux', app: 'files', inTextField: true }))).toEqual([])
    expect(ids('ctrl+backspace', ctx({ os: 'linux', app: 'files' }))).toEqual(['files.remove'])
  })

  it('drops commands not run while typing in a text field only', () => {
    expect(ids('cmd+alt+c', ctx({ app: 'files', inTextField: true }))).toEqual([])
    expect(ids('cmd+alt+c', ctx({ app: 'files' }))).toEqual(['files.copyPath'])
    expect(ids('cmd+f', ctx({ app: 'files', inTextField: true }))).toEqual([
      'files.search',
      'global.find',
    ])
  })

  it('gives nothing for a key pressed with AltGr', () => {
    expect(ids('ctrl+alt+s', ctx({ os: 'windows', app: 'files', altGraph: true }))).toEqual([])
    expect(ids('ctrl+alt+s', ctx({ os: 'windows', app: 'files' }))).toEqual(['files.rename'])
  })

  it('gives nothing for a key the editor handled', () => {
    const editor = ctx({ app: 'editor', inTextField: true })
    expect(ids('cmd+s', { ...editor, handled: true })).toEqual([])
    expect(ids('cmd+s', editor)).toEqual(['editor.save'])
  })

  it('gives nothing for a key anything else handled', () => {
    // Spotlight moves its selection with ⌘↑ and prevents it.
    expect(ids('cmd+up', ctx({ app: 'files', inTextField: true, handled: true }))).toEqual([])
    expect(ids('cmd+k', ctx({ app: 'files', handled: true }))).toEqual([])
  })

  it('gives a key without ⌘, Ctrl or Alt pressed outside the focused window only to Global', () => {
    const outside = ctx({ app: 'files', inFocusedWindow: false })
    expect(ids('f2', outside)).toEqual([])
    expect(ids('delete', outside)).toEqual([])
    expect(ids('f5', outside)).toEqual(['global.refresh'])
    expect(ids('f5', ctx({ app: 'files' }))).toEqual(['files.remove', 'global.refresh'])
    // With ⌘ the focused app's commands run wherever the focus is.
    expect(ids('cmd+up', outside)).toEqual(['files.up'])
    expect(ids('cmd+backspace', outside)).toEqual(['files.remove'])
  })

  it('gives nothing for a key string that does not parse', () => {
    expect(candidates('cmd+nope', ctx(), () => [spotlight])).toEqual([])
  })
})

describe('candidates with the default keys', () => {
  /** The commands key is bound to by default on os, in registry order. */
  const byDefault = (os: OS) => (key: string) =>
    COMMANDS.filter((c) => defaultsFor(c, os).includes(key))
  const idsOn = (os: OS, key: string, c: Partial<KeyContext>) =>
    candidates(key, ctx({ os, ...c }), byDefault(os)).map((x) => x.id)

  // xterm types into a hidden textarea: a text field inside a terminal view.
  const shell = { app: 'terminal', inTerminal: true, inTextField: true }

  it('gives Ctrl+Shift+T in the shell to New tab off macOS, and Ctrl+T to the shell', () => {
    expect(idsOn('linux', 'ctrl+shift+t', shell)).toEqual(['terminal.newTab'])
    expect(idsOn('linux', 'ctrl+t', shell)).toEqual([])
    expect(idsOn('windows', 'ctrl+shift+t', shell)).toEqual(['terminal.newTab'])
  })

  it('puts New tab before Open Terminal elsewhere in a Terminal window', () => {
    expect(idsOn('linux', 'ctrl+shift+t', { app: 'terminal' })).toEqual([
      'terminal.newTab',
      'go.terminal',
    ])
  })

  it('gives the saved-command keys in the shell to the Terminal', () => {
    expect(idsOn('linux', 'ctrl+shift+p', shell)).toEqual(['terminal.insertSnippet'])
    expect(idsOn('linux', 'ctrl+shift+k', shell)).toEqual(['terminal.saveSnippet'])
    expect(idsOn('mac', 'cmd+shift+p', shell)).toEqual(['terminal.insertSnippet'])
    expect(idsOn('mac', 'cmd+t', shell)).toEqual(['terminal.newTab'])
    expect(idsOn('mac', 'cmd+shift+w', shell)).toEqual(['terminal.closeTab'])
  })

  it('leaves Ctrl+Shift+V to an input in a Terminal window', () => {
    expect(idsOn('linux', 'ctrl+shift+v', shell)).toEqual(['terminal.paste'])
    expect(idsOn('linux', 'ctrl+shift+v', { app: 'terminal', inTerminal: false })).toEqual([])
    expect(idsOn('linux', 'ctrl+shift+v', { app: 'terminal', inTextField: true })).toEqual([])
  })

  it('runs Files keys in a text field only when they hold ⌘ and do not edit text', () => {
    const field = { app: 'files', inTextField: true }
    expect(idsOn('mac', 'cmd+d', field)).toEqual(['files.download'])
    expect(idsOn('mac', 'cmd+backspace', field)).toEqual([])
    expect(idsOn('mac', 'f2', field)).toEqual([])
    expect(idsOn('mac', 'cmd+alt+s', field)).toEqual([])
    expect(idsOn('mac', 'f2', { app: 'files' })).toEqual(['files.rename'])
  })

  it('gives Delete and F2 to Files only inside its window', () => {
    for (const os of ['mac', 'windows', 'linux'] as const) {
      expect(idsOn(os, 'delete', { app: 'files' })).toEqual(['files.delete'])
      expect(idsOn(os, 'f2', { app: 'files' })).toEqual(['files.rename'])
      expect(idsOn(os, 'delete', { app: 'files', inFocusedWindow: false })).toEqual([])
      expect(idsOn(os, 'f2', { app: 'files', inFocusedWindow: false })).toEqual([])
    }
  })

  it('has no copy or paste key on macOS, where the Edit menu has them', () => {
    expect(idsOn('mac', 'ctrl+shift+v', shell)).toEqual([])
    expect(idsOn('mac', 'ctrl+shift+c', shell)).toEqual([])
  })
})
