import {
  onAccessInbox,
  onAccessLogin,
  onNotifyClear,
  onNotifyNew,
  type NotifyNew,
} from '../api/events'
import type { LogSource } from '../api/logs'
import { hasRuntime } from '../api/runtime'
import { formatPct } from '../format'
import { t } from '../i18n'

export type Level = 'info' | 'warn' | 'error'

export interface Notification {
  id: string
  level: Level
  title: string
  body: string
  serverID: string
  /** ms since epoch */
  at: number
  /** One button on the banner and in the list, such as "Show in Finder". */
  action?: { label: string; run: () => void }
}

/** The icon beside a notification. */
export function levelIcon(level: Level): 'info' | 'warning' {
  return level === 'info' ? 'info' : 'warning'
}

/** How long a banner stays; errors longer, since they need reading. */
export const BANNER_MS = { info: 6000, warn: 8000, error: 10000 } as const
/** Banners on screen at once; older ones step aside. */
export const MAX_BANNERS = 3

// Mock data matching the mockup, for the browser preview only; the real app
// starts empty and fills from notify:new.
const demo: Notification[] = hasRuntime
  ? []
  : [
      {
        id: 'n1',
        level: 'warn',
        title: t.demo.restarting,
        body: t.demo.restartingBody,
        serverID: 'dangth-vps',
        at: Date.now(),
      },
    ]

/** Opens the logs of what a health alert is about. */
export type ShowLogs = (serverID: string, source: LogSource) => void

/** Opens the Disk app at a mount. */
export type ShowDisk = (serverID: string, mount: string) => void

/** Opens the Packages app at its Updates section. */
export type ShowPackages = (serverID: string) => void

/**
 * Writes the text of a notify:new payload; serverName labels the server.
 * With showLogs, health alerts get a button to the failing unit's or
 * container's logs; with showDisk, a full disk opens the Disk app there; with
 * showPackages, the pending security fixes open the Packages app.
 */
export function describe(
  p: NotifyNew,
  serverName: string,
  at = Date.now(),
  showLogs?: ShowLogs,
  showDisk?: ShowDisk,
  showPackages?: ShowPackages,
): Notification {
  const base = { id: p.id, level: p.level, serverID: p.serverID, at }
  const target = p.target ?? ''
  const logs = (source: LogSource) =>
    showLogs && { label: t.notifications.showLogs, run: () => showLogs(p.serverID, source) }
  switch (p.kind) {
    case 'service-failed':
      return {
        ...base,
        title: t.notifications.serviceFailed(target.replace(/\.service$/, ''), serverName),
        body: t.notifications.serviceFailedBody,
        action: logs({ kind: 'journal', target }),
      }
    case 'cert-expiring':
      return {
        ...base,
        title:
          p.value < 0
            ? t.notifications.certExpired(serverName)
            : t.notifications.certExpiring(serverName),
        // A Let's Encrypt certificate this close to expiry should have
        // renewed already: say where to look.
        body: target.startsWith('/etc/letsencrypt/')
          ? `${t.notifications.certBody(target, p.value)} ${t.notifications.certRenewHint}`
          : t.notifications.certBody(target, p.value),
      }
    case 'security-updates':
      return {
        ...base,
        title: t.notifications.securityUpdates(p.value, serverName),
        body: t.notifications.securityUpdatesBody,
        action: showPackages && {
          label: t.notifications.showUpdates,
          run: () => showPackages(p.serverID),
        },
      }
    case 'container-restarting':
      return {
        ...base,
        title: t.notifications.containerRestarting(target, serverName),
        body: t.notifications.containerRestartingBody(p.value),
        action: logs({ kind: 'docker', target }),
      }
  }
  const title =
    p.kind === 'disk-high'
      ? t.notifications.diskHigh(serverName, p.mount ?? '/')
      : t.notifications.memHigh(serverName)
  const mount = p.mount ?? '/'
  return {
    ...base,
    title,
    body: t.notifications.overThreshold(formatPct(p.value), formatPct(p.threshold)),
    action:
      p.kind === 'disk-high' && showDisk
        ? { label: t.notifications.showDisk, run: () => showDisk(p.serverID, mount) }
        : undefined,
  }
}

class Notifications {
  /** Newest first. */
  list = $state<Notification[]>(demo)

