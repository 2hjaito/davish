// A README for a server, written from what Davish already reads: no AI,
// no guessing. Each part says when it could not be read; the user's own
// notes close it, as typed.

/** A part of the README: its items, why it could not be read, or absent. */
export type Part<T> = { items: T[] } | { error: string } | undefined

export interface ReadmeSite {
  names: string[]
  /** proxy_pass targets, or the folder served. */
  serves: string[]
  https: boolean
  /** Unix seconds of the first certificate's expiry, when readable. */
  expires?: number
  enabled: boolean
}

export interface ReadmeContainer {
  name: string
  image: string
  state: string
  ports: string
}

export interface ReadmePort {
  port: number
  process?: string
  exposed: 'yes' | 'no' | 'unknown'
}

export interface ReadmeJob {
  /** The cron schedule as written, or @reboot. */
  when: string
  /** The program only, never its arguments: a command line may hold a password. */
  program: string
  user?: string
}

export interface ReadmeData {
  name: string
  host: string
  at: Date
  system?: {
    os: string
    kernel?: string
    cpu?: string
    threads?: number
    memTotal?: number
    virt?: string
    timezone?: string
  }
  sites?: Part<ReadmeSite>
  services?: Part<string>
  containers?: Part<ReadmeContainer>
  ports?: Part<ReadmePort>
  cron?: Part<ReadmeJob>
  notes: string
}

/** The words of the README, in the user's language. */
export interface ReadmeWords {
  generated: (date: string) => string
  system: string
  websites: string
  services: string
  containers: string
  ports: string
  cron: string
  notes: string
  notesEmpty: string
  none: string
  unreadable: (why: string) => string
  https: (until: string) => string
  httpsNoDate: string
  httpOnly: string
  disabled: string
  publicPort: string
  threads: (n: number) => string
}

/** System and helper units that say nothing about what this server is for. */
const PLUMBING =
  /^(systemd-|dbus|cron|crond|ssh|sshd|rsyslog|getty@|serial-getty@|user@|polkit|snapd|multipathd|networkd-dispatcher|unattended-upgrades|udisks2|ModemManager|accounts-daemon|irqbalance|packagekit|thermald|fwupd|chrony|chronyd|ntp|ntpd|systemd|containerd|qemu-guest-agent|open-vm-tools|vgauth|rpcbind|atd|auditd|firewalld|NetworkManager|wpa_supplicant|avahi-daemon|cups|bluetooth|upower|rtkit-daemon|lvm2-|blk-availability|getty|console-|kmod|plymouth|tuned|gssproxy|sssd|cloud-|walinuxagent|google-|amazon-ssm-agent|hv-kvp-daemon|haveged|rngd|smartd|mdmonitor|lxcfs|apport|whoopsie|kerneloops|power-profiles-daemon|switcheroo-control|colord|gdm|lightdm|sddm|session-)/

/** Services worth a line: running ones that are not the system's own plumbing. */
export function servicesOf(
  units: readonly { name: string; active: string; sub: string }[],
): string[] {
  return units
    .filter((u) => u.active === 'active' && u.sub === 'running' && u.name.endsWith('.service'))
    .map((u) => u.name.replace(/\.service$/, ''))
    .filter((n) => !PLUMBING.test(n))
    .sort()
}

/** The program of a cron command, without its arguments or leading VAR=value. */
export function programOf(command: string): string {
  const words = command.trim().split(/\s+/)
  const first = words.find((w) => !/^[A-Za-z_][A-Za-z0-9_]*=/.test(w)) ?? ''
  return first.replace(/[;&|].*$/, '')
}

const day = (unix: number) => new Date(unix * 1000).toISOString().slice(0, 10)

function gib(bytes: number): string {
  const g = bytes / 1024 ** 3
  return g >= 10 ? `${Math.round(g)} GB` : `${g.toFixed(1)} GB`
}

/** Markdown for d, in w's language. Every value is escaped where it could break a line. */
export function renderReadme(d: ReadmeData, w: ReadmeWords): string {
  const out: string[] = [
    `# ${md(d.name)} (${md(d.host)})`,
    '',
    `_${w.generated(day(d.at.getTime() / 1000))}_`,
  ]

  if (d.system) {
    const s = d.system
    const facts = [
      s.os,
      s.kernel && `kernel ${s.kernel}`,
      s.cpu,
      s.threads && w.threads(s.threads),
      s.memTotal && `${gib(s.memTotal)} RAM`,
      s.virt,
      s.timezone,
    ].filter(Boolean)
    out.push('', `## ${w.system}`, '', facts.map((f) => md(String(f))).join(' · '))
  }

  part(out, w.websites, d.sites, w, (s) => {
    const tls = s.https ? (s.expires ? w.https(day(s.expires)) : w.httpsNoDate) : w.httpOnly
    const to = s.serves.length > 0 ? ` → ${s.serves.map(code).join(', ')}` : ''
    const off = s.enabled ? '' : ` · ${w.disabled}`
    return `- ${s.names.map(md).join(', ')}${to} · ${tls}${off}`
  })
  part(out, w.services, d.services, w, (s) => `- ${code(s)}`)
  part(out, w.containers, d.containers, w, (c) => {
    const ports = c.ports ? ` · ${code(c.ports)}` : ''
    return `- ${code(c.name)} (${md(c.image)}) · ${md(c.state)}${ports}`
  })
  part(out, w.ports, d.ports, w, (p) => {
    const who = p.process ? ` ${code(p.process)}` : ''
    return `- ${p.port}${who}${p.exposed === 'yes' ? ` · ${w.publicPort}` : ''}`
  })
  part(out, w.cron, d.cron, w, (j) => {
    const user = j.user ? ` (${md(j.user)})` : ''
    return `- ${code(j.when)} ${code(j.program)}${user}`
  })

  out.push('', `## ${w.notes}`, '', d.notes.trim() || `_${w.notesEmpty}_`)
  return out.join('\n') + '\n'
}

function part<T>(
  out: string[],
  title: string,
  p: Part<T>,
  w: ReadmeWords,
  line: (item: T) => string,
) {
  if (!p) return
  out.push('', `## ${title}`, '')
  if ('error' in p) out.push(`_${w.unreadable(p.error)}_`)
  else if (p.items.length === 0) out.push(`_${w.none}_`)
  else out.push(...p.items.map(line))
}

/** Text that is not Markdown: what would start a list, a heading or a link is escaped. */
function md(s: string): string {
  return s.replace(/[\\`*_[\]<>#|]/g, '\\$&').replace(/\s*\n\s*/g, ' ')
}

/** Inline code; a backtick inside widens the fence. */
function code(s: string): string {
  const one = s.replace(/\s*\n\s*/g, ' ')
  return one.includes('`') ? `\`\` ${one} \`\`` : `\`${one}\``
}
