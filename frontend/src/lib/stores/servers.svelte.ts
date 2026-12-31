import {
  onConnStatus,
  onHostKeyPrompt,
  onLoginCheck,
  onLoginPrompt,
  type HostKeyPrompt,
  type LoginCheck,
  type LoginPrompt,
} from '../api/events'
import { type ErrorCode, toUserError } from '../api/errors'
import { hasRuntime } from '../api/runtime'
import * as api from '../api/servers'
import { t } from '../i18n'
import type { ConnState, Platform, ServerDraft, ServerInfo } from '../api/servers'
import { displayOrder } from '../shell/groups'
import { dockPins } from './dock.svelte'
import { load, save } from './persist'
import { settings, type StartupView } from './settings.svelte'
import { shortcuts } from './shortcuts.svelte'
import { workspaceToOpen } from './workspace'

export type { ConnState, Platform }

export interface Server extends ServerInfo {
  /** Why the last attempt failed, when state is 'failed'. */
  error?: ErrorCode
  /** The backend's English message and technical cause of error, for a bug report. */
  errorMessage?: string
  errorDetail?: string
  /** ssh-keygen -R for a known_hosts mismatch; kept out of the bug report. */
  removeCommand?: string
  /** The server's OS, known once it has connected; kept across reconnects. */
  platform?: Platform
}

// Shown in a plain browser (vite dev, previews), where there is no Go side.
const demoServers: Server[] = [
  {
    id: 'dangth-vps',
    name: 'dangth-vps',
    distro: 'ubuntu',
    host: 'vps.dangth.dev',
    port: 22,
    user: 'dangth',
    auth: 'agent',
    hasPassword: false,
    hasPassphrase: false,
    state: 'connected',
  },
  {
    id: 'shop-web',
    name: 'shop-web',
    distro: 'debian',
    host: 'web.shop.example',
    port: 22,
    user: 'deploy',
    auth: 'agent',
    hasPassword: false,
    hasPassphrase: false,
    state: 'connected',
  },
  {
    id: 'shop-db',
    name: 'shop-db',
    distro: 'rocky',
    host: 'db.shop.example',
    port: 22,
    user: 'deploy',
    auth: 'agent',
    hasPassword: false,
    hasPassphrase: false,
    state: 'connected',
  },
  {
    id: 'nas',
    name: t.demo.nas,
    distro: 'linux',
    host: '192.168.1.20',
    port: 22,
    user: 'dangth',
    auth: 'password',
    tag: 'local',
    color: '#16a067',
    hasPassword: true,
    hasPassphrase: false,
    state: 'disconnected',
  },
]

class Servers {
  // The browser preview shows the first-run welcome page with ?welcome.
  list = $state<Server[]>(
    hasRuntime || (typeof location !== 'undefined' && location.search.includes('welcome'))
      ? []
      : demoServers,
  )
  activeId = $state(load('activeServer', { id: '' }).id || (hasRuntime ? '' : 'dangth-vps'))
  /** A host key waiting for the user to accept it. */
  hostKeyPrompt = $state<HostKeyPrompt | null>(null)
  /** A sign-in the server waits for during login, with its link (#432). */
  loginCheck = $state<LoginCheck | null>(null)
  /**
   * Questions servers asked during login, oldest first (ADR 0059). Connect
   * all may bring several; the dialog shows one at a time.
   */
  loginPrompts = $state<LoginPrompt[]>([])
  /** A proxy command waiting for the user to see it before it runs (ADR 0031). */
  proxyPrompt = $state<{ serverID: string; name: string; command: string; hash: string } | null>(
    null,
  )
  /** The server whose failed connection the error dialog shows. */
  failureOf = $state<string | null>(null)
  /** True once the list has been loaded from Go (always true in a browser). */
  ready = $state(!hasRuntime)
  // Servers a Connect all run is connecting (#282): a new host key, a proxy
  // command to confirm or a failure waits in the run's summary instead of
  // opening one dialog after another. Kept until the run ends, as the
  // status event can come after the connect call returns.
  #hushed = new Set<string>()

  /** Keeps ids from opening dialogs until the returned function is called. */
  hush(ids: readonly string[]): () => void {
    for (const id of ids) this.#hushed.add(id)
    return () => {
      for (const id of ids) this.#hushed.delete(id)
    }
  }

  active = $derived(this.list.find((s) => s.id === this.activeId))

  /** The server's OS; 'unknown' until it has connected. */
  platformOf(id: string): Platform {
    return this.list.find((s) => s.id === id)?.platform ?? 'unknown'
  }

  /** SSH unless the server was saved as SFTP-only or Remote Desktop. */
  protocolOf(id: string): 'ssh' | 'sftp' | 'rdp' {
    return this.list.find((s) => s.id === id)?.protocol ?? 'ssh'
  }

  /** True when the server must not run a command. */
  sftpOnly(id: string): boolean {
    return this.protocolOf(id) === 'sftp'
  }

  /** True when the server opens in Remote Desktop, not in this desktop. */
  rdp(id: string): boolean {
    return this.protocolOf(id) === 'rdp'
  }