  unread = $derived(this.list.length)
  /** Ids shown as banners in the corner, newest first. */
  bannerIds = $state<string[]>([])
  banners = $derived(this.bannerIds.flatMap((id) => this.list.find((n) => n.id === id) ?? []))

  // Plain map: timer handles are bookkeeping, not UI state.
  #timers = new Map<string, ReturnType<typeof setTimeout>>()

  /**
   * Listens to notify:new and notify:clear; nameOf turns a server id into
   * the name to show. Returns the function that stops listening.
   */
  init(
    nameOf: (serverID: string) => string,
    showLogs?: ShowLogs,
    showDisk?: ShowDisk,
    showAccess?: () => void,
    showRevoke?: (serverID: string, serial: string) => void,
    showPackages?: ShowPackages,
  ): () => void {
    if (!hasRuntime) return () => {}
    const stopNew = onNotifyNew((p) =>
      this.add(describe(p, nameOf(p.serverID), Date.now(), showLogs, showDisk, showPackages)),
    )
    const stopClear = onNotifyClear((p) => this.dismiss(p.id))
    // Davish Access: a request waits, or a certificate came back.
    const stopAccess = onAccessInbox((p) =>
      this.add({
        id: 'access-inbox',
        level: 'info',
        title: t.access.inboxTitle,
        body: p.granted.length
          ? t.access.inboxGranted
          : p.requests
            ? t.access.inboxRequests.replace('{n}', String(p.requests))
            : t.access.inboxLists,
        serverID: '',
        at: Date.now(),
        action: showAccess ? { label: t.apps.access, run: showAccess } : undefined,
      }),
    )
    // Someone logged in with a certificate (ADR 0054): who, where, when,
    // with a way to take the certificate back at once.
    const stopLogin = onAccessLogin((p) =>
      this.add({
        id: `access-login-${p.serial}-${p.time}`,
        level: 'info',
        title: t.access.loginTitle,
        body: t.access.loginBody
          .replace('{m}', p.member || p.user)
          .replace('{s}', p.serverName || nameOf(p.server))
          .replace('{t}', loginTime(p.time))
          .replace('{f}', p.from),
        serverID: p.server,
        at: Date.now(),
        action: showRevoke
          ? { label: t.access.log.revoke, run: () => showRevoke(p.server, p.serial) }
          : undefined,
      }),
    )
    return () => {
      stopNew()
      stopClear()
      stopAccess()
      stopLogin()
    }
  }

  /**
   * Adds n on top, replacing an earlier notification with the same id, and
   * shows it as a banner for a few seconds.
   */
  add(n: Notification) {
    this.list = [n, ...this.list.filter((x) => x.id !== n.id)]
    this.bannerIds = [n.id, ...this.bannerIds.filter((id) => id !== n.id)].slice(0, MAX_BANNERS)
    this.#schedule(n.id, BANNER_MS[n.level])
  }

  dismiss(id: string) {
    this.list = this.list.filter((n) => n.id !== id)
    this.hideBanner(id)
  }

  /** Empties the list and the banners at once (#440). Nothing on a server changes. */
  clear() {
    for (const timer of this.#timers.values()) clearTimeout(timer)
    this.#timers.clear()
    this.list = []
    this.bannerIds = []
  }

  /** Takes the banner away; the notification stays in the list. */
  hideBanner(id: string) {
    clearTimeout(this.#timers.get(id))
    this.#timers.delete(id)
    this.bannerIds = this.bannerIds.filter((x) => x !== id)
  }

  /** While the pointer rests on a banner it stays; leaving gives it a moment more. */
  holdBanner(id: string) {
    clearTimeout(this.#timers.get(id))
  }

  releaseBanner(id: string) {
    this.#schedule(id, 3000)
  }

  #schedule(id: string, ms: number) {
    clearTimeout(this.#timers.get(id))
    this.#timers.set(
      id,
      setTimeout(() => this.hideBanner(id), ms),
    )
  }
}

export const notifications = new Notifications()

/** sshd's journal writes +0700; Date wants +07:00. The time of day is enough. */
function loginTime(iso: string): string {
  const d = new Date(iso.replace(/([+-]\d\d)(\d\d)$/, '$1:$2'))
  return Number.isNaN(d.getTime())
    ? iso
    : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}
