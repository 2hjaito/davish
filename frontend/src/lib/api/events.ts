import { EventsOn } from '../../../wailsjs/runtime/runtime'
import { hasRuntime } from './runtime'
import type { FleetJob } from './fleet'
import type { LockState } from './lock'
import type { PullProgress } from './ollama'
import type { Tunnel } from './ports'
import type { ConnState, Platform } from './servers'

// Event names emitted by Go. Keep in sync with internal/events/events.go.
export const Events = {
  ConnStatus: 'conn:status',
  AccessInbox: 'access:inbox',
  AccessLogin: 'access:login',
  KeyxClaimed: 'keyx:claimed',
  KeyxSecond: 'keyx:second',
  KeyxSent: 'keyx:sent',
  KeyxReceived: 'keyx:received',
  KeyxEnded: 'keyx:ended',
  ConnHostKeyPrompt: 'conn:hostkey-prompt',
  ConnLoginCheck: 'conn:login-check',
  ConnLoginPrompt: 'conn:login-prompt',
  TermData: 'term:data',
  TermExit: 'term:exit',
  FleetJob: 'fleet:job',
  SysmonTick: 'sysmon:tick',
  SysmonStatus: 'sysmon:status',
  LogsLine: 'logs:line',
  LogsEnd: 'logs:end',
  TransferProgress: 'transfer:progress',
  TransferDone: 'transfer:done',
  NotifyNew: 'notify:new',
  NotifyClear: 'notify:clear',
  AuditEntry: 'audit:entry',
  LockState: 'lock:state',
  TunnelChanged: 'tunnel:changed',
  OllamaPull: 'ollama:pull',
  OllamaChat: 'ollama:chat',
  DatabaseExport: 'database:export',
  AssistantEvent: 'assistant:event',
} as const

export type EventName = (typeof Events)[keyof typeof Events]

export type Unsubscribe = () => void

export interface ConnStatus {
  serverID: string
  state: ConnState
  error?: { code: string; message: string }
  /** The technical cause of error, home folder hidden, for a bug report. */
  detail?: string
  /** ssh-keygen -R for the dialog only; never copied into the bug report. */
  removeCommand?: string
  hostKeyRevoked?: boolean
  /** Set once the server is connected. */
  platform?: Platform
  /** Logo key of the server's system, once known. */
  distro?: string
}

export interface HostKeyPrompt {
  serverID: string
  host: string
  keyType: string
  fingerprint: string
}

/**
 * Questions a server asked during login that only the person can answer:
 * a one-time code, a Duo choice (keyboard-interactive, ADR 0059). Name,
 * instruction and the questions are the server's words, plain text.
 */
export interface LoginPrompt {
  id: string
  serverID: string
  /** The address that asks: a jump host's when a hop asks. */
  host: string
  name: string
  instruction: string
  questions: { text: string; echo: boolean }[]
}

/**
 * A sign-in the server asked for during login, with a link to finish it
 * (Tailscale SSH in check mode, #432). The login waits until it is done.
 */
export interface LoginCheck {
  serverID: string
  /** The address that asked: a jump host's when the check comes from a hop. */
  host: string
  /** The server's banner, control characters removed. */
  message: string
  /** An https link, opened only when the user asks. */
  url: string
}

export interface TermData {
  id: string
  b64: string
}

export interface TermExit {
  id: string
  code: number
}

/**
 * Why a server has no readings (internal/sysmon/status.go). The first
 * sysmon:tick that follows clears it.
 */
export interface SysmonStatus {
  serverID: string
  /** 'unsupported': no collector for this OS. 'error': it runs but nothing comes back. */
  state: 'unsupported' | 'error'
  os: Platform
  message?: string
}

/** Percent for cpu, disk and GPU load; bytes for memory; bytes per second for rates. */
export interface SysmonTick {
  serverID: string
  cpu: number
  memUsed: number
  memTotal: number
  /** Filesystem of /. */
  diskPct: number
  rxBps: number
  txBps: number
  load1: number
  /** Seconds since boot. */
  uptime: number
  load5: number
  load15: number
  procs: number
  cpuSplit: { user: number; system: number; iowait: number; steal: number }
  cores: number[]
  memCache: number
  memFree: number
  swapTotal: number
  swapUsed: number
  readBps: number
  writeBps: number
  disks: { name: string; readBps: number; writeBps: number }[]
  mounts: Mount[]
  ifaces: NetIface[]
  gpus: Gpu[]
  /**
   * The CPU's own temperature and the thresholds its sensor reports. Absent
   * when no sensor answered, which is not the same as 0 °C.
   */
  cpuTemp?: CpuTemp
}

