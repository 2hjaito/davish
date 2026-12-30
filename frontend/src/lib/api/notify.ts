// Typed wrappers for the Notify bindings (internal/app/notify.go, ADR 0056).
import * as App from '../../../wailsjs/go/app/App'

import { hasRuntime } from './runtime'

export type ChannelKind = 'telegram' | 'zalo' | 'discord' | 'wecom' | 'ntfy' | 'webhook'

export const CHANNEL_KINDS: ChannelKind[] = [
  'telegram',
  'zalo',
  'discord',
  'wecom',
  'ntfy',
  'webhook',
]

export interface Channel {
  name: string
  kind: ChannelKind
  /** KEY → value; secrets come back masked. */
  fields: Record<string, string>
}

export interface NotifyStatus {
  script: string
  installed: boolean
  version: number
  current: boolean
  channels: Channel[]
}

export interface UninstallPlan {
  files: string[]
  folders: string[]
  kept: string[]
}

/** A setting of a kind of channel, as the form shows it. */
export interface FieldSpec {
  key: string
  required: boolean
  secret: boolean
  placeholder: string
}

export const FIELDS: Record<ChannelKind, FieldSpec[]> = {
  telegram: [
    { key: 'TOKEN', required: true, secret: true, placeholder: '123456789:AA…' },
    { key: 'CHAT_ID', required: true, secret: false, placeholder: '-1001234567890' },
  ],
  zalo: [
    { key: 'TOKEN', required: true, secret: true, placeholder: '123456789:abc…' },
    { key: 'CHAT_ID', required: true, secret: false, placeholder: 'abc.xyz' },
  ],
  discord: [
    {
      key: 'URL',
      required: true,
      secret: true,
      placeholder: 'https://discord.com/api/webhooks/…',
    },
  ],
  wecom: [
    {
      key: 'URL',
      required: true,
      secret: true,
      placeholder: 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…',
    },
  ],
  ntfy: [
    { key: 'URL', required: true, secret: true, placeholder: 'https://ntfy.sh/my-topic' },
    { key: 'TOKEN', required: false, secret: true, placeholder: 'tk_…' },
  ],
  webhook: [
    { key: 'URL', required: true, secret: true, placeholder: 'https://example.com/hook' },
    { key: 'HEADER', required: false, secret: true, placeholder: 'Authorization: Bearer …' },
  ],
}

/** The same rule as the Go side: 1–32 of a-z, 0-9, _ and -, not "all". */
export const validName = (n: string): boolean => /^[a-z0-9_-]{1,32}$/.test(n) && n !== 'all'

// The browser preview has no server: a Telegram and a Zalo channel.
let demo: NotifyStatus = {
  script: '/home/dangth/.local/bin/davish-notify',
  installed: true,
  version: 1,
  current: true,
  channels: [
    { name: 'ops', kind: 'telegram', fields: { TOKEN: '1234…wXyZ', CHAT_ID: '-100987654321' } },
    { name: 'zalo', kind: 'zalo', fields: { TOKEN: '5678…abcd', CHAT_ID: 'abc.xyz' } },
  ],
}

export const notifyStatus = (serverID: string): Promise<NotifyStatus> =>
  hasRuntime
    ? (App.NotifyStatus(serverID) as Promise<NotifyStatus>)
    : Promise.resolve(structuredClone(demo))

export async function notifySaveChannel(
  serverID: string,
  ch: Channel,
  replace: boolean,
): Promise<void> {
  if (hasRuntime) return App.NotifySaveChannel(serverID, ch, replace)
  const masked = { ...ch, fields: { ...ch.fields } }
  for (const f of FIELDS[ch.kind]) {
    const v = masked.fields[f.key] ?? ''
    if (f.secret && v.length > 8) masked.fields[f.key] = `${v.slice(0, 4)}…${v.slice(-4)}`
  }
  demo = {
    ...demo,
    channels: [...demo.channels.filter((c) => c.name !== ch.name), masked].sort((a, b) =>
      a.name.localeCompare(b.name),
    ),
  }
}

export async function notifyRemoveChannel(serverID: string, name: string): Promise<void> {
  if (hasRuntime) return App.NotifyRemoveChannel(serverID, name)
  demo = { ...demo, channels: demo.channels.filter((c) => c.name !== name) }
}

export const notifyTest = (serverID: string, name: string, message: string): Promise<string> =>
  hasRuntime ? App.NotifyTest(serverID, name, message) : Promise.resolve('')

export const notifyUninstallPlan = (serverID: string): Promise<UninstallPlan> =>
  hasRuntime
    ? App.NotifyUninstallPlan(serverID)
    : Promise.resolve({
        files: [
          demo.script,
          ...demo.channels.map((c) => `/home/dangth/.config/davish-notify/channels/${c.name}.conf`),
        ],
        folders: [
          '/home/dangth/.config/davish-notify/channels',
          '/home/dangth/.config/davish-notify',
        ],
        kept: [],
      })

export async function notifyUninstall(serverID: string): Promise<UninstallPlan> {
  if (hasRuntime) return App.NotifyUninstall(serverID)
  const plan = await notifyUninstallPlan(serverID)
  demo = { ...demo, installed: false, version: 0, current: false, channels: [] }
  return plan
}

/** How copying one channel to one server went (internal/notify CopyResult). */
export interface CopyResult {
  server: string
  name: string
  error?: string
  /** FS_EXISTS: a channel of that name is there and replace was not given. */
  code?: string
}

/** Sets up channels of server from on the servers in to. */
export const notifyCopy = (
  from: string,
  names: string[],
  to: string[],
  replace: boolean,
): Promise<CopyResult[]> =>
  hasRuntime
    ? (App.NotifyCopy(from, names, to, replace) as Promise<CopyResult[]>)
    : Promise.resolve(
        to.flatMap((server) =>
          names.map((name) =>
            name === 'ops' && !replace
              ? { server, name, error: 'a channel named ops exists', code: 'FS_EXISTS' }
              : { server, name },
          ),
        ),
      )
