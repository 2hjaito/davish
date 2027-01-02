<script lang="ts">
  import './table.css'

  import { untrack } from 'svelte'

  import {
    type Container,
    type ContainerStats,
    type Image,
    imageRef,
    type Runtime,
    type Runtimes,
    type Volume,
  } from '../../lib/api/docker'
  import { toUserError } from '../../lib/api/errors'
  import { formatBytes, formatPct } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { load, save } from '../../lib/stores/persist'
  import { sudoPrompt } from '../../lib/stores/sudoPrompt.svelte'
  import { servers } from '../../lib/stores/servers.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import LoadState from '../../lib/ui/LoadState.svelte'
  import NeedsRoot from '../../lib/ui/NeedsRoot.svelte'
  import NotInstalled from '../../lib/ui/NotInstalled.svelte'
  import { supersedes } from '../../lib/stores/latest'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import type { IconName } from '../../lib/ui/icons'
  import { getWindowContext } from '../../lib/wm/context'
  import { selectRequests } from '../../lib/wm/intents.svelte'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import ContainerInspector from './ContainerInspector.svelte'
  import ContainersTable from './ContainersTable.svelte'
  import {
    counts,
    type Filter,
    FILTERS,
    IMAGE_FILTERS,
    type ImageFilter,
    unhealthy,
    visible,
    visibleImages,
  } from './containers'
  import ImageInspector from './ImageInspector.svelte'
  import ImagesTable from './ImagesTable.svelte'
  import RunDialog from './RunDialog.svelte'
  import NewStackDialog from './NewStackDialog.svelte'
  import CreateDialog from './CreateDialog.svelte'
  import ActionMenu from '../../lib/ui/ActionMenu.svelte'
  import VolumesTable from './VolumesTable.svelte'

  let { win }: AppProps = $props()

  /** What the sudo prompt shows for reading the lists as root. */
  const LIST_SUDO = 'sudo docker ps -a'

  const ctx = getWindowContext()
  const d = t.docker

  type VolumeFilter = 'volumes' | 'unusedVolumes'
  type Any = Filter | ImageFilter | VolumeFilter
  const VOLUME_FILTERS: readonly VolumeFilter[] = ['volumes', 'unusedVolumes']
  const ALL: readonly Any[] = [...FILTERS, ...IMAGE_FILTERS, ...VOLUME_FILTERS]

  type View = 'cards' | 'rows'
  const saved = load('docker', { filter: 'all' as Any, view: 'rows' as View })
  let filter = $state<Any>(ALL.includes(saved.filter) ? saved.filter : 'all')
  // A narrow phone shows cards: a table's columns do not fit, and its
  // toggle would leave the search a few letters (see the style below).
  const narrowPhone =
    import.meta.env.MODE === 'mobile' && !document.documentElement.hasAttribute('data-wide')
  let view = $state<View>(narrowPhone || saved.view === 'cards' ? 'cards' : 'rows')
  let query = $state('')
  let containers = $state.raw<Container[] | null>(null)
  let images = $state.raw<Image[] | null>(null)
  let volumes = $state.raw<Volume[] | null>(null)
  let stats = $state.raw<Record<string, ContainerStats>>({})
  let runMode = $state<'pull' | 'run' | null>(null)
  // docker, podman or both on this server, and the one in use (ADR 0039).
  let runtimes = $state.raw<Runtimes | null>(null)
  const podman = $derived(runtimes?.current.podman ?? false)
  // The runtime picked per server when it has both, kept across launches.
  const pickedRuntime = load<Record<string, Runtime['bin']>>('dockerRuntime', {})
  let newStack = $state(false)
  let creating = $state<'network' | 'volume' | null>(null)
  let error = $state('')
  // What docker itself said, in its own words: the translated line names the
  // failure, and this is the reason behind it ("no engine in this WSL distro",
  // "Cannot connect to the Docker daemon…").
  let reason = $state('')
  // The client is here but no engine answers it in this distribution: Docker
  // Desktop's WSL integration is off for it, so the app says so.
  let noEngine = $state(false)
  // The docker socket refuses this user and sudo wants its password: the
  // app asks only when the user chooses to (ADR 0018).
  let askSudo = $state(false)
  /** The server has no docker: offer to install it. */
  let missing = $state(false)
  let loading = $state(false)
  /** The detail page over the table, Docker Desktop style. */
  let page = $state<{ kind: 'container'; name: string } | { kind: 'image'; ref: string } | null>(
    null,
  )

  $effect(() => save('docker', { filter, view }))

  const kind = $derived(
    (IMAGE_FILTERS as readonly Any[]).includes(filter)
      ? 'images'
      : (VOLUME_FILTERS as readonly Any[]).includes(filter)
        ? 'volumes'
        : 'containers',
  )
  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')

  // Opening Docker with something wrong should land on the thing that is
  // wrong: an unhealthy container hides inside its folded compose group, and
  // that is exactly the one the widget named before opening this window.
  let landed = false
  $effect(() => {
    if (landed || !containers) return
    landed = true
    if (counts(containers).problems > 0) filter = 'problems'
  })

  const shown = $derived(
    containers && kind === 'containers' ? visible(containers, filter as Filter, query) : [],
  )

  // Why an unhealthy container is unhealthy, read for those few only: the list
  // says "unhealthy" from docker's status line, and the sentence that explains
  // it lives in the container's health log.
  let why = $state<Record<string, string>>({})
  const sick = $derived((containers ?? []).filter((c) => unhealthy(c)).map((c) => c.name))
  $effect(() => {
    const names = sick
    if (names.length === 0) return
    let cancelled = false
    void (async () => {
      const found: Record<string, string> = {}
      for (const name of names) {
        try {
          const d = await backend.inspect(win.serverID, name)
          if (d.healthOutput) found[name] = d.healthOutput
        } catch {
          // A container that went away between the list and the inspect.
        }
      }
      if (!cancelled) why = found
    })()
    return () => {
      cancelled = true
    }
  })
  const shownImages = $derived(
    images && kind === 'images' ? visibleImages(images, filter as ImageFilter, query) : [],
  )
  const shownVolumes = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return (volumes ?? []).filter(
      (v) =>
        (filter === 'volumes' || v.containers === 0) &&
        (!q || `${v.name} ${v.project ?? ''}`.toLowerCase().includes(q)),
    )
  })
  const pageContainer = $derived.by(() => {
    const p = page
    return p?.kind === 'container' ? containers?.find((c) => c.name === p.name) : undefined
  })
  const pageImage = $derived.by(() => {
    const p = page
    if (p?.kind !== 'image') return undefined
    return images?.find((i) => imageRef(i) === p.ref || `${i.repository}:${i.tag}` === p.ref)
  })

  // The cards above the containers: what the running ones use together.
  const totals = $derived.by(() => {
    const ss = Object.values(stats)
    return {
      cpu: ss.reduce((a, s) => a + s.cpu, 0),
      mem: ss.reduce((a, s) => a + s.memUsed, 0),
      limit: ss[0]?.memLimit ?? 0,
      running: (containers ?? []).filter((c) => c.state === 'running').length,
    }
  })

  const icons: Record<Any, IconName> = {
    all: 'docker',
    problems: 'warning',
    running: 'play',
    restarting: 'refresh',
    stopped: 'pause',
    images: 'archive',
    unused: 'trash',
    volumes: 'disk',
    unusedVolumes: 'trash',
  }
  const filters = $derived.by<FilterItem[]>(() => {
    const n = containers ? counts(containers) : null
    return [
      ...FILTERS.map<FilterItem>((f, i) => ({
        id: f,
        label: d.filters[f],
        icon: icons[f],
        count: n?.[f],
        alert: f === 'problems' || f === 'restarting',
        section: i === 0 ? d.containersSection : undefined,
      })),
      ...IMAGE_FILTERS.map<FilterItem>((f, i) => ({
        id: f,
        label: d.img.filters[f],
        icon: icons[f],
        count: images ? visibleImages(images, f, '').length : undefined,
        section: i === 0 ? d.img.section : undefined,
      })),
      ...VOLUME_FILTERS.map<FilterItem>((f, i) => ({
        id: f,
        label: d.vol.filters[f],
        icon: icons[f],
        count: volumes
          ? volumes.filter((v) => f === 'volumes' || v.containers === 0).length
          : undefined,
        section: i === 0 ? d.vol.section : undefined,
      })),
    ]
  })

  const attempt = supersedes()

  // Asks which runtimes the server has, once, and uses the one picked
  // before when it still has it.
  async function loadRuntimes() {
    if (runtimes) return
    let rts = await backend.runtimes(win.serverID)
    const want = pickedRuntime[win.serverID]
    const has = rts.available.find((r) => r.bin === want)
    if (want && has && rts.current.bin !== want) {
      await backend.useRuntime(win.serverID, want)
      rts = { ...rts, current: has }
    }
    runtimes = rts
  }

  async function useRuntime(bin: Runtime['bin']) {
    if (runtimes?.current.bin === bin) return
    await backend.useRuntime(win.serverID, bin)
    pickedRuntime[win.serverID] = bin
    save('dockerRuntime', pickedRuntime)
    const next = runtimes?.available.find((r) => r.bin === bin)
    if (runtimes && next) runtimes = { ...runtimes, current: next }
    // Another runtime has other containers, images and volumes.
    containers = null
    images = null
    volumes = null
    stats = {}
    page = null
    await refresh()
  }

  async function refresh() {
    // A retry replaces a load still waiting on the server.
    const current = attempt()
    loading = true
    try {
      await loadRuntimes().catch(() => {})
      containers = await backend.list(win.serverID)
      // Images are cheap to read; volumes need sizes (docker system df -v),
      // so they are read once their tab is open.
      images = await backend.images(win.serverID).catch(() => images)
      if (kind === 'volumes') volumes = await backend.volumes(win.serverID)
      error = ''
      reason = ''
      missing = false
      noEngine = false
      askSudo = false
    } catch (e) {
      if (current()) {
        const u = toUserError(e)
        error = u.message
        // The backend keeps docker's own text as the message; toUserError
        // keeps it as detail, and the panel shows it.
        reason = u.detail === u.message ? '' : u.detail
        missing = u.code === 'CMD_MISSING'
        noEngine = u.code === 'DOCKER_NO_ENGINE'
        askSudo = u.code === 'SUDO_PASSWORD_REQUIRED' || u.code === 'SUDO_PASSWORD_WRONG'
        if (askSudo) error = ''
        if (missing || askSudo || noEngine) containers = null
      }
    } finally {
      if (current()) loading = false
    }
    // Sampling takes about two seconds, so the table shows first.
    await readStats()
  }

  let sampling = false
  async function readStats() {
    if (!containers?.some((c) => c.state === 'running')) return void (stats = {})
    // One sample at a time: a refresh during a poll does not start a second.
    if (sampling) return
    sampling = true
    try {
      const all = await backend.stats(win.serverID)
      stats = Object.fromEntries(all.map((s) => [s.id, s]))
    } catch {
      // CPU and memory are extras; the table stands without them.
    }
    sampling = false
  }

  // CPU and memory follow the server while the window is on screen, every
  // 5 s after the last sample answered (each takes about 2 s); every sixth
  // round reads the list (state, health) too. A hidden window reads nothing.
  $effect(() => {
    if (!connected || !ctx.showing) return
    let timer = 0
    let round = 0
    const poll = async () => {
      if (++round % 6 === 0 && !loading)
        containers = await backend.list(win.serverID).catch(() => containers)
      await readStats()
      if (timer) timer = window.setTimeout(poll, 5000)
    }
    timer = window.setTimeout(poll, 5000)
    return () => {
      clearTimeout(timer)
      timer = 0
    }
  })

  // The volumes tab reads its list the first time it opens.
  $effect(() => {
    if (kind !== 'volumes' || !connected) return
    untrack(() => {
      if (volumes === null)
        backend.volumes(win.serverID).then(
          (v) => (volumes = v),
          (e: unknown) => (error = toUserError(e).message),
        )
    })
  })

  // Spotlight asked for a container: open its page.
  $effect(() => {
    if (!selectRequests.list.some((r) => r.appId === 'docker' && r.serverID === win.serverID))
      return
    untrack(() => {
      const req = selectRequests.take('docker', win.serverID)
      if (!req) return
      filter = 'all'
      query = ''
      page = { kind: 'container', name: req.key }
    })
  })

  $effect(() => {
    if (connected) untrack(() => void refresh())
  })
  let wasFocused = untrack(() => ctx.focused)
  $effect(() => {
    const f = ctx.focused
    if (f && !wasFocused && connected) untrack(() => void refresh())
    wasFocused = f
  })

  function chooseFilter(f: string) {
    filter = f as Any
    page = null
  }

  useAppMenu(
    () => (page ? [{ label: d.table.back, command: 'docker.back', run: () => (page = null) }] : []),
    () => void refresh(),
  )