/** One CPU sensor reading, in °C. */
export interface CpuTemp {
  temp: number
  /** The sensor's own high threshold; absent when it reports none. */
  max?: number
  /** The sensor's own critical threshold; absent when it reports none. */
  crit?: number
  /** What reported it: coretemp, k10temp, x86_pkg_temp, ACPI. */
  source?: string
  /** The channel inside that source: "Package id 0", "Tctl", "Core 2". */
  label?: string
}

export interface Mount {
  device: string
  path: string
  size: number
  used: number
  avail: number
  pct: number
}

export interface NetIface {
  name: string
  rxBps: number
  txBps: number
  rxTotal: number
  txTotal: number
}

/** Readings the driver does not report are -1. */
export interface Gpu {
  index: number
  name: string
  /**
   * The kernel driver of a DRM card (nouveau, amdgpu, i915), which says why a
   * reading is missing; nvidia-smi's cards have none.
   */
  driver?: string
  util: number
  memUsed: number
  memTotal: number
  /** °C */
  temp: number
  /** Watts */
  power: number
}

/**
 * A reading that stayed over its threshold (internal/sysmon/alert.go). The
 * text is written here from kind; id repeats for the same server and reading.
 */
export interface NotifyNew {
  id: string
  level: 'info' | 'warn' | 'error'
  serverID: string
  kind:
    | 'mem-high'
    | 'disk-high'
    | 'service-failed'
    | 'container-restarting'
    | 'cert-expiring'
    | 'security-updates'
  /**
   * Percent for mem-high and disk-high; total restarts for
   * container-restarting; days left (negative once expired) for cert-expiring;
   * pending fixes for security-updates.
   */
  value: number
  threshold: number
  /** Mount path, for disk-high. */
  mount?: string
  /** The unit, container or certificate file of a health alert. */
  target?: string
}

/** The id of a notification to dismiss (internal/packages Clear). */
export interface NotifyClear {
  id: string
}

/** Total is 0 until a folder has been walked; bps is bytes per second. */
export interface TransferProgress {
  jobID: string
  done: number
  total: number
  bps: number
}

export interface TransferDone {
  jobID: string
  canceled?: boolean
  error?: { code: string; message: string }
}

/** A batch of lines of one log stream, at most every 100ms. */
export interface LogsLine {
  streamID: string
  lines: string[]
}

/** A log stream is over; no error when the user stopped it. */
export interface LogsEnd {
  streamID: string
  error?: { code: string; message: string }
  /** The same command with sudo, with CMD_NEEDS_ROOT. */
  sudo?: string
}

/** A command the app ran on a server (internal/audit). */
export interface AuditEntry {
  id: number
  /** ms since epoch, when it started. */
  time: number
  serverID: string
  /** The app it ran for: services, docker, logs, files, editor. */
  app: string
  command: string
  /** -1 when it did not finish (connection lost) or is a stream that runs until stopped. */
  exit: number
  durMs: number
  /** Run for an action that changes the server, not a read (.claude/docs/adr/0022). */
  mutating?: boolean
  /** Content went on stdin; it is never recorded. */
  input?: boolean
}

function on<T>(name: EventName, handler: (payload: T) => void): Unsubscribe {
  return EventsOn(name, (payload: T) => handler(payload))
}

export const onConnStatus = (h: (p: ConnStatus) => void) => on(Events.ConnStatus, h)
/** Davish Access: requests or certificates arrived through the account. */
/** Davish Access: a certificate login on a connected server (ADR 0054). */
export interface AccessLogin {
  server: string
  serverName: string
  time: string
  user: string
  from: string
  keyId: string
  serial: string
  member: string
}
export const onAccessLogin = (h: (p: AccessLogin) => void) => on(Events.AccessLogin, h)
export const onAccessInbox = (
  h: (p: { requests: number; granted: string[]; lists: number }) => void,
) => on(Events.AccessInbox, h)

