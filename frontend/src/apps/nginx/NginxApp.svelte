<script lang="ts">
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { untrack } from 'svelte'

  import type { Container } from '../../lib/api/docker'
  import { toUserError } from '../../lib/api/errors'
  import type {
    NginxContainer,
    NginxIssue,
    NginxReload,
    NginxSite,
    NginxTest,
    RemovePlan,
    TogglePlan,
    WebKind,
    ManagedKind,
  } from '../../lib/api/nginx'
  import { t } from '../../lib/i18n'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import LoadState from '../../lib/ui/LoadState.svelte'
  import NotInstalled from '../../lib/ui/NotInstalled.svelte'
  import { supersedes } from '../../lib/stores/latest'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import NeedsRoot from '../../lib/ui/NeedsRoot.svelte'
  import StatusList, { type StatusItem } from '../../lib/ui/StatusList.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import { openFileInEditor, selectRequests } from '../../lib/wm/intents.svelte'
  import { backend as dockerBackend } from '../docker/backend'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import ContainerSection from './ContainerSection.svelte'
  import { fileTarget, lookForNginx, pickContainer } from './containers'
  import FileDialog from './FileDialog.svelte'
  import KindSection from './KindSection.svelte'
  import ResultDialog from './ResultDialog.svelte'
  import NewSiteDialog from './NewSiteDialog.svelte'
  import RenewCard from './RenewCard.svelte'
  import SSLDialog from './SSLDialog.svelte'
  import EditSiteDialog from './EditSiteDialog.svelte'
  import RemoveDialog from './RemoveDialog.svelte'
  import SiteInspector from './SiteInspector.svelte'
  import {
    type Filter,
    FILTERS,
    mainName,
    matches,
    pickKind,
    siteKey,
    visible,
    worstCert,
  } from './sites'

  let { win }: AppProps = $props()

  const ctx = getWindowContext()

  // containers: the container last managed on each server, by server ID;
  // kinds: the web server last shown on each server.
  const saved = load('nginx', {
    filter: 'all' as Filter,
    containers: {} as Record<string, string>,
    kinds: {} as Record<string, WebKind>,
  })
  let chosen = $state<Record<string, string>>({ ...saved.containers })
  let chosenKinds = $state<Record<string, WebKind>>({ ...saved.kinds })
  /** The web servers configured on the server (#278). */
  let kinds = $state.raw<WebKind[]>([])
  /** The one shown: nginx is managed, Apache, Caddy and OpenLiteSpeed only read. */
  let kind = $state<WebKind>('nginx')
  let filter = $state<Filter>(FILTERS.includes(saved.filter) ? saved.filter : 'all')
  let query = $state('')
  let sites = $state.raw<NginxSite[] | null>(null)
  let error = $state('')
  /** The server has no nginx: offer to install it. */
  let missing = $state(false)
  /** No nginx on the server, but these containers run it: no install offer. */
  let containers = $state.raw<Container[]>([])
  /** The nginx managed now runs in this container; null for the server's own (#370). */
  let inContainer = $state.raw<NginxContainer | null>(null)
  /** The container being read, picked in the sidebar. */
  let picked = $state<string | null>(null)
  /** A file of the container shown read-only. */
  let viewing = $state.raw<{ path: string; line?: number } | null>(null)
  /** The user asked for the install command despite those containers. */
  let installAnyway = $state(false)
  let loading = $state(false)
  let selected = $state<string | null>(null)
  let busy = $state(false)
  let toggling = $state.raw<TogglePlan | null>(null)
  /** The server the plan in toggling is for. */
  let toggleKind = $state<WebKind>('nginx')
  let removing = $state.raw<RemovePlan | null>(null)
  let creating = $state(false)
  let sslNames = $state.raw<string[] | null>(null)
  /** Bumped on each refresh, so the renewal card reads again. */
  let renewTick = $state(0)
  /** A running service Ports or Docker asked to put behind a new site. */
  let publishing = $state<string | null>(null)
  let editing = $state.raw<NginxSite | null>(null)
  /** The server refused the link change: its sudo form. */
  let toggleSudo = $state('')
  let flash = $state('')
  let reloadCommand = $state<string | null>(null)
  /** The container reloadCommand runs in, null for the server's own nginx. */
  let reloadIn: string | null = null
  /** Apache or Caddy when the reload asked is theirs (#278). */
  let reloadWeb = $state<ManagedKind | null>(null)
  let result = $state.raw<
    { kind: 'test'; test: NginxTest } | { kind: 'reload'; reload: NginxReload } | null
  >(null)

  $effect(() => save('nginx', { filter, containers: chosen, kinds: chosenKinds }))

  /** No nginx on the server, and the app manages one in a container instead. */
  const containerMode = $derived(containers.length > 0 && !installAnyway)
  /** In a container whose config could not be read: nothing to test or reload. */
  const noTarget = $derived(containerMode && !inContainer)
  /** Apache or Caddy (#278): tested, reloaded, and on Debian turned on and off, like nginx. */
  const managed = $derived<ManagedKind | null>(kind === 'apache' || kind === 'caddy' ? kind : null)
  const webName = $derived(managed ? t.nginx.kinds[managed] : '')
  /** The name result is about, when it is Apache's or Caddy's. */
  let resultWeb = $state('')
  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')
  const shown = $derived(sites ? visible(sites, filter, query) : [])
  const current = $derived(sites?.find((s) => siteKey(s) === selected) ?? null)

  const filters = $derived<FilterItem[]>(
    FILTERS.map((f) => ({
      id: f,
      label: t.nginx.filters[f],
      icon: f === 'all' ? 'globe2' : f === 'enabled' ? 'play' : 'pause',
      count: sites?.filter((s) => matches(s, f)).length,
    })),
  )

  const items = $derived<StatusItem[]>(
    shown.map((s) => {
      const cert = worstCert(s)
      return {
        key: siteKey(s),
        name: s.name,
        // An expiring certificate outweighs "on" in the dot.
        health: !s.enabled
          ? 'off'
          : cert === 'expired'
            ? 'failed'
            : cert === 'soon'
              ? 'busy'
              : 'ok',
        note: mainName(s),
        title: s.path,
      }
    }),
  )

  const attempt = supersedes()

  async function refresh() {
    renewTick++
    // A retry replaces a load still waiting on the server.
    const current = attempt()
    loading = true
    try {
      const found = await backend.kinds(win.serverID).catch((): WebKind[] => [])
      if (!current()) return
      kinds = found
      kind = pickKind(found, chosenKinds[win.serverID])
      sites =
        kind === 'nginx'
          ? await backend.list(win.serverID)
          : kind === 'apache'
            ? await backend.apacheList(win.serverID)
            : kind === 'caddy'
              ? await backend.caddyList(win.serverID)
              : await backend.liteSpeedList(win.serverID)
      error = ''
      missing = false
      containers = []
      inContainer = null
      picked = null
    } catch (e) {
      const u = toUserError(e)
      const isMissing = u.code === 'CMD_MISSING' && kind === 'nginx'
      // Looked up before anything changes, so the install screen does not
      // show for a moment before the container does.
      const found =
        isMissing && current() ? await lookForNginx(() => dockerBackend.list(win.serverID)) : []
      if (!current()) return
      const name = installAnyway ? null : pickContainer(found, picked ?? chosen[win.serverID])
      containers = found
      if (name) {
        // No nginx of its own, but a container runs one: manage that.
        missing = false
        await loadContainer(current, name)
        return
      }
      error = u.message
      missing = isMissing
      inContainer = null
      if (missing) sites = null
    } finally {
      if (current()) loading = false
    }
  }

  /** Reads the nginx of the container name, while current is the latest load. */
  async function loadContainer(current: () => boolean, name: string) {
    picked = name
    try {
      const cfg = await backend.containerList(win.serverID, name)
      if (!current()) return
      inContainer = cfg
      sites = cfg.sites
      error = ''
    } catch (e) {
      if (!current()) return
      inContainer = null
      sites = null
      error = toUserError(e).message
    }
  }

  /** Manages the nginx of another container, and remembers it for the server. */
  async function pick(name: string) {
    if (name === picked && inContainer) return
    const current = attempt()
    chosen = { ...chosen, [win.serverID]: name }
    selected = null
    flash = ''
    loading = true
    try {
      await loadContainer(current, name)
    } finally {
      if (current()) loading = false
    }
  }

  /** Opens a config file: in the Editor where the user can change it, else read-only. */
  function openFile(path: string, hostPath: string | undefined, line?: number) {
    const target = fileTarget(path, hostPath, inContainer)
    if ('editor' in target) openFileInEditor(win.serverID, target.editor, line)
    else viewing = { path: target.view, line }
  }

  async function askToggle(site: NginxSite) {
    toggleSudo = ''
    flash = ''
    try {
      toggleKind = kind
      toggling = managed
        ? await backend.webPlanToggle(win.serverID, managed, site.name, !site.enabled)
        : await backend.planToggle(win.serverID, site.name, !site.enabled)
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  async function toggle() {
    const plan = toggling
    if (!plan) return
    toggling = null
    busy = true
    try {
      const k = toggleKind
      const run = () =>
        k === 'apache' || k === 'caddy'
          ? backend.webToggle(win.serverID, k, plan)
          : backend.toggle(win.serverID, plan)
      if (!(await withSudo(win.serverID, plan.sudo, run))) return
      flash =
        k === 'apache' || k === 'caddy'
          ? t.nginx.web.toggled[plan.enable ? 'enable' : 'disable'](plan.name, t.nginx.kinds[k])
          : t.nginx.toggled[plan.enable ? 'enable' : 'disable'](plan.name)
    } catch (e) {
      const ue = toUserError(e)
      if (ue.code === 'CMD_NEEDS_ROOT') toggleSudo = plan.sudo
      else flash = ue.message
    } finally {
      busy = false
    }
    await refresh()
  }

  async function askRemove(site: NginxSite) {
    toggleSudo = ''
    flash = ''
    try {
      removing = await backend.planRemove(win.serverID, site.path, false)
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  async function remove(plan: RemovePlan) {
    removing = null
    busy = true
    try {
      if (!(await withSudo(win.serverID, plan.sudo, () => backend.remove(win.serverID, plan))))
        return
      // A site nginx was serving keeps being served until a reload.
      flash = plan.enabled ? t.nginx.removedEnabled(plan.name) : ''
    } catch (e) {
      const ue = toUserError(e)
      if (ue.code === 'CMD_NEEDS_ROOT') toggleSudo = plan.sudo
      else flash = ue.message
    } finally {
      busy = false
    }
    await refresh()
  }

  async function test() {
    const c = inContainer
    const w = managed
    busy = true
    try {
      if (w) {
        // The test alone: the first step of the reload line.
        const line = (await backend.webReloadCommand(win.serverID, w)).split(' && ')[0]
        await withSudo(win.serverID, `sudo ${line}`, async () => {
          const test = await backend.webTest(win.serverID, w)
          resultWeb = t.nginx.kinds[w]
          result = { kind: 'test', test }
        })
        return
      }
      await withSudo(win.serverID, `sudo ${c ? c.test : 'nginx -t'}`, async () => {
        const test = c
          ? await backend.containerTest(win.serverID, c.container)
          : await backend.test(win.serverID)
        resultWeb = ''
        result = { kind: 'test', test }
      })
    } catch (e) {
      flash = toUserError(e).message
    } finally {
      busy = false
    }
  }

  async function askReload() {
    reloadIn = inContainer?.container ?? null
    reloadWeb = managed
    try {
      reloadCommand = managed
        ? await backend.webReloadCommand(win.serverID, managed)
        : inContainer
          ? inContainer.reload
          : await backend.reloadCommand()
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  /** cmd as it runs with sudo: each step as root. */
  const asSudo = (cmd: string) =>
    cmd
      .split(' && ')
      .map((c) => `sudo ${c}`)
      .join(' && ')

  async function reload() {
    const cmd = reloadCommand ?? ''
    const c = reloadIn
    const w = reloadWeb
    reloadCommand = null
    busy = true
    try {
      await withSudo(win.serverID, asSudo(cmd), async () => {
        const r = w
          ? await backend.webReload(win.serverID, w, cmd)
          : c
            ? await backend.containerReload(win.serverID, c, cmd)
            : await backend.reload(win.serverID)
        resultWeb = w ? t.nginx.kinds[w] : ''
        result = { kind: 'reload', reload: r }
        if (r.reloaded) flash = ''
      })
    } catch (e) {
      flash = toUserError(e).message
    } finally {
      busy = false
    }
  }

  // Load when the server comes up and when the window regains focus.
  $effect(() => {
    if (connected) untrack(() => void refresh())
  })
  let wasFocused = untrack(() => ctx.focused)
  $effect(() => {
    const f = ctx.focused
    if (f && !wasFocused && connected) untrack(() => void refresh())
    wasFocused = f
  })

  // Ports or Docker asked for a site in front of a service: offer one.
  $effect(() => {
    if (!selectRequests.list.some((r) => r.appId === 'nginx' && r.serverID === win.serverID)) return
    untrack(() => {
      const req = selectRequests.take('nginx', win.serverID)
      if (!req) return
      publishing = req.key
      creating = true
    })
  })

  useAppMenu(
    () => [],
    () => void refresh(),
  )
</script>

<FilterShell
  group={server?.name ?? ''}
  {filters}
  bind:filter={() => filter, (f) => (filter = f as Filter)}
  sidebarLabel={t.nginx.sections}
  searchLabel={t.nginx.search}
  bind:query
  refreshing={!connected || loading}
  ready={connected && sites !== null}
  footer={t.nginx.count(shown.length)}
  {error}
  onrefresh={() => void refresh()}
>
  {#snippet sidebarTop()}
    {#if connected && kinds.length > 1}
      <KindSection
        {kinds}
        current={kind}
        onpick={(k) => {
          if (k === kind) return
          chosenKinds = { ...chosenKinds, [win.serverID]: k }
          selected = null
          flash = ''
          sites = null
          void refresh()
        }}
      />
    {/if}
    {#if kind !== 'nginx'}
      <!-- Apache, Caddy and OpenLiteSpeed: no containers, no renewal card. -->
    {:else if connected && containerMode}
      <ContainerSection
        serverID={win.serverID}
        {containers}
        current={picked}
        onpick={(name) => void pick(name)}
        oninstall={() => {
          installAnyway = true
          void refresh()
        }}
      />
    {:else if connected && sites !== null}
      <RenewCard serverID={win.serverID} reload={renewTick} />
    {/if}
  {/snippet}
  {#snippet actions()}
    {#if kind === 'nginx' || managed}
      {#if kind === 'nginx' && !containerMode}
        <button
          class="tool"
          aria-label={t.nginx.newSite.open}
          title={t.nginx.newSite.open}
          disabled={!connected || busy}
          onclick={() => (creating = true)}
        >
          <Icon name="plus" size={15} strokeWidth={2.4} />
        </button>
      {/if}
      <button
        class="tool"
        aria-label={managed ? t.nginx.web.test(webName) : t.nginx.test}
        title={managed ? t.nginx.web.test(webName) : t.nginx.test}
        disabled={!connected || busy || noTarget}
        onclick={() => void test()}
      >
        <Icon name="check" size={15} strokeWidth={2.4} />
      </button>
      <button
        class="tool"
        aria-label={managed ? t.nginx.web.reload(webName) : t.nginx.reload}
        title={managed ? t.nginx.web.reload(webName) : t.nginx.reload}
        disabled={!connected || busy || noTarget}
        onclick={() => void askReload()}
      >
        <Icon name="zap" size={15} strokeWidth={2.2} />
      </button>
    {/if}
  {/snippet}
  {#snippet placeholder()}
    {#if !connected}
      <Empty icon="server" title={t.nginx.offline} hint={t.nginx.offlineHint} />
    {:else if missing}
      <NotInstalled
        serverID={win.serverID}
        tool="nginx"
        name="Nginx"
        icon="globe2"
        onretry={() => void refresh()}
      />
    {:else}
      <LoadState
        serverID={win.serverID}
        {error}
        icon="globe2"
        loading={kind === 'nginx' ? t.nginx.loading : t.nginx.kinds.loading(t.nginx.kinds[kind])}
        onretry={() => void refresh()}
      />
    {/if}
  {/snippet}
  {#snippet list()}
    <StatusList
      {items}
      {selected}
      label={t.nginx.search}
      empty={t.nginx.noMatch}
      onselect={(k) => {
        selected = k
        flash = ''
        toggleSudo = ''
      }}
    />
  {/snippet}
  {#snippet detail()}
    {#if current}
      {#if toggleSudo}
        <div class="root"><NeedsRoot serverID={win.serverID} command={toggleSudo} /></div>
      {/if}
      <SiteInspector
        site={current}
        container={inContainer}
        readonly={kind === 'litespeed'}
        web={webName || undefined}
        {busy}
        {flash}
        onopen={(s, line) => openFile(s.path, s.hostPath, line)}
        ontoggle={(s) => void askToggle(s)}
        onremove={(s) => void askRemove(s)}
        onreload={() => void askReload()}
        onedit={(s) => (editing = s)}
        onssl={(s) => (sslNames = [...new Set(s.servers.flatMap((b) => b.names))])}
      />
    {:else}
      <Empty icon="globe2" title={t.nginx.noSelection} />
    {/if}
  {/snippet}
</FilterShell>

<ConfirmCommand
  command={toggling?.command ?? null}
  title={toggling
    ? t.nginx.confirmTitle[toggling.enable ? 'enable' : 'disable'](toggling.name)
    : ''}
  body={toggleKind === 'apache' || toggleKind === 'caddy'
    ? t.nginx.web.confirmBody[toggling?.enable ? 'enable' : 'disable'](t.nginx.kinds[toggleKind])
    : t.nginx.confirmBody[toggling?.enable ? 'enable' : 'disable']}
  action={toggling?.enable ? t.nginx.enable : t.nginx.disable}
  tone={toggling?.enable ? 'primary' : 'danger'}
  onclose={() => (toggling = null)}
  onconfirm={() => void toggle()}
/>
<ConfirmCommand
  command={reloadCommand}
  title={reloadWeb ? t.nginx.web.reloadTitle(t.nginx.kinds[reloadWeb]) : t.nginx.reloadTitle}
  body={reloadWeb ? t.nginx.web.reloadBody(t.nginx.kinds[reloadWeb]) : t.nginx.reloadBody}
  action={t.nginx.reloadAction}
  tone="primary"
  onclose={() => (reloadCommand = null)}
  onconfirm={() => void reload()}
/>
<NewSiteDialog
  serverID={win.serverID}
  open={creating}
  upstreamFor={publishing}
  onclose={() => {
    creating = false
    publishing = null
  }}
  onhttps={(names) => (sslNames = names)}
  oncreated={(name, path) => {
    flash = t.nginx.newSite.created(name)
    selected = path
    void refresh()
  }}
/>
<EditSiteDialog
  serverID={win.serverID}
  site={editing}
  onclose={() => (editing = null)}
  ondone={(name) => {
    flash = t.nginx.edit.done(name)
    void refresh()
  }}
/>
<SSLDialog serverID={win.serverID} names={sslNames} onclose={() => (sslNames = null)} />
<ResultDialog
  serverID={win.serverID}
  {result}
  web={resultWeb || undefined}
  onopen={(is: NginxIssue) => openFile(is.file ?? '', is.hostPath, is.line)}
  onclose={() => (result = null)}
/>
{#if inContainer}
  <FileDialog
    serverID={win.serverID}
    container={inContainer.container}
    file={viewing}
    onclose={() => (viewing = null)}
  />
{/if}
<RemoveDialog
  plan={removing}
  replan={(withCerts) => backend.planRemove(win.serverID, removing!.path, withCerts)}
  onclose={() => (removing = null)}
  onconfirm={(p) => void remove(p)}
/>

<style>
  .root {
    padding: 12px 16px 0;
  }
</style>