</script>

<FilterShell
  group={server?.name ?? ''}
  {filters}
  bind:filter={() => filter, chooseFilter}
  sidebarLabel={d.sections}
  searchLabel={kind === 'images' ? d.img.search : kind === 'volumes' ? d.vol.search : d.search}
  bind:query
  refreshing={!connected || loading}
  ready={connected && containers !== null}
  footer=""
  {error}
  onrefresh={() => void refresh()}
>
  {#snippet actions()}
    {#if kind === 'containers' && !page && !narrowPhone}
      <div class="segmented" role="group" aria-label={d.table.view}>
        {#each ['cards', 'rows'] as const as v (v)}
          <button
            type="button"
            aria-pressed={view === v}
            aria-label={d.table[v]}
            title={d.table[v]}
            onclick={() => (view = v)}
          >
            <Icon name={v === 'cards' ? 'viewCards' : 'viewTable'} size={14} strokeWidth={2.2} />
          </button>
        {/each}
      </div>
    {/if}
    {#if runtimes && runtimes.available.length > 1}
      <div class="segmented" role="radiogroup" aria-label={d.runtime.label}>
        {#each runtimes.available as r (r.bin)}
          <button
            type="button"
            role="radio"
            aria-checked={runtimes.current.bin === r.bin}
            onclick={() => void useRuntime(r.bin)}
            >{r.bin === 'podman' ? 'Podman' : 'Docker'}</button
          >
        {/each}
      </div>
    {:else if podman}
      <span class="engine" title={d.runtime.label}>Podman</span>
    {/if}
    <button
      class="tool"
      aria-label={d.run.pullTitle}
      title={d.run.pullTitle}
      disabled={!connected}
      onclick={() => (runMode = 'pull')}
    >
      <Icon name="download" size={15} strokeWidth={2.2} />
    </button>
    <button
      class="tool"
      aria-label={d.run.title}
      title={d.run.title}
      disabled={!connected}
      onclick={() => (runMode = 'run')}
    >
      <Icon name="plus" size={15} strokeWidth={2.4} />
    </button>
    <button
      class="tool"
      aria-label={d.stack.title}
      title={d.stack.title}
      disabled={!connected}
      onclick={() => (newStack = true)}
    >
      <Icon name="grid" size={15} strokeWidth={2.2} />
    </button>
    <ActionMenu
      tool
      label={d.create.more}
      actions={[
        {
          label: d.create.title.network,
          disabled: !connected,
          run: () => (creating = 'network'),
        },
        { label: d.create.title.volume, disabled: !connected, run: () => (creating = 'volume') },
      ]}
    />
  {/snippet}
  {#snippet placeholder()}
    {#if !connected}
      <Empty icon="server" title={d.offline} hint={d.offlineHint} />
    {:else if missing}
      <NotInstalled
        serverID={win.serverID}
        tool="docker"
        name="Docker"
        icon="docker"
        onretry={() => void refresh()}
      />
    {:else if askSudo}
      <div class="dk-sudo">
        <NeedsRoot serverID={win.serverID} command={LIST_SUDO} message={d.needsSudo} />
        <button
          type="button"
          class="btn btn-primary"
          onclick={async () => {
            if (await sudoPrompt.ask(win.serverID, LIST_SUDO)) void refresh()
          }}
        >
          <Icon name="key" size={13} />
          {t.sudo.journal}
        </button>
      </div>
    {:else if noEngine}
      <Empty icon="docker" title={d.noEngine} hint={d.noEngineHint} detail={reason} />
    {:else}
      <LoadState
        serverID={win.serverID}
        {error}
        detail={reason}
        icon="docker"
        loading={d.loading}
        onretry={() => void refresh()}
      />
    {/if}
  {/snippet}
  {#snippet list()}
    <div class="dk-view">
      {#if page}
        <div class="dk-back">
          <button onclick={() => (page = null)}>
            <span style:rotate="180deg" style:display="flex"
              ><Icon name="chevronRight" size={13} /></span
            >
            {page.kind === 'container' ? d.table.containers : d.img.section}
          </button>
          <span class="crumb">/ {page.kind === 'container' ? page.name : page.ref}</span>
        </div>
        {#if page.kind === 'container' && pageContainer}
          <ContainerInspector
            serverID={win.serverID}
            container={pageContainer}
            stats={stats[pageContainer.id]}
            onchanged={() => void refresh()}
          />
        {:else if page.kind === 'image' && pageImage}
          <ImageInspector
            serverID={win.serverID}
            image={pageImage}
            onchanged={() => ((page = null), void refresh())}
          />
        {:else}
          <p class="dk-empty">{d.table.gone}</p>
        {/if}
      {:else if kind === 'containers'}
        <div class="dk-summary">
          <div class="dk-card">
            <small>{d.table.cpuTotal}</small>
            <strong>{formatPct(totals.cpu)}</strong>
            <div class="dk-meter" class:warn={totals.cpu > 85}>
              <span style:width="{Math.min(100, totals.cpu)}%"></span>
            </div>
          </div>
          <div class="dk-card">
            <small>{d.table.memTotal}</small>
            <strong
              >{formatBytes(totals.mem)}{#if totals.limit}<span class="of"
                  >{` / ${formatBytes(totals.limit)}`}</span
                >{/if}</strong
            >
            <div class="dk-meter">
              <span style:width="{totals.limit ? (totals.mem / totals.limit) * 100 : 0}%"></span>
            </div>
          </div>
          <div class="dk-card">
            <small>{d.table.runningLabel}</small>
            <strong>{totals.running} / {containers?.length ?? 0}</strong>
            <small
              >{d.table.composeCount(
                new Set((containers ?? []).map((c) => c.project).filter(Boolean)).size,
              )}</small
            >
          </div>
        </div>
        <ContainersTable
          serverID={win.serverID}
          containers={shown}
          {stats}
          {view}
          {why}
          unfolded={filter === 'problems'}
          onopen={(name) => (page = { kind: 'container', name })}
          onimage={(ref) => (page = { kind: 'image', ref })}
          onchanged={() => void refresh()}
        />
      {:else if kind === 'images'}
        <ImagesTable
          serverID={win.serverID}
          images={shownImages}
          all={images ?? []}
          onopen={(ref) => (page = { kind: 'image', ref })}
          onchanged={() => void refresh()}
        />
      {:else if volumes === null}
        <p class="dk-empty">{d.vol.loading}</p>
      {:else}
        <VolumesTable
          serverID={win.serverID}
          volumes={shownVolumes}
          all={volumes}
          onchanged={() =>
            backend.volumes(win.serverID).then(
              (v) => (volumes = v),
              () => {},
            )}
        />
      {/if}
    </div>
  {/snippet}
</FilterShell>

<RunDialog serverID={win.serverID} mode={runMode} onclose={() => (runMode = null)} />
<NewStackDialog serverID={win.serverID} open={newStack} onclose={() => (newStack = false)} />
<CreateDialog
  serverID={win.serverID}
  kind={creating}
  onclose={() => (creating = null)}
  oncreated={() => void refresh()}
/>

<style>
  .dk-sudo {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    max-width: 560px;
    margin: 32px auto;
    padding: 0 16px;
  }

  .segmented {
    flex-shrink: 0;
    display: flex;
    margin-right: 6px;
    padding: 2px;
    border-radius: 8px;
    background: var(--fill-soft);
  }

  .segmented button {
    display: flex;
    align-items: center;
    padding: 4px 7px;
    border: 0;
    border-radius: 6px;
    background: none;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    transition: background var(--dur-fast) var(--ease-out);
  }

  /* The view toggle is pressed, the engine choice checked (a radio). */
  .segmented button[aria-pressed='true'],
  .segmented button[aria-checked='true'] {
    background: var(--chart-surface);
    color: var(--fg);
    font-weight: 600;
    box-shadow: var(--switch-knob-shadow);
  }

  .of {
    font-size: var(--text-sm);
    font-weight: 400;
    color: var(--fg-muted);
  }

  /* Podman in use, without a choice: said once, beside the tools. */
  .engine {
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--fill-soft);
    color: var(--fg-muted);
    font-size: var(--text-xs);
    font-weight: 600;
  }
</style>