/** A key handoff (internal/keyx): what happened to the transfer id. */
export interface KeyxEvent {
  id: string
  device?: string
  key?: import('./keys').LocalKey
  reason?: string
  /** On a computer receiving from a phone: the digits to type there. */
  digits?: string
}
export function onKeyx(
  name: 'keyx:claimed' | 'keyx:second' | 'keyx:sent' | 'keyx:received' | 'keyx:ended',
  h: (p: KeyxEvent) => void,
): Unsubscribe {
  if (hasRuntime) return on(name, h)
  // The browser preview: the sample transfer in apps/keys/keyxMock.
  let off: Unsubscribe = () => {}
  let gone = false
  void import('../../apps/keys/keyxMock').then((m) => {
    if (!gone) off = m.on(name, h)
  })
  return () => {
    gone = true
    off()
  }
}
export const onHostKeyPrompt = (h: (p: HostKeyPrompt) => void) => on(Events.ConnHostKeyPrompt, h)
export const onLoginCheck = (h: (p: LoginCheck) => void) => on(Events.ConnLoginCheck, h)
export const onLoginPrompt = (h: (p: LoginPrompt) => void) => on(Events.ConnLoginPrompt, h)
export const onTermData = (h: (p: TermData) => void) => on(Events.TermData, h)
export const onTermExit = (h: (p: TermExit) => void) => on(Events.TermExit, h)
export const onFleetJob = (h: (p: FleetJob) => void) => on(Events.FleetJob, h)
export const onSysmonTick = (h: (p: SysmonTick) => void) => on(Events.SysmonTick, h)
export const onSysmonStatus = (h: (p: SysmonStatus) => void) => on(Events.SysmonStatus, h)
export const onNotifyNew = (h: (p: NotifyNew) => void) => on(Events.NotifyNew, h)
export const onNotifyClear = (h: (p: NotifyClear) => void) => on(Events.NotifyClear, h)
export const onTransferProgress = (h: (p: TransferProgress) => void) =>
  on(Events.TransferProgress, h)
export const onTransferDone = (h: (p: TransferDone) => void) => on(Events.TransferDone, h)
export const onLogsLine = (h: (p: LogsLine) => void) => on(Events.LogsLine, h)
export const onLogsEnd = (h: (p: LogsEnd) => void) => on(Events.LogsEnd, h)
export const onAuditEntry = (h: (p: AuditEntry) => void) => on(Events.AuditEntry, h)
export const onLockState = (h: (p: LockState) => void) => on(Events.LockState, h)

export const onTunnelChanged = (h: (p: Tunnel[]) => void) => on(Events.TunnelChanged, h)

/** Rows written so far by the table export running. */
export interface DatabaseExportProgress {
  serverID: string
  rows: number
}

export const onDatabaseExport = (h: (p: DatabaseExportProgress) => void) =>
  on(Events.DatabaseExport, h)

/** A piece of a chat reply; the last one has done set. */
export interface OllamaChatEvent {
  streamID: string
  /** Reply text since the last event. */
  delta: string
  /** The model's reasoning since the last event, for models that send it apart. */
  thinking?: string
  done: boolean
  canceled?: boolean
  evalCount?: number
  evalDurationNs?: number
  error?: { code: string; message: string }
}

export const onOllamaPull = (h: (p: PullProgress) => void) => on(Events.OllamaPull, h)
export const onOllamaChat = (h: (p: OllamaChatEvent) => void) => on(Events.OllamaChat, h)

/** One thing the Assistant's agent did (internal/assistant/stream.go). */
export interface AssistantEvent {
  session: string
  kind: 'ready' | 'text' | 'tool' | 'toolResult' | 'done' | 'error' | 'exit'
  text?: string
  /** The Davish tool called, without its mcp__davish__ prefix. */
  tool?: string
  /** Pairs a tool call with its result. */
  id?: string
  input?: Record<string, unknown>
  failed?: boolean
}

export const onAssistantEvent = (h: (p: AssistantEvent) => void) => on(Events.AssistantEvent, h)
