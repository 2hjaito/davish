import { describe, expect, it } from 'vitest'
import {
  aliasTakenBy,
  byAlias,
  cleanAlias,
  fillVars,
  parseTags,
  secretVar,
  suggestFor,
  tagsOn,
  validAlias,
  varsIn,
} from './extras'
import { looksSecret, type Snippet, visibleOn } from './snippets'

const s = (id: string, name: string, serverID = '', command = 'ls', tags?: string[]): Snippet => ({
  id,
  name,
  command,
  serverID,
  ...(tags ? { tags } : {}),
})

describe('visibleOn', () => {
  const list = [
    s('1', 'tail nginx', 'a', 'tail -f /var/log/nginx/error.log'),
    s('2', 'disk'),
    s('3', 'other', 'b'),
  ]
  it('keeps the server’s own and the shared ones, by name', () => {
    expect(visibleOn(list, 'a').map((x) => x.id)).toEqual(['2', '1'])
  })
  it('searches name and command', () => {
    expect(visibleOn(list, 'a', 'error.log').map((x) => x.id)).toEqual(['1'])
    expect(visibleOn(list, 'a', 'DISK').map((x) => x.id)).toEqual(['2'])
  })
})

describe('tags', () => {
  const list = [
    s('1', 'ps', '', 'docker ps -a', ['Docker']),
    s('2', 'logs', 'a', 'docker logs -f web', ['docker', 'Debug']),
    s('3', 'reload', 'b', 'nginx -s reload', ['nginx']),
    s('4', 'old', 'a', 'uptime'),
  ]
  it('filters by tag, whatever its case', () => {
    expect(visibleOn(list, 'a', '', 'docker').map((x) => x.id)).toEqual(['2', '1'])
    expect(visibleOn(list, 'a', '', 'debug').map((x) => x.id)).toEqual(['2'])
  })
  it('searches tags too', () => {
    expect(visibleOn(list, 'a', 'debug').map((x) => x.id)).toEqual(['2'])
  })
  it('lists the tags on a server once each, other servers’ left out', () => {
    expect(tagsOn(list, 'a')).toEqual(['Debug', 'docker'])
  })
  it('reads typed tags', () => {
    expect(parseTags(' docker,  Deploy , ,DOCKER, two  words ')).toEqual([
      'docker',
      'Deploy',
      'two words',
    ])
    expect(parseTags('')).toEqual([])
  })
})

describe('placeholders', () => {
  it('finds each name once, in order', () => {
    expect(varsIn('docker logs -f {{c}} --tail {{ n }} {{c}}')).toEqual(['c', 'n'])
    expect(varsIn('echo {{a.b-c}} {{_x}}')).toEqual(['a.b-c', '_x'])
  })
  it('ignores what is not a placeholder', () => {
    expect(varsIn('ls')).toEqual([])
    expect(varsIn('echo {{ not closed')).toEqual([])
    expect(varsIn('echo {{1x}} {{}} { {a} }')).toEqual([])
    expect(varsIn("docker inspect -f '{{.State.Status}}' web")).toEqual([])
  })
  it('fills every occurrence as typed, and leaves unknown names', () => {
    expect(fillVars('docker logs -f {{c}} && docker restart {{ c }}', { c: 'web' })).toBe(
      'docker logs -f web && docker restart web',
    )
    expect(fillVars('tail -n {{n}} {{file}}', { n: '50 -f' })).toBe('tail -n 50 -f {{file}}')
    expect(fillVars('ls {{ not closed', { not: 'x' })).toBe('ls {{ not closed')
  })
  it('knows which values not to remember', () => {
    expect(secretVar('password')).toBe(true)
    expect(secretVar('API_TOKEN')).toBe(true)
    expect(secretVar('container')).toBe(false)
  })
})

describe('looksSecret', () => {
  it.each([
    'mysql -u root -pS3cret db',
    'export API_KEY=abcd1234',
    'curl -H "Authorization: Bearer xyz" https://x',
    'psql postgres://app:hunter2@localhost/app',
    'echo ghp_abcdefghijklmnop1234 | gh auth login --with-token',
    'PASSWORD=foo ./run.sh',
  ])('flags %s', (cmd) => expect(looksSecret(cmd)).toBe(true))

  it.each([
    'docker compose -p shop up -d',
    'tail -f /var/log/nginx/error.log',
    'git push origin main',
    'ssh -p 2222 host',
    'grep password /etc/ssh/sshd_config',
  ])('leaves %s alone', (cmd) => expect(looksSecret(cmd)).toBe(false))
})

describe('short names', () => {
  const a = (id: string, alias: string, serverID = ''): Snippet => ({
    id,
    name: id,
    command: `echo ${id}`,
    serverID,
    alias,
  })
  const list = [a('shared', 'dv-log'), a('mine', 'dv-log', 'a'), a('other', 'up', 'b')]

  it('cleans what is typed', () => {
    expect(cleanAlias(' ;DV-Log ')).toBe('dv-log')
    expect(cleanAlias('@dv log!')).toBe('dvlog')
    expect(validAlias('dv-log')).toBe(true)
    expect(validAlias('-x')).toBe(false)
    expect(validAlias('')).toBe(false)
  })
  it('expands to the server’s own command before a shared one', () => {
    expect(byAlias(list, 'a', 'dv-log')?.id).toBe('mine')
    expect(byAlias(list, 'c', 'dv-log')?.id).toBe('shared')
    expect(byAlias(list, 'a', 'up')).toBeUndefined()
  })
  it('finds a clash where both would show', () => {
    expect(aliasTakenBy(list, 'up', 'b')?.id).toBe('other')
    expect(aliasTakenBy(list, 'up', '')?.id).toBe('other')
    expect(aliasTakenBy(list, 'up', 'a')).toBeUndefined()
    expect(aliasTakenBy(list, 'up', 'b', 'other')).toBeUndefined()
  })
  it('puts the command whose short name was typed first', () => {
    const l = [
      { id: '1', name: 'a logs', command: 'docker logs x', serverID: '' },
      { id: '2', name: 'z', command: 'docker logs -f davish', serverID: '', alias: 'logs' },
    ]
    expect(visibleOn(l, 'a', 'logs').map((x) => x.id)).toEqual(['2', '1'])
    expect(visibleOn(l, 'a', ';logs').map((x) => x.id)).toEqual(['2', '1'])
  })
})

describe('suggestFor', () => {
  const x = (id: string, name: string, alias?: string, serverID = ''): Snippet => ({
    id,
    name,
    command: `echo ${id}`,
    serverID,
    ...(alias ? { alias } : {}),
  })
  const list = [
    x('1', 'Log Davish', 'dv-log'),
    x('2', 'Deploy', 'dv-up'),
    x('3', 'Disk usage', 'df'),
    x('4', 'Davish status'),
    x('5', 'Other server', 'dv-x', 'b'),
  ]
  it('lists everything on ";" alone, short names first', () => {
    expect(suggestFor(list, 'a', '').map((s) => s.id)).toEqual(['3', '1', '2', '4'])
  })
  it('puts short names that start with the text first', () => {
    expect(suggestFor(list, 'a', 'dv').map((s) => s.id)).toEqual(['1', '2'])
    expect(suggestFor(list, 'a', 'dv-l').map((s) => s.id)).toEqual(['1'])
  })
  it('matches names too, and stops at max', () => {
    expect(suggestFor(list, 'a', 'status').map((s) => s.id)).toEqual(['4'])
    expect(suggestFor(list, 'a', '', 2)).toHaveLength(2)
    expect(suggestFor(list, 'a', 'zzz')).toEqual([])
  })
})
