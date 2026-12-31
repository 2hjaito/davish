<script lang="ts">
  import { untrack } from 'svelte'

  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import type { Port, PortList } from '../../lib/api/ports'
  import { openURL } from '../../lib/api/runtime'
  import { t } from '../../lib/i18n'
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { servers } from '../../lib/stores/servers.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import LoadState from '../../lib/ui/LoadState.svelte'
  import { supersedes } from '../../lib/stores/latest'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import type { IconName } from '../../lib/ui/icons'
  import StatusList, { type StatusItem } from '../../lib/ui/StatusList.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import { canPublish, upstreamFor } from '../../lib/publish'
  import { openInBrowser, openTerminalAt, publishSite } from '../../lib/wm/intents.svelte'
  import { ADMIN_PORTS, closeAllCommand, closeCommand, exposedAdmin, openCommand } from './firewall'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import { tunnels } from './tunnels.svelte'

  let { win }: AppProps = $props()

  const ctx = getWindowContext()

  type Filter = 'all' | 'public' | 'local' | 'tunnels'
  const FILTERS: Filter[] = ['all', 'public', 'local', 'tunnels']
  const icons: Record<Filter, IconName> = {
    all: 'network',
    public: 'globe2',
    local: 'lock',
    tunnels: 'link',
  }

  let filter = $state<Filter>('all')
  let query = $state('')
  let data = $state.raw<PortList | null>(null)
  let error = $state('')
  let loading = $state(false)
  let selected = $state<string | null>(null)

  // The detail's own state, reset when another port is chosen.
  let hostHeader = $state('')
  let busy = $state(false)
  let actionError = $state('')
  let probe = $state('')
  let copied = $state(false)

  tunnels.init()

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')
  const keyOf = (p: Port) => `${p.addr}:${p.port}`
  const tunnelOf = (p: Port) => tunnels.of(win.serverID, p.addr, p.port)

  function keep(p: Port, f: Filter): boolean {
    if (f === 'public') return !p.loopback
    if (f === 'local') return p.loopback
    if (f === 'tunnels') return tunnelOf(p) !== undefined
    return true
  }

  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return (data?.ports ?? []).filter(
      (p) =>
        keep(p, filter) &&
        (!q ||
          `${p.port} ${p.addr} ${p.process ?? ''} ${p.container ?? ''}`.toLowerCase().includes(q)),
    )
  })
  const current = $derived(data?.ports?.find((p) => keyOf(p) === selected) ?? null)
  const tunnel = $derived(current ? tunnelOf(current) : undefined)
  const localAddr = $derived(tunnel ? `127.0.0.1:${tunnel.localPort}` : '')

  const filters = $derived<FilterItem[]>(
    FILTERS.map((f) => ({
      id: f,
      label: t.ports.filters[f],
      icon: icons[f],
      count: data ? (data.ports ?? []).filter((p) => keep(p, f)).length : undefined,
    })),
  )

  const items = $derived<StatusItem[]>(
    shown.map((p) => ({
      key: keyOf(p),
      name: `${p.port}`,
      health: tunnelOf(p) ? 'ok' : p.loopback ? 'off' : 'busy',
      note: `${p.container ?? p.process ?? t.ports.unknownProcess}${p.exposed === 'yes' && !p.loopback ? ` · ${t.ports.fw.internet}` : ''}`,
      title: keyOf(p),
    })),
  )

  const admin = $derived(exposedAdmin(data?.ports ?? []))
  const fw = $derived(data?.firewall)
  // The port this session's SSH comes in on is never closed from here.
  const sshPort = $derived(server?.port ?? 22)

  const attempt = supersedes()

  async function refresh() {
    // A retry replaces a load still waiting on the server.
    const current = attempt()
    loading = true
    try {
      data = await backend.list(win.serverID)
      error = ''
    } catch (e) {
      if (current()) error = toUserError(e).message
    } finally {
      if (current()) loading = false
    }
  }

  // The names of other users' processes need root; one password, one read.
  async function readAsRoot() {
    const list = data
    if (!list?.sudoRead) return
    await withSudo(win.serverID, list.sudoRead, async () => {
      data = await backend.listAsRoot(win.serverID)
    })
  }

  $effect(() => {
    void selected
    untrack(() => {
      hostHeader = tunnel?.hostHeader ?? ''
      actionError = ''
      probe = ''
      copied = false
    })
  })

  // Load when the server comes up and whenever the window regains focus.
  $effect(() => {
    if (connected) untrack(() => void refresh())
  })
  let wasFocused = untrack(() => ctx.focused)
  $effect(() => {
    const f = ctx.focused
    if (f && !wasFocused && connected) untrack(() => void refresh())
    wasFocused = f
  })

  async function run(f: () => Promise<unknown>) {
    busy = true
    actionError = ''
    try {
      await f()
    } catch (e) {
      actionError = toUserError(e).message
    } finally {
      busy = false
    }
  }

  const startTunnel = (p: Port) =>
    run(() => tunnels.start(win.serverID, p.addr, p.port, hostHeader.trim()))
  const stopTunnel = (id: string) => run(() => tunnels.stop(id))
  const tryFromServer = (p: Port) =>
    run(async () => {
      probe = t.ports.probing
      probe = await backend.probe(win.serverID, p.addr, p.port, hostHeader.trim())
    })

  async function copy() {
    copied = await copyText(localAddr)
  }

  useAppMenu(
    () => [],
    () => void refresh(),
  )
