import { describe, expect, it } from 'vitest'

import { COMMANDS, defaultsFor } from './commands'
import {
  effective,
  type Entry,
  NOT_A_LIST,
  sameGroupHolders,
  serialize,
  shadowed,
  validate,
  withKeys,
} from './keyfile'

const ids = (list: { id: string }[]) => list.map((c) => c.id)

describe('effective', () => {
  it("replaces a command's defaults with the file's keys", () => {
    const map = effective([{ key: 'cmd+n', command: 'terminal.newTab' }], 'mac')
    expect(map.get('terminal.newTab')).toEqual(['cmd+n'])
    expect(map.get('terminal.closeTab')).toEqual(['cmd+shift+w'])
    expect(map.get('files.download')).toEqual(['cmd+d'])
  })

  it('lists every command, with its defaults for the platform', () => {
    const map = effective([], 'linux')
    expect([...map.keys()]).toEqual(COMMANDS.map((c) => c.id))
    for (const c of COMMANDS) expect(map.get(c.id)).toEqual(defaultsFor(c, 'linux'))
  })

  it('takes an empty key as no keys', () => {
    const map = effective([{ key: '', command: 'files.delete' }], 'mac')
    expect(map.get('files.delete')).toEqual([])
  })

  it('gives a command every key the file lists for it', () => {
    const map = effective(
      [
        { key: 'cmd+n', command: 'terminal.newTab' },
        { key: 'cmd+alt+t', command: 'terminal.newTab' },
        { key: 'cmd+n', command: 'terminal.newTab' },
      ],
      'mac',
    )
    expect(map.get('terminal.newTab')).toEqual(['cmd+n', 'cmd+alt+t'])
  })
})

describe('validate', () => {
  it('sets aside entries it cannot use, and says why', () => {
    const json = [
      { key: 'cmd+n', command: 'nope.nope' },
      { key: 'cmd+zz', command: 'files.download' },
      { key: 'cmd+q', command: 'files.download' },
      42,
    ]
    const { usable, kept, problems } = validate(json, 'mac')
    expect(usable).toEqual([])
    expect(kept).toEqual(json)
    expect(problems).toEqual([
      { kind: 'entry', index: 0, command: 'nope.nope', key: 'cmd+n', reason: 'unknownCommand' },
      { kind: 'entry', index: 1, command: 'files.download', key: 'cmd+zz', reason: 'badKey' },
      { kind: 'entry', index: 2, command: 'files.download', key: 'cmd+q', reason: 'reserved' },
      { kind: 'entry', index: 3, command: '', key: '', reason: 'badKey' },
    ])
  })

  it('keeps items that are not entries', () => {
    const { usable, kept, problems } = validate(
      [null, 'cmd+n', { key: 'cmd+n' }, { command: 'files.download' }, { key: 1, command: 2 }],
      'mac',
    )
    expect(usable).toEqual([])
    expect(kept).toEqual([
      null,
      'cmd+n',
      { key: 'cmd+n' },
      { command: 'files.download' },
      { key: 1, command: 2 },
    ])
    expect(problems.map((p) => (p.kind === 'entry' ? `${p.index} ${p.reason}` : p.kind))).toEqual([
      '0 badKey',
      '1 badKey',
      '2 unknownCommand',
      '3 badKey',
      '4 badKey',
    ])
  })

  it('refuses keys of another platform and keys that type', () => {
    const { usable, problems } = validate(
      [
        { key: 'cmd+n', command: 'terminal.newTab' },
        { key: 'shift+a', command: 'files.download' },
      ],
      'windows',
    )
    expect(usable).toEqual([])
    expect(problems.map((p) => (p.kind === 'entry' ? p.reason : p.kind))).toEqual([
      'platform',
      'typing',
    ])
  })

  it('sets aside commands this OS does not have, as unknown, and keeps them', () => {
    const json = [{ key: 'cmd+shift+c', command: 'terminal.copy' }]
    const { usable, kept, problems } = validate(json, 'mac')
    expect(usable).toEqual([])
    expect(kept).toEqual(json)
    expect(problems).toEqual([
      {
        kind: 'entry',
        index: 0,
        command: 'terminal.copy',
        key: 'cmd+shift+c',
        reason: 'unknownCommand',
      },
    ])
    expect(validate([{ key: 'ctrl+alt+c', command: 'terminal.copy' }], 'linux').usable).toEqual([
      { key: 'ctrl+alt+c', command: 'terminal.copy' },
    ])
  })

  it('refuses Terminal keys without ⌘, Ctrl or Alt, which the shell gets', () => {
    const json = [
      { key: 'f5', command: 'terminal.newTab' },
      { key: 'f5', command: 'files.rename' },
    ]
    const { usable, kept, problems } = validate(json, 'mac')
    expect(usable).toEqual([{ key: 'f5', command: 'files.rename' }])
    expect(kept).toEqual([json[0]])
    expect(problems).toEqual([
      { kind: 'entry', index: 0, command: 'terminal.newTab', key: 'f5', reason: 'shell' },
    ])
  })

  it('uses good entries, unbound ones included, in one spelling', () => {
    const { usable, kept, problems } = validate(
      [
        { key: 'Shift+Cmd+N', command: 'terminal.newTab' },
        { key: '', command: 'files.delete' },
      ],
      'mac',
    )
    expect(usable).toEqual([
      { key: 'cmd+shift+n', command: 'terminal.newTab' },
      { key: '', command: 'files.delete' },
    ])
    expect(kept).toEqual([])
    expect(problems).toEqual([])
  })

  it('says so when the text is not a list', () => {
    expect(validate({ key: 'cmd+n' }, 'mac')).toEqual({
      usable: [],
      kept: [],
      problems: [{ kind: 'syntax', line: 1, column: 1, message: NOT_A_LIST }],
    })
  })
})

