// A schedule as the pickers show it, and back to cron. Only what the pickers
// can draw: anything else stays as it is written (toPick answers null).
import type { Schedule } from '../../lib/api/cron'
import { step } from './describe'

export const KINDS = ['minutes', 'hours', 'daily', 'weekly', 'monthly', 'boot'] as const
export type Kind = (typeof KINDS)[number]

export interface Pick {
  kind: Kind
  /** Every so many minutes, or hours. Divisors of 60 and 24: other steps run unevenly. */
  minutes: number
  hours: number
  /** The time of day; the minute also of an hourly job. */
  hour: number
  minute: number
  /** Weekdays, 0 for Sunday, and days of the month; neither is ever empty. */
  days: readonly number[]
  dates: readonly number[]
}

export const MINUTES = [1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30]
export const HOURS = [1, 2, 3, 4, 6, 8, 12]

export const DEFAULT: Pick = {
  kind: 'daily',
  minutes: 5,
  hours: 1,
  hour: 3,
  minute: 0,
  days: [1],
  dates: [1],
}

/** Reads a parsed schedule; what it does not say keeps its value from last. */
export function toPick(s: Schedule, last: Pick = DEFAULT): Pick | null {
  if (s.reboot) return { ...last, kind: 'boot' }
  if (s.month.length !== 12) return null
  const everyDate = s.domAny || s.dom.length === 31
  const everyDay = s.dowAny || s.dow.length === 7
  if (everyDate && everyDay) {
    if (s.hour.length === 24) {
      const minutes = s.minute.length === 60 ? 1 : step(s.minute, 0, 60)
      if (MINUTES.includes(minutes)) return { ...last, kind: 'minutes', minutes }
    }
    const hours = s.hour.length === 24 ? 1 : step(s.hour, 0, 24)
    if (s.minute.length === 1 && HOURS.includes(hours))
      return { ...last, kind: 'hours', hours, minute: s.minute[0]! }
  }
  if (s.minute.length !== 1 || s.hour.length !== 1) return null
  const at = { ...last, minute: s.minute[0]!, hour: s.hour[0]! }
  // With both fields written, cron runs on either one, even when one of them
  // lists every day: that is no weekly nor monthly job.
  if (!s.domAny && !s.dowAny) return null
  if (everyDate && everyDay) return { ...at, kind: 'daily' }
  return everyDate
    ? { ...at, kind: 'weekly', days: s.dow }
    : { ...at, kind: 'monthly', dates: s.dom }
}

export function toCron(p: Pick): string {
  const at = `${p.minute} ${p.hour}`
  switch (p.kind) {
    case 'minutes':
      return p.minutes === 1 ? '* * * * *' : `*/${p.minutes} * * * *`
    case 'hours':
      return `${p.minute} ${p.hours === 1 ? '*' : `*/${p.hours}`} * * *`
    case 'daily':
      return `${at} * * *`
    case 'weekly':
      return `${at} * * ${p.days.join()}`
    case 'monthly':
      return `${at} ${p.dates.join()} * *`
    case 'boot':
      return '@reboot'
  }
}

/** Adds or takes out a day, in order; the last one stays. */
export function toggle(list: readonly number[], n: number): readonly number[] {
  if (!list.includes(n)) return [...list, n].sort((a, b) => a - b)
  return list.length > 1 ? list.filter((x) => x !== n) : list
}

const NUM = String.raw`[\d*,/-]+`
const LINE = new RegExp(
  String.raw`^\s*(@[a-z]+|${NUM}\s+${NUM}\s+${NUM}\s+(?:${NUM}|[a-z]{3}(?:[,-][a-z]{3})*)\s+(?:${NUM}|[a-z]{3}(?:[,-][a-z]{3})*))\s+(\S.*?)\s*$`,
  'i',
)

/** A pasted crontab line as its schedule and command; null for anything else. */
export function splitLine(text: string): { schedule: string; command: string } | null {
  const m = LINE.exec(text)
  return m && { schedule: m[1]!.replace(/\s+/g, ' '), command: m[2]! }
}

const RUNNERS: Record<string, string> = {
  sh: 'bash',
  bash: 'bash',
  py: 'python3',
  js: 'node',
  mjs: 'node',
  php: 'php',
  rb: 'ruby',
  pl: 'perl',
}

/**
 * The command that runs a file: its path, or its interpreter and the path
 * when it lacks the execute permission. Quoted for the shell, and with the
 * % cron would read as a newline escaped.
 */
export function runFile(path: string, perm: number): string {
  const quoted = /^[\w./:@+-]+$/.test(path) ? path : `'${path.replaceAll("'", `'\\''`)}'`
  const runner = RUNNERS[/\.(\w+)$/.exec(path)?.[1]?.toLowerCase() ?? '']
  const command = (perm & 0o111) === 0 && runner ? `${runner} ${quoted}` : quoted
  return command.replaceAll('%', '\\%')
}
