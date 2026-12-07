import { describe, expect, it } from 'vitest'

import { COMMANDS, commandById } from '../../lib/keys/commands'
import { apps } from '../registry'
import { commandGroups, matchesQuery } from './keyboardGroups'

const ids = (os: 'mac' | 'windows' | 'linux') =>
  commandGroups(os).flatMap((g) => g.commands.map((c) => c.id))

describe('commandGroups', () => {
  it('puts Global first, then the apps in the order the registry lists them', () => {
    const groups = commandGroups('linux').map((g) => g.group)
    expect(groups[0]).toBe('global')
    const order = apps.map((a) => a.id as string)
    const rest = groups.slice(1)
    expect(rest).toEqual([...rest].sort((a, b) => order.indexOf(a) - order.indexOf(b)))
    expect(rest).toEqual(expect.arrayContaining(['terminal', 'files', 'editor', 'docker']))
  })

  it('lists every command once on Windows and Linux', () => {
    for (const os of ['windows', 'linux'] as const)
      expect(ids(os).sort()).toEqual(COMMANDS.map((c) => c.id).sort())
  })

  it('leaves out on macOS the commands it does not have there', () => {
    const mac = ids('mac')
    expect(mac).not.toContain('terminal.copy')
    expect(mac).not.toContain('terminal.paste')
    expect(mac).toContain('terminal.newTab')
    expect(mac).toHaveLength(COMMANDS.length - 2)
  })

  it('keeps only the commands asked for, and drops groups left empty', () => {
    const groups = commandGroups('mac', (c) => c.id === 'files.download')
    expect(groups.map((g) => [g.group, g.commands.map((c) => c.id)])).toEqual([
      ['files', ['files.download']],
    ])
  })
})

describe('matchesQuery', () => {
  const closeTab = commandById('terminal.closeTab')!

  it('finds a command by its name, ignoring case and accents', () => {
    expect(matchesQuery(closeTab, 'DONG TAB')).toBe(true)
    expect(matchesQuery(closeTab, 'đóng')).toBe(true)
    expect(matchesQuery(closeTab, 'mở')).toBe(false)
  })

  it('finds a command by its id', () => {
    expect(matchesQuery(closeTab, 'terminal.close')).toBe(true)
    expect(matchesQuery(closeTab, 'closetab')).toBe(true)
  })

  it('matches every command for an empty query', () => {
    expect(matchesQuery(closeTab, '  ')).toBe(true)
  })
})
