// Demo data for the plain browser preview (vite dev), where there is no Go side.
import type {
  CronChange,
  CronJob,
  CronPlan,
  CronPreview,
  CronRuns,
  CronTable,
  Schedule,
} from '../../lib/api/cron'

const range = (lo: number, hi: number, k = 1) =>
  Array.from({ length: Math.floor((hi - lo) / k) + 1 }, (_, i) => lo + i * k)

/** One field: "*", "5", "1-5", "*\/15" and lists of those; null when cron would refuse it. */
function field(text: string, lo: number, hi: number): number[] | null {
  const out = new Set<number>()
  for (const part of text.split(',')) {
    const m = /^(?:\*|(\d+)(?:-(\d+))?)(?:\/(\d+))?$/.exec(part)
    if (!m) return null
    const from = Number(m[1] ?? lo)
    const to = Number(m[2] ?? (m[1] && !m[3] ? from : hi))
    const k = Number(m[3] ?? 1)
    if (from < lo || to > hi || from > to || k < 1) return null
    for (const v of range(from, to, k)) out.add(v)
  }
  return [...out].sort((x, y) => x - y)
}

/** The demo's internal/cron ParseSchedule, without month and day names. */
export function parse(raw: string): Schedule | null {
  const none = { raw, minute: [], hour: [], dom: [], month: [], dow: [] }
  if (raw === '@reboot') return { ...none, reboot: true, domAny: false, dowAny: false }
  const f = (raw === '@daily' ? '0 0 * * *' : raw.trim()).split(/\s+/)
  if (f.length !== 5) return null
  const minute = field(f[0]!, 0, 59)
  const hour = field(f[1]!, 0, 23)
  const dom = field(f[2]!, 1, 31)
  const month = field(f[3]!, 1, 12)
  const days = field(f[4]!, 0, 7)
  if (!minute || !hour || !dom || !month || !days) return null
  // 7 is Sunday too.
  const dow = [...new Set(days.map((d) => d % 7))].sort((x, y) => x - y)
  const any = { domAny: f[2] === '*', dowAny: f[4] === '*' }
  return { raw, reboot: false, minute, hour, dom, month, dow, ...any }
}

function nextRuns(s: Schedule): number[] {
  const out: number[] = []
  const now = Date.now()
  const day = new Date()
  day.setHours(0, 0, 0, 0)
  for (let i = 0; !s.reboot && i < 800 && out.length < 3; i++, day.setDate(day.getDate() + 1)) {
    const dom = s.dom.includes(day.getDate())
    const dow = s.dow.includes(day.getDay())
    const due = s.domAny || s.dowAny ? dom && dow : dom || dow
    if (!due || !s.month.includes(day.getMonth() + 1)) continue
    for (const h of s.hour)
      for (const m of s.minute) {
        const at = new Date(day).setHours(h, m)
        if (at > now && out.length < 3) out.push(at / 1000)
      }
  }
  return out
}

let lines: [string, string, boolean][] = [
  ['0 3 * * *', '/usr/local/bin/backup-db.sh >> /var/log/backup.log 2>&1', true],
  ['*/5 * * * *', 'curl -fsS https://api.davitek.com/health > /dev/null', true],
  ['@reboot', '/home/deploy/start-worker.sh', true],
  ['30 2 * * *', '/usr/local/bin/rotate-old.sh', false],
]

const system: CronJob[] = [
  ['17 * * * *', 'cd / && run-parts --report /etc/cron.hourly', 18],
  [
    '25 6 * * *',
    'test -x /usr/sbin/anacron || { cd / && run-parts --report /etc/cron.daily; }',
    19,
  ],
].map(([raw, command, line]) => {
  const s = parse(raw as string)!
  return {
    id: `/etc/crontab:${line}`,
    source: '/etc/crontab',
    line: line as number,
    schedule: s,
    user: 'root',
    command: command as string,
    enabled: true,
    next: nextRuns(s),
    editable: false,
  }
})

const delay = <T>(v: T) => new Promise<T>((r) => setTimeout(() => r(v), 150))
const fail = (code: string) => Promise.reject({ code, message: code })

export function mockList(): Promise<CronTable> {
  const mine: CronJob[] = lines.map(([raw, command, enabled], i) => {
    const s = parse(raw)!
    return {
      id: `user:${i + 1}`,
      source: 'user',
      line: i + 1,
      schedule: s,
      command,
      enabled,
      next: nextRuns(s),
      editable: true,
    }
  })
  return delay({
    jobs: [...mine, ...system],
    env: [{ source: 'user', name: 'MAILTO', value: 'ops@davitek.com' }],
    zone: 'Asia/Ho_Chi_Minh',
    unreadable: [],
    version: 'demo',
    root: false,
    rootVersion: '',
    rootLocked: false,
  })
}

export function mockPreview(raw: string): Promise<CronPreview> {
  const s = parse(raw)
  return s ? delay({ schedule: s, next: nextRuns(s) }) : fail('INVALID_INPUT')
}

const index = (id: string) => Number(id.split(':')[1]) - 1

function render(i: number) {
  const [raw, command, enabled] = lines[i]!
  return `${enabled ? '' : '#'}${raw} ${command}`
}

export function mockPlan(c: CronChange): Promise<CronPlan> {
  if ((c.op === 'add' || c.op === 'edit') && !parse(c.schedule)) return fail('INVALID_INPUT')
  const after =
    c.op === 'add' || c.op === 'edit'
      ? `${c.schedule} ${c.command}`
      : c.op === 'delete'
        ? ''
        : `${c.op === 'disable' ? '#' : ''}${lines[index(c.id)]![0]} ${lines[index(c.id)]![1]}`
  return delay({
    command: 'crontab -l > /home/dangth/.crontab.bak-20261027T081005Z && crontab -',
    sudo: '',
    before: c.op === 'add' ? '' : render(index(c.id)),
    after,
    backup: '/home/dangth/.crontab.bak-20261027T081005Z',
    version: 'demo',
  })
}

export async function mockApply(c: CronChange): Promise<void> {
  await delay(null)
  const i = index(c.id)
  switch (c.op) {
    case 'add':
      lines = [...lines, [c.schedule, c.command, true]]
      break
    case 'edit':
      lines[i] = [c.schedule, c.command, lines[i]![2]]
      break
    case 'delete':
      lines = lines.filter((_, j) => j !== i)
      break
    default:
      lines[i]![2] = c.op === 'enable'
  }
}

export const mockRuns = (command: string): Promise<CronRuns> =>
  delay({
    lines: [3, 2, 1].map(
      (d) => `2026-10-${27 - d}T03:00:01+07:00 vps CRON[${900 + d}]: (dangth) CMD (${command})`,
    ),
    restricted: false,
    askSudo: false,
    sudo: 'sudo journalctl -t CRON -t CROND -n 5000 --no-pager -o short-iso',
  })
