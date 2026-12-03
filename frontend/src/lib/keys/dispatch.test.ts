import { describe, expect, it } from 'vitest'

import type { CommandDef, Group } from './commands'
import { candidates, type KeyContext } from './dispatch'

const def = (
  id: string,
  group: Group,
  more: Pick<CommandDef, 'whileTyping' | 'scope'> = {},
): CommandDef => ({ id, group, label: () => id, defaults: { mac: [], other: [] }, ...more })

const spotlight = def('global.spotlight', 'global')
const globalFind = def('global.find', 'global')
const filesSearch = def('files.search', 'files')
const rename = def('files.rename', 'files', { whileTyping: false })
const remove = def('files.remove', 'files')
const copyPath = def('files.copyPath', 'files', { whileTyping: false })
const newTab = def('terminal.newTab', 'terminal')
const closeTab = def('terminal.closeTab', 'terminal')
const copy = def('terminal.copy', 'terminal', { scope: 'terminal' })
const save = def('editor.save', 'editor')

// A small registry: who each key is bound to, Global listed first so the
// order candidates gives is its own.
const HOLDERS: Record<string, CommandDef[]> = {
  'cmd+f': [globalFind, filesSearch],
  'ctrl+f': [globalFind, filesSearch],
  'cmd+k': [spotlight],
  'ctrl+k': [spotlight],
  'cmd+t': [newTab],
  'ctrl+shift+t': [spotlight, newTab],
  'ctrl+shift+w': [closeTab],
  'ctrl+shift+c': [copy],
  f2: [remove],
  delete: [remove],
  'cmd+backspace': [remove],
  'alt+backspace': [remove],
  'ctrl+backspace': [remove],
  'cmd+alt+c': [copyPath],
  'ctrl+alt+s': [rename],
  'cmd+s': [save],
}

const holders = (key: string) => HOLDERS[key] ?? []

const ctx = (over: Partial<KeyContext> = {}): KeyContext => ({
  os: 'mac',
  app: null,
  inTerminal: false,
  inTextField: false,
  inEditor: false,
  editorHandled: false,
  altGraph: false,
  ...over,
})

const ids = (key: string, c: KeyContext) => candidates(key, c, holders).map((x) => x.id)

describe('candidates', () => {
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
    const editor = ctx({ app: 'editor', inEditor: true, inTextField: true })
    expect(ids('cmd+s', { ...editor, editorHandled: true })).toEqual([])
    expect(ids('cmd+s', editor)).toEqual(['editor.save'])
  })

  it('gives nothing for a key string that does not parse', () => {
    expect(candidates('cmd+nope', ctx(), () => [spotlight])).toEqual([])
  })
})