describe('withKeys', () => {
  const usable: Entry[] = [
    { key: 'cmd+n', command: 'terminal.newTab' },
    { key: 'cmd+j', command: 'files.download' },
  ]

  it("drops a command's entries when its keys are back to the defaults", () => {
    expect(withKeys(usable, 'terminal.newTab', ['cmd+t'], 'mac')).toEqual([
      { key: 'cmd+j', command: 'files.download' },
    ])
    expect(
      withKeys([], 'files.delete', ['delete', 'cmd+backspace'], 'mac'),
      'the order of keys does not count',
    ).toEqual([])
  })

  it('writes an empty key for a command without keys', () => {
    expect(withKeys(usable, 'terminal.newTab', [], 'mac')).toEqual([
      { key: 'cmd+j', command: 'files.download' },
      { key: '', command: 'terminal.newTab' },
    ])
  })

  it('writes one entry per key', () => {
    expect(withKeys([], 'terminal.newTab', ['cmd+n', 'Alt+Cmd+N'], 'mac')).toEqual([
      { key: 'cmd+n', command: 'terminal.newTab' },
      { key: 'cmd+alt+n', command: 'terminal.newTab' },
    ])
  })
})

describe('serialize', () => {
  it('keeps entries it cannot use when writing', () => {
    const { usable, kept } = validate(
      [
        { key: 'cmd+n', command: 'nope.nope' },
        { key: 'cmd+j', command: 'files.download' },
      ],
      'mac',
    )
    const text = serialize(withKeys(usable, 'terminal.newTab', ['cmd+n'], 'mac'), kept)
    expect(JSON.parse(text)).toEqual([
      { key: 'cmd+j', command: 'files.download' },
      { key: 'cmd+n', command: 'terminal.newTab' },
      { key: 'cmd+n', command: 'nope.nope' },
    ])
  })

  it('writes back what it cannot use exactly as it was', () => {
    const items = [
      42,
      { key: 'cmd+n', comand: 'files.download' },
      { key: 'cmd+q', command: 'files.download', note: 'x' },
    ]
    const { usable, kept } = validate(items, 'mac')
    expect(JSON.parse(serialize(usable, kept))).toEqual(items)
  })

  it('sorts by command then key, two spaces in, one entry a line', () => {
    expect(
      serialize([
        { key: 'cmd+n', command: 'terminal.newTab' },
        { key: '', command: 'files.delete' },
        { key: 'cmd+alt+n', command: 'terminal.newTab' },
      ]),
    ).toBe(
      '[\n' +
        '  { "key": "", "command": "files.delete" },\n' +
        '  { "key": "cmd+alt+n", "command": "terminal.newTab" },\n' +
        '  { "key": "cmd+n", "command": "terminal.newTab" }\n' +
        ']\n',
    )
  })

  it('writes an empty list as []', () => {
    expect(serialize([])).toBe('[]\n')
  })

  it('escapes what JSON needs escaped', () => {
    const entries = [{ key: 'cmd+\\', command: 'a"b' }]
    expect(JSON.parse(serialize(entries))).toEqual(entries)
  })
})

describe('clashes', () => {
  const map = effective([], 'mac')

  it('finds commands of the same group holding a key', () => {
    expect(ids(sameGroupHolders(map, 'files.download', 'cmd+['))).toEqual(['files.back'])
    expect(ids(sameGroupHolders(map, 'files.back', 'cmd+['))).toEqual([])
    expect(ids(sameGroupHolders(map, 'global.lock', 'cmd+k'))).toEqual(['global.spotlight'])
    expect(ids(sameGroupHolders(map, 'files.download', 'cmd+k'))).toEqual([])
  })

  it('finds the Global command an app command takes the place of', () => {
    expect(ids(shadowed(map, 'terminal.newTab', 'cmd+k'))).toEqual(['global.spotlight'])
    expect(ids(shadowed(map, 'terminal.newTab', 'cmd+d'))).toEqual([])
  })

  it('finds the app commands that take the place of a Global one', () => {
    expect(ids(shadowed(map, 'global.spotlight', 'cmd+t'))).toEqual([
      'terminal.newTab',
      'files.openTerminal',
    ])
    expect(ids(shadowed(map, 'global.spotlight', 'cmd+l'))).toEqual([])
  })

  it('reads keys in any spelling', () => {
    expect(ids(sameGroupHolders(map, 'go.files', 'Shift+Cmd+T'))).toEqual(['go.terminal'])
  })
})