  /** What the app opened with, once init has read the setting. */
  launchView = $state<StartupView | null>(null)

  /** Loads the saved servers and starts listening to connection events. */
  async init(): Promise<() => void> {
    if (!hasRuntime) return () => {}
    const offStatus = onConnStatus((st) => {
      const s = this.list.find((x) => x.id === st.serverID)
      if (!s) return
      s.state = st.state
      if (st.platform) s.platform = st.platform
      if (st.distro) s.distro = st.distro
      s.error = st.error ? toUserError(st.error).code : undefined
      s.errorMessage = st.error?.message
      s.errorDetail = st.detail
      s.removeCommand = st.removeCommand
      // The login the sign-in was for has ended, one way or the other.
      if (this.loginCheck?.serverID === s.id && st.state !== 'connecting') this.loginCheck = null
      if (st.state !== 'connecting')
        this.loginPrompts = this.loginPrompts.filter((p) => p.serverID !== s.id)
      // A new host key and a proxy command nobody confirmed have their own
      // dialogs; every other failure opens the error dialog, so the cause can
      // be read and copied.
      if (this.#hushed.has(s.id)) return
      if (st.state === 'failed' && s.error === 'CONN_PROXY_UNCONFIRMED') void this.askProxy(s.id)
      else if (st.state === 'failed' && s.error !== 'CONN_HOSTKEY_UNKNOWN') this.failureOf = s.id
      else if (this.failureOf === s.id && st.state !== 'failed') this.failureOf = null
    })
    const offPrompt = onHostKeyPrompt((p) => {
      if (!this.#hushed.has(p.serverID)) this.hostKeyPrompt = p
    })
    // Shown even during Connect all: the login waits for the person, and
    // nothing else would tell them.
    const offCheck = onLoginCheck((c) => {
      this.loginCheck = c
    })
    // A question waits for the person whatever else is going on.
    const offQuestion = onLoginPrompt((p) => {
      this.loginPrompts = [...this.loginPrompts.filter((q) => q.serverID !== p.serverID), p]
    })
    await this.reload()
    this.ready = true
    // Restoring the last server must not start Remote Desktop. An RDP id,
    // or none, opens the first server that is not RDP.
    const open = workspaceToOpen(this.list, this.activeId)
    if (open !== this.activeId) {
      this.activeId = open
      save('activeServer', { id: open })
    }
    // #273, #281: only "last" connects on its own; "all" opens the overview
    // (Desktop does that) and "none" waits for a click.
    this.launchView = settings.settleStartup(this.list.length > 0)
    if (this.launchView === 'last' && this.activeId) void this.ensureConnected(this.activeId)
    return () => {
      offStatus()
      offPrompt()
      offCheck()
      offQuestion()
    }
  }

  async reload() {
    this.list = await api.listServers()
  }

  select(id: string) {
    const s = this.list.find((x) => x.id === id)
    if (!s) return
    // Remote Desktop is not a workspace. The card opens mstsc or FreeRDP.
    if (s.protocol === 'rdp') {
      void this.openRDP(id)
      return
    }
    this.activeId = id
    save('activeServer', { id })
    void this.ensureConnected(id)
  }

  /** Starts the system Remote Desktop client. A failure opens the error dialog. */
  async openRDP(id: string): Promise<void> {
    try {
      await api.launchRDP(id)
    } catch (err) {
      const u = toUserError(err)
      const s = this.list.find((x) => x.id === id)
      if (s) {
        s.error = u.code
        s.errorMessage = u.message
      }
      this.failureOf = id
    }
  }

  /** `⌘1…⌘9`: by the order the server menu shows, which is folder by folder. */
  selectIndex(i: number) {
    const s = displayOrder(this.list)[i]
    if (s) this.select(s.id)
  }

  /** Connects a server that is idle or failed; errors land on the server. */
  async ensureConnected(id: string) {
    const s = this.list.find((x) => x.id === id)
    // Connecting an RDP server over SSH fails, and must not start the client.
    if (
      !hasRuntime ||
      !s ||
      s.protocol === 'rdp' ||
      (s.state !== 'disconnected' && s.state !== 'failed')
    )
      return
    s.error = s.errorMessage = s.errorDetail = s.removeCommand = undefined
    try {
      await api.connect(id)
    } catch (e) {
      // conn:status already marked it failed with the cause; keep the
      // reason when the event did not carry one.
      if (!s.error) {
        const ue = toUserError(e)
        s.error = ue.code
        s.errorMessage = ue.detail
      }
    }
  }

  /** Saves a new or edited server and returns it; throws a UserError. */
  /**
   * Moves servers into a folder ('' takes them out), one save each, without
   * connecting: a person rearranging ten servers should not log in to ten
   * servers to do it (#711).
   */
  async setGroup(ids: readonly string[], group: string): Promise<number> {
    let moved = 0
    for (const id of ids) {
      const s = this.list.find((x) => x.id === id)
      if (!s || (s.group ?? '') === group) continue
      // save() reloads the list, so the new folder shows without a refresh.
      await this.save({ ...api.draftFrom(s), group })
      moved++
    }
    return moved
  }

  async save(draft: ServerDraft): Promise<Server> {
    const saved = await api.saveServer(draft)
    await this.reload()
    return saved
  }

  /** Imports ~/.ssh/config hosts and returns the servers added; throws a UserError. */
  async importHosts(aliases: string[]): Promise<Server[]> {
    try {
      return await api.importConfigHosts(aliases)
    } finally {
      await this.reload()
    }
  }

  /** Imports Ansible inventory hosts and returns the servers added; throws a UserError. */
  async importInventory(path: string, names: string[]): Promise<Server[]> {
    try {
      return await api.importInventoryHosts(path, names)
    } finally {
      await this.reload()
    }
  }

  /** Imports PuTTY sessions and returns the servers added; throws a UserError. */
  async importPutty(names: string[]): Promise<Server[]> {
    try {
      return await api.importPutty(names)
    } finally {
      await this.reload()
    }
  }

  /** Imports Tabby profiles by id and returns the servers added; throws a UserError. */
  async importTabby(path: string, ids: string[]): Promise<Server[]> {
    try {
      return await api.importTabby(path, ids)
    } finally {
      await this.reload()
    }
  }

  /** Imports Voltius connections by id and returns the servers added; throws a UserError. */
  async importVoltius(path: string, ids: string[], withPasswords: boolean): Promise<Server[]> {
    try {
      return await api.importVoltius(path, ids, withPasswords)
    } finally {
      await this.reload()
    }
  }

  /** Imports FinalShell connections by id and returns the servers added; throws a UserError. */
  async importFinalShell(dir: string, ids: string[]): Promise<Server[]> {
    try {
      return await api.importFinalShell(dir, ids)
    } finally {
      await this.reload()
    }
  }

  async remove(id: string) {
    await api.deleteServer(id)
    shortcuts.forgetServer(id)
    dockPins.forgetServer(id)
    await this.reload()
    // select() on an RDP server starts the client. Deleting the open
    // server must not do that, including when the first one left is RDP.
    if (this.activeId === id) {
      const next = workspaceToOpen(this.list, '')
      if (next) this.select(next)
      else {
        this.activeId = ''
        save('activeServer', { id: '' })
      }
    }
  }

  async reorder(ids: string[]) {
    // Optimistic, so dragging feels instant; reload restores on failure.
    const byId = new Map(this.list.map((s) => [s.id, s]))
    this.list = ids.flatMap((id) => byId.get(id) ?? [])
    try {
      await api.reorderServers(ids)
    } catch (e) {
      await this.reload()
      throw e
    }
  }

  async reconnect(id: string) {
    const s = this.list.find((x) => x.id === id)
    if (s) s.state = 'disconnected'
    await this.ensureConnected(id)
  }

  async disconnect(id: string) {
    if (hasRuntime) await api.disconnect(id)
    else {
      // The browser preview has no conn:status to report it.
      const s = this.list.find((x) => x.id === id)
      if (s) s.state = 'disconnected'
    }
  }

  /** Trusts the prompted host key and connects. */
  async acceptHostKey() {
    const p = this.hostKeyPrompt
    this.hostKeyPrompt = null
    if (p) await api.acceptHostKey(p.serverID, p.fingerprint)
  }

  rejectHostKey() {
    this.hostKeyPrompt = null
  }

  /** Gives up on the sign-in the server waits for, and on that login. */
  async cancelLoginCheck() {
    const c = this.loginCheck
    this.loginCheck = null
    if (c) await this.disconnect(c.serverID)
  }

  /** Sends the answers to the first open login question. */
  async answerLoginPrompt(answers: string[]) {
    const p = this.loginPrompts[0]
    if (!p) return
    this.loginPrompts = this.loginPrompts.slice(1)
    await api.answerLoginPrompt(p.id, answers)
  }

  /** Gives up on the first open login question, and on that login. */
  async cancelLoginPrompt() {
    const p = this.loginPrompts[0]
    if (!p) return
    this.loginPrompts = this.loginPrompts.slice(1)
    await api.cancelLoginPrompt(p.id)
    await this.disconnect(p.serverID)
  }

  /** Shows the command a server would run on this computer and asks first. */
  async askProxy(id: string) {
    const s = this.list.find((x) => x.id === id)
    if (!s) return
    try {
      const plan = await api.serverProxyPlan(id)
      this.proxyPrompt = { serverID: id, name: s.name, command: plan.command, hash: plan.hash }
    } catch {
      // No plan can be made (an unsafe host name, say): the error dialog says why.
      this.failureOf = id
    }
  }

  /** Confirms the command that was shown, then connects. The dialog stays open if saving fails. */
  async confirmProxy() {
    const p = this.proxyPrompt
    if (!p) return
    await api.confirmServerProxy(p.serverID, p.hash)
    this.proxyPrompt = null
    await this.ensureConnected(p.serverID)
  }

  rejectProxy() {
    this.proxyPrompt = null
  }

  /** Opens the error dialog for a failed server. */
  showFailure(id: string) {
    this.failureOf = id
  }

  closeFailure() {
    this.failureOf = null
  }
}

export const servers = new Servers()