</script>

<FilterShell
  group={server?.name ?? ''}
  {filters}
  bind:filter={() => filter, (f) => (filter = f as Filter)}
  sidebarLabel={t.ports.sections}
  searchLabel={t.ports.search}
  bind:query
  refreshing={!connected || loading}
  ready={connected && data !== null}
  footer={t.ports.count(shown.length)}
  {error}
  onrefresh={() => void refresh()}
>
  {#snippet placeholder()}
    {#if !connected}
      <Empty icon="server" title={t.ports.offline} hint={t.ports.offlineHint} />
    {:else}
      <LoadState
        serverID={win.serverID}
        {error}
        icon="network"
        loading={t.ports.loading}
        onretry={() => void refresh()}
      />
    {/if}
  {/snippet}
  {#snippet list()}
    {#if data?.needsRoot && data.canSudo}
      <div class="note">
        <p class="hint">{t.ports.needsRoot}</p>
        <button class="btn btn-primary" onclick={() => void readAsRoot()}>
          <Icon name="key" size={13} />
          {t.ports.readAsRoot}
        </button>
      </div>
    {/if}
    <StatusList
      {items}
      {selected}
      label={t.ports.search}
      empty={data?.ports.length === 0 ? t.ports.none : t.ports.noMatch}
      onselect={(k) => (selected = k)}
    />
  {/snippet}
  {#snippet detail()}
    {#if current}
      <div class="detail">
        <header>
          <h3>:{current.port}</h3>
          <p class="muted">
            {t.ports.listen(current.addr)}
            {#if current.container}
              · {t.ports.container(current.container)}
            {:else if current.process}
              · {current.process}{current.pid ? ` (PID ${current.pid})` : ''}
            {/if}
          </p>
          {#if !current.process && !data?.root}
            <p class="hint">{t.ports.needsRoot}</p>
            {#if data?.canSudo}
              <button class="btn btn-primary" onclick={() => void readAsRoot()}>
                <Icon name="key" size={13} />
                {t.ports.readAsRoot}
              </button>
            {/if}
          {/if}
          <p class="hint">{current.loopback ? t.ports.loopbackHint : t.ports.publicHint}</p>
          {#if !current.loopback}
            <div class="exposure {current.exposed}">
              <strong>{t.ports.fw.state[current.exposed]}</strong>
              <span class="muted">{t.ports.fw.why(current, fw?.state ?? 'none')}</span>
            </div>
            {#if ADMIN_PORTS[current.port] && current.exposed === 'yes'}
              <p class="warn-text">{t.ports.fw.adminWarn(ADMIN_PORTS[current.port] ?? '')}</p>
            {/if}
            {#if fw?.state === 'active' && !current.container && current.process !== 'docker-proxy'}
              <div class="row">
                {#if current.exposed === 'yes'}
                  {#if current.port === sshPort}
                    <p class="hint">{t.ports.fw.sshKept(sshPort)}</p>
                  {:else}
                    <button
                      type="button"
                      class="btn"
                      onclick={() =>
                        openTerminalAt(win.serverID, undefined, closeCommand(current.port))}
                      >{t.ports.fw.close}</button
                    >
                  {/if}
                {:else if current.exposed === 'no'}
                  <button
                    type="button"
                    class="btn"
                    onclick={() =>
                      openTerminalAt(win.serverID, undefined, openCommand(current.port))}
                    >{t.ports.fw.open}</button
                  >
                {/if}
              </div>
              {#if current.exposed === 'yes' && (current.port === 80 || current.port === 443)}
                <p class="hint">{t.ports.fw.webWarn}</p>
              {/if}
            {/if}
          {/if}
          <div class="row">
            <button
              type="button"
              class="btn"
              onclick={() => openInBrowser(win.serverID, current.port)}
              >{t.ports.openInDavish}</button
            >
            {#if canPublish(current, sshPort)}
              <!-- A new nginx site in front of this port, then HTTPS. -->
              <button
                type="button"
                class="btn"
                onclick={() => publishSite(win.serverID, upstreamFor(current.addr, current.port))}
                >{t.ports.publish}</button
              >
            {/if}
          </div>
        </header>

        <section>
          <h4>{t.ports.tunnel}</h4>
          {#if tunnel}
            <p class="active">
              <Icon name="link" size={13} />
              {t.ports.active(localAddr)}
              <span class="muted">· {t.ports.conns(tunnel.conns)}</span>
            </p>
            {#if tunnel.moved}<p class="hint">{t.ports.moved(tunnel.remotePort)}</p>{/if}
            {#if tunnel.hostHeader}<p class="hint">Host: {tunnel.hostHeader}</p>{/if}
            <div class="row">
              <button
                type="button"
                class="btn btn-primary"
                onclick={() =>
                  // A phone opens it in Davish's Browser: the phone's own browser
                  // would leave Davish behind, and Android may freeze it there.
                  import.meta.env.MODE === 'mobile'
                    ? openInBrowser(win.serverID, tunnel.remotePort)
                    : openURL(`http://${localAddr}/`)}>{t.ports.openBrowser}</button
              >
              <button type="button" class="btn" onclick={() => void copy()}
                >{copied ? t.ports.copied : t.ports.copy}</button
              >
              <span class="spacer"></span>
              <button
                type="button"
                class="btn"
                disabled={busy}
                onclick={() => void stopTunnel(tunnel.id)}>{t.ports.stop}</button
              >
            </div>
          {:else}
            <p class="hint">{t.ports.tunnelHint}</p>
            <label class="field">
              <span>{t.ports.hostHeader}</span>
              <input
                class="input"
                spellcheck="false"
                autocapitalize="off"
                placeholder={t.ports.hostHeaderPlaceholder}
                bind:value={hostHeader}
              />
              <small>{t.ports.hostHeaderHint}</small>
            </label>
            <div class="row">
              <button
                type="button"
                class="btn btn-primary"
                disabled={busy}
                onclick={() => void startTunnel(current)}>{t.ports.start}</button
              >
            </div>
          {/if}
        </section>

        <section>
          <h4>{t.ports.probe}</h4>
          <p class="hint">{t.ports.probeHint}</p>
          <div class="row">
            <button
              type="button"
              class="btn"
              disabled={busy}
              onclick={() => void tryFromServer(current)}>{t.ports.probe}</button
            >
          </div>
          {#if probe}<pre class="probe">{probe}</pre>{/if}
        </section>

        {#if actionError}<p class="error" role="alert">{actionError}</p>{/if}
      </div>
    {:else if admin.ufw.length > 0 || admin.docker.length > 0}
      <div class="detail">
        <section>
          <h4>{t.ports.fw.adminTitle}</h4>
          <p class="hint">{t.ports.fw.adminBody}</p>
          <ul class="admin">
            {#each [...admin.ufw, ...admin.docker] as p (`${p.addr}:${p.port}`)}
              <li>
                <code>:{p.port}</code>
                {ADMIN_PORTS[p.port]}{p.container ? ` · ${p.container}` : ''}
              </li>
            {/each}
          </ul>
          {#if admin.ufw.length > 0}
            {#if fw?.state === 'active'}
              <pre class="probe">{closeAllCommand(admin.ufw)}</pre>
              <div class="row">
                <button
                  type="button"
                  class="btn btn-primary"
                  onclick={() =>
                    openTerminalAt(win.serverID, undefined, closeAllCommand(admin.ufw))}
                  >{t.ports.fw.closeAll(admin.ufw.length)}</button
                >
              </div>
            {:else}
              <p class="hint">{t.ports.fw.noUfw}</p>
            {/if}
          {/if}
          {#if admin.docker.length > 0}
            <p class="hint">{t.ports.fw.dockerHint}</p>
          {/if}
        </section>
      </div>
    {:else}
      <Empty icon="network" title={t.ports.noSelection} />
    {/if}
  {/snippet}
</FilterShell>

<style>
  .detail {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 16px 18px;
    overflow: auto;
    height: 100%;
    box-sizing: border-box;
  }

  h3 {
    margin: 0;
    font-size: var(--text-lg);
    font-variant-numeric: tabular-nums;
  }

  h4 {
    margin: 0 0 6px;
    font-size: var(--text-xs);
    font-weight: 600;
    text-transform: uppercase;
    color: var(--fg-label);
  }

  p {
    margin: 2px 0;
    font-size: var(--text-sm);
  }

  .muted {
    color: var(--fg-muted);
  }

  .hint {
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .active {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--ok);
  }

  .row {
    display: flex;
    gap: 8px;
    margin-top: 8px;
  }

  .spacer {
    flex: 1;
  }

  .field {
    margin-top: 6px;
  }

  .probe {
    margin: 8px 0 0;
    max-height: 220px;
    overflow: auto;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    word-break: break-all;
  }

  .error {
    color: var(--danger);
  }

  .exposure {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-top: 8px;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .exposure.yes strong {
    color: var(--warn);
  }

  .exposure.no strong {
    color: var(--ok);
  }

  .warn-text {
    color: var(--warn);
  }

  .admin {
    margin: 0 0 10px;
    padding-left: 18px;
  }
</style>
