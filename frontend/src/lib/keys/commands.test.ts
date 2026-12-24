import { describe, expect, it } from 'vitest'

import { dockApps } from '../../apps/registry'
import { t } from '../i18n'
import { widgetDefs } from '../widgets/registry'
import { WIDGET_KINDS } from '../widgets/kinds'
import { availableOn, COMMANDS, commandById, defaultsFor } from './commands'
import { formatKey, parseKey, type OS } from './keys'
import { whyNotFor } from './rules'

const OSES: OS[] = ['mac', 'windows', 'linux']

/** The same key with ⌘ on macOS and Ctrl elsewhere. */
const mod = (key: string) => ({ mac: [`cmd+${key}`], other: [`ctrl+${key}`] })

// The spec's inventory of today's shortcuts, with its Default changes:
// Terminal's new tab is Ctrl+Shift+T off macOS, copy and paste there are
// commands with today's keys and none on macOS.
const TODAY: Record<string, { mac: string[]; other: string[] }> = {
  'global.allServers': mod('o'),
  'global.closeWindow': mod('w'),
  'global.lock': mod('l'),
  'global.newWindow': mod('n'),
  'global.spotlight': mod('k'),
  'global.launchpad': mod('shift+a'),
  'global.refresh': mod('r'),
  'go.terminal': mod('shift+t'),
  'go.files': mod('shift+f'),
  'go.monitor': mod('shift+m'),
  'go.services': mod('shift+s'),
  'go.docker': mod('shift+d'),
  'go.logs': mod('shift+l'),
  'go.editor': mod('shift+e'),
  'go.git': mod('shift+g'),
  'global.serverSwitch': mod('shift+o'),
  'global.settings': mod(','),
  'global.minimize': mod('m'),
  'global.nextWindow': { mac: ['ctrl+tab'], other: ['ctrl+tab'] },
  'global.previousWindow': { mac: ['ctrl+shift+tab'], other: ['ctrl+shift+tab'] },
  'global.shortcuts': mod('/'),
  'servers.select1': mod('1'),
  'servers.select2': mod('2'),
  'servers.select3': mod('3'),
  'servers.select4': mod('4'),
  'servers.select5': mod('5'),
  'servers.select6': mod('6'),
  'servers.select7': mod('7'),
  'servers.select8': mod('8'),
  'servers.select9': mod('9'),
  'terminal.newTab': { mac: ['cmd+t'], other: ['ctrl+shift+t'] },
  'terminal.closeTab': mod('shift+w'),
  'terminal.insertSnippet': mod('shift+p'),
  'terminal.saveSnippet': mod('shift+k'),
  'terminal.copy': { mac: [], other: ['ctrl+shift+c'] },
  'terminal.paste': { mac: [], other: ['ctrl+shift+v'] },
  'files.newFolder': mod('shift+n'),
  'files.newTab': mod('shift+t'),
  'files.closeTab': mod('shift+w'),
  'files.nextTab': { mac: ['cmd+alt+right'], other: ['ctrl+pagedown'] },
  'files.prevTab': { mac: ['cmd+alt+left'], other: ['ctrl+pageup'] },
  'files.back': mod('['),
  'files.forward': mod(']'),
  'files.up': mod('up'),
  'files.search': mod('f'),
  'files.upload': mod('u'),
  'files.uploadFolder': mod('shift+u'),
  'files.download': mod('d'),
  'files.copyToServer': mod('alt+s'),
  'files.transfers': mod('alt+l'),
  'files.details': mod('i'),
  'files.rename': { mac: ['f2'], other: ['f2'] },
  'files.delete': { mac: ['cmd+backspace', 'delete'], other: ['ctrl+backspace', 'delete'] },
  'files.copyPath': mod('alt+c'),
  'files.compress': mod('alt+z'),
  'files.addToDesktop': mod('alt+p'),
  'files.openTerminal': mod('t'),
  'editor.save': mod('s'),
  'editor.find': mod('f'),
}

