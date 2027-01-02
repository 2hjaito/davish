import { describe, expect, it } from 'vitest'

import { parse as demoParse } from './mock'
import { DEFAULT, type Pick, runFile, splitLine, toCron, toggle, toPick } from './pick'

// The demo's parser, which answers as internal/cron does.
const parse = (raw: string) => demoParse(raw)!

describe('toPick and toCron', () => {
  it.each<[string, Partial<Pick>]>([
    ['* * * * *', { kind: 'minutes', minutes: 1 }],
    ['*/5 * * * *', { kind: 'minutes', minutes: 5 }],
    ['17 * * * *', { kind: 'hours', hours: 1, minute: 17 }],
    ['0 */6 * * *', { kind: 'hours', hours: 6, minute: 0 }],
    ['30 2 * * *', { kind: 'daily', hour: 2, minute: 30 }],
    ['30 2 * * 1,5', { kind: 'weekly', hour: 2, minute: 30, days: [1, 5] }],
    ['5 23 1,15,31 * *', { kind: 'monthly', hour: 23, minute: 5, dates: [1, 15, 31] }],
    ['@reboot', { kind: 'boot' }],
  ])('%s reads into the pickers and writes back the same', (raw, want) => {
    const p = toPick(parse(raw))
    expect(p).toMatchObject(want)
    expect(toCron(p!)).toBe(raw)
  })

  it('reads other spellings of the same schedule', () => {
    expect(toPick(parse('0 9 * * 1-5'))).toMatchObject({ kind: 'weekly', days: [1, 2, 3, 4, 5] })
    expect(toPick(parse('0 9 1-31 * *'))).toMatchObject({ kind: 'daily', hour: 9 })
    expect(toPick(parse('0,30 * * * *'))).toMatchObject({ kind: 'minutes', minutes: 30 })
  })

  it.each([
    '0 3 * 6 *', // some months
    '0 3 1 * 1', // the 1st or a Monday
    '0 3 1-31 * 1', // every day, by cron's either-day rule
    '0 9,18 * * *', // two times a day that are no step
    '0,10 * * * *',
    '0 9-17 * * *',
    '*/5 9 * * *',
    '*/7 * * * *', // uneven: 56 then 0
    '0 */5 * * *',
    '*/5 * * * 1',
    '0 */6 * * 1',
  ])('leaves %s to the cron text', (raw) => {
    expect(toPick(parse(raw))).toBeNull()
  })

  it('keeps the time and days when the kind changes', () => {
    const weekly = toPick(parse('30 2 * * 1,5'))!
    expect(toCron({ ...weekly, kind: 'daily' })).toBe('30 2 * * *')
    expect(toPick(parse('@reboot'), weekly)).toEqual({ ...weekly, kind: 'boot' })
  })

  it('starts from the schedule a new job has', () => expect(toCron(DEFAULT)).toBe('0 3 * * *'))
})

it('toggles days in order and keeps the last one', () => {
  expect(toggle([1, 5], 3)).toEqual([1, 3, 5])
  expect(toggle([1, 5], 1)).toEqual([5])
  expect(toggle([5], 5)).toEqual([5])
})

it('splits a pasted crontab line', () => {
  expect(splitLine('30 2 * * 1,5 /usr/bin/backup --all >> /x 2>&1\n')).toEqual({
    schedule: '30 2 * * 1,5',
    command: '/usr/bin/backup --all >> /x 2>&1',
  })
  expect(splitLine('0\t4  * jan-mar mon,fri x')).toEqual({
    schedule: '0 4 * jan-mar mon,fri',
    command: 'x',
  })
  expect(splitLine('@daily backup.sh')).toEqual({ schedule: '@daily', command: 'backup.sh' })
  for (const s of [
    '30 2 * * 1,5',
    '@daily',
    '# 0 3 * * * x',
    'MAILTO=me',
    '',
    '0 3 * * * a\n0 4 * * * b',
  ])
    expect(splitLine(s)).toBeNull()
})

it('runs a chosen file, through its interpreter when it is not executable', () => {
  expect(runFile('/opt/backup.sh', 0o755)).toBe('/opt/backup.sh')
  expect(runFile('/opt/backup.sh', 0o644)).toBe('bash /opt/backup.sh')
  expect(runFile('/opt/job.py', 0o600)).toBe('python3 /opt/job.py')
  expect(runFile('/opt/tool', 0o644)).toBe('/opt/tool')
  // Cron takes the backslash off \% before the shell sees the line.
  expect(runFile("/opt/a b's 5%; rm.sh", 0o644)).toBe(String.raw`bash '/opt/a b'\''s 5\%; rm.sh'`)
  expect(runFile('/opt/$(id).sh', 0o755)).toBe("'/opt/$(id).sh'")
})