describe('COMMANDS', () => {
  it("keeps today's default keys", () => {
    const bound = Object.fromEntries(
      COMMANDS.filter((c) => c.defaults.mac.length || c.defaults.other.length).map((c) => [
        c.id,
        c.defaults,
      ]),
    )
    expect(bound).toEqual(TODAY)
  })

  it('gives a key to one command per group', () => {
    for (const os of OSES) {
      const seen = new Map<string, string>()
      const clashes: string[] = []
      for (const c of COMMANDS)
        for (const key of defaultsFor(c, os)) {
          const slot = `${c.group} ${key}`
          const prev = seen.get(slot)
          if (prev) clashes.push(`${os} ${key}: ${prev} / ${c.id}`)
          else seen.set(slot, c.id)
        }
      expect(clashes).toEqual([])
    }
  })

  it('keeps defaults off keys that cannot be bound', () => {
    for (const os of OSES)
      for (const c of COMMANDS)
        for (const key of defaultsFor(c, os))
          expect(whyNotFor(c, key, os), `${os} ${c.id} ${key}`).toBeNull()
  })

  it('writes defaults as key strings in their one spelling', () => {
    for (const os of OSES)
      for (const c of COMMANDS)
        for (const key of defaultsFor(c, os)) {
          const chord = parseKey(key)
          expect(chord, `${c.id} ${key}`).not.toBeNull()
          if (chord) expect(formatKey(chord)).toBe(key)
        }
  })

  it('has unique ids that look like group.name', () => {
    const ids = COMMANDS.map((c) => c.id)
    expect(new Set(ids).size).toBe(ids.length)
    for (const c of COMMANDS) {
      expect(c.id).toMatch(/^[a-z][a-zA-Z0-9]*(\.[a-z0-9][a-zA-Z0-9]*)+$/)
      const prefix = c.id.split('.')[0]
      // Global holds the menu bar's commands, Go's and the server keys.
      if (c.group === 'global') expect(['global', 'go', 'servers'], c.id).toContain(prefix)
      else expect(prefix, c.id).toBe(c.group)
    }
  })

  it('names every command', () => {
    for (const c of COMMANDS) expect(c.label(), c.id).toMatch(/\S/)
  })

  it('finds a command by its id', () => {
    expect(commandById('files.download')?.group).toBe('files')
    expect(commandById('nope.nope')).toBeUndefined()
  })

  it('takes macOS defaults on macOS and the others on Windows and Linux', () => {
    const tab = commandById('terminal.newTab')
    if (!tab) throw new Error('terminal.newTab missing')
    expect(defaultsFor(tab, 'mac')).toEqual(['cmd+t'])
    expect(defaultsFor(tab, 'windows')).toEqual(['ctrl+shift+t'])
    expect(defaultsFor(tab, 'linux')).toEqual(['ctrl+shift+t'])
  })

  it('keeps item actions of Files out of text fields', () => {
    const notTyping = COMMANDS.filter((c) => c.whileTyping === false).map((c) => c.id)
    expect(notTyping.sort()).toEqual(
      [
        'files.copyToServer',
        'files.rename',
        'files.delete',
        'files.copyPath',
        'files.compress',
        'files.addToDesktop',
        'files.openTerminal',
      ].sort(),
    )
  })

  it('has Terminal copy and paste only off macOS, where the Edit menu has none', () => {
    const only = COMMANDS.filter((c) => c.platforms).map((c) => [c.id, c.platforms])
    expect(only).toEqual([
      ['terminal.copy', ['windows', 'linux']],
      ['terminal.paste', ['windows', 'linux']],
    ])
    const copy = commandById('terminal.copy')!
    expect(availableOn(copy, 'mac')).toBe(false)
    expect(availableOn(copy, 'windows')).toBe(true)
    expect(availableOn(copy, 'linux')).toBe(true)
    expect(availableOn(commandById('terminal.newTab')!, 'mac')).toBe(true)
  })

  it('ties copy and paste to the terminal view', () => {
    const scoped = COMMANDS.filter((c) => c.scope === 'terminal').map((c) => c.id)
    expect(scoped).toEqual(['terminal.copy', 'terminal.paste'])
  })
})

// The registry keeps its own lists so it loads without the app registry;
// these keep them in step.
describe('COMMANDS follows the apps', () => {
  const ids = (prefix: string) =>
    COMMANDS.filter((c) => c.id.startsWith(prefix)).map((c) => c.id.slice(prefix.length))

  it('has a Go command for every dock app but Settings', () => {
    expect(ids('go.')).toEqual(dockApps.filter((a) => a.id !== 'settings').map((a) => a.id))
  })

  it('has an Add widget command per kind, named as the View menu does', () => {
    expect(ids('global.addWidget.')).toEqual([...WIDGET_KINDS])
    for (const kind of WIDGET_KINDS)
      expect(commandById(`global.addWidget.${kind}`)?.label()).toBe(
        t.widgets.add(widgetDefs[kind].label()),
      )
  })

  it('has a command per action of the Docker and Services inspector menus', () => {
    // ContainerInspector and ServiceInspector: start, stop, restart.
    expect(ids('docker.')).toEqual(['back', 'start', 'stop', 'restart'])
    expect(ids('services.')).toEqual(['start', 'stop', 'restart'])
  })

  it('has nine server keys', () => {
    expect(ids('servers.select')).toEqual(['1', '2', '3', '4', '5', '6', '7', '8', '9'])
  })
})
