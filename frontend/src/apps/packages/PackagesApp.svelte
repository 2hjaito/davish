<script lang="ts">
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { untrack } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import {
    type Inventory,
    managerName,
    type PackageOp,
    type ServerApp,
  } from '../../lib/api/packages'
  import { t } from '../../lib/i18n'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import LoadState from '../../lib/ui/LoadState.svelte'
  import { supersedes } from '../../lib/stores/latest'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import StatusList, { type StatusItem } from '../../lib/ui/StatusList.svelte'
  import { hasTerminal } from '../../lib/api/wsl'
  import { onPackagesLines } from '../../lib/api/events'
  import { getWindowContext } from '../../lib/wm/context'
  import { openTerminalAt, selectRequests } from '../../lib/wm/intents.svelte'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import { loadPackages } from './load'
  import PackageInspector, { type Selected } from './PackageInspector.svelte'
  import RunResult from './RunResult.svelte'
  import { Changes, type Change, type Shown } from './run.svelte'
  import { wanted } from './section'

  type Filter = 'apps' | 'updates' | 'installed'
  const FILTERS: Filter[] = ['apps', 'updates', 'installed']
  /** Package lists older than this are worth fetching again. */
  const STALE_DAYS = 7
  /** Package names the confirmation lists before it counts the rest. */
  const NAMES_SHOWN = 12

  let { win }: AppProps = $props()
  const ctx = getWindowContext()

  const saved = load('packages', { filter: 'apps' as Filter })
  let filter = $state<Filter>(FILTERS.includes(saved.filter) ? saved.filter : 'apps')
  let query = $state('')
  let inv = $state.raw<Inventory | null>(null)
  let apps = $state.raw<ServerApp[] | null>(null)
  /** The server has none of apt, dnf, yum or apk: only Programs can show. */
  let noManager = $state(false)
  let error = $state('')
  let loading = $state(false)
  let selected = $state<string | null>(null)
  let installing = $state(false)
  let installName = $state('')
  let planError = $state('')

  $effect(() => save('packages', { filter }))

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  // A login that is already root needs no sudo, and a minimal image may not
  // even have it installed.
  const root = $derived(server?.user === 'root')
  const connected = $derived(server?.state === 'connected')
  // The host has no terminal a command can be typed into (a WSL
  // distribution, reached with wsl.exe): a change is run here instead.
  const runsHere = $derived(server ? !hasTerminal(server) : false)
  const security = $derived(inv?.updates.filter((u) => u.security) ?? [])
  const listsDays = $derived(inv && inv.listsAge >= 0 ? Math.floor(inv.listsAge / 86400) : -1)

  type Row = StatusItem & { sel: Selected; text: string }

  const rows = $derived.by<Row[]>(() => {
    const updates = new Map((inv?.updates ?? []).map((u) => [u.name, u]))
    if (filter === 'apps')
      return (apps ?? []).map((a) => ({
        key: `app:${a.id}`,
        name: a.label,
        health: 'ok',
        note: a.version || t.packages.noVersion,
        title: a.path,
        sel: { kind: 'app', app: a },
        text: `${a.label} ${a.id} ${a.path}`,
      }))
    const pkgs = new Map((inv?.installed ?? []).map((p) => [p.name, p]))
    if (filter === 'updates')
      return [...updates.values()]
        .sort((a, b) => Number(b.security) - Number(a.security) || a.name.localeCompare(b.name))
        .map((u) => ({
          key: `pkg:${u.name}`,
          name: u.name,
          health: u.security ? 'failed' : 'busy',
          note: u.security ? `${t.packages.security} · ${u.available}` : u.available,
          sel: { kind: 'package', name: u.name, update: u, pkg: pkgs.get(u.name) },
          text: u.name,
        }))
    return [...pkgs.values()].map((p) => ({
      key: `pkg:${p.name}`,
      name: p.name,
      health: updates.has(p.name) ? 'busy' : 'ok',
      note: p.version,
      title: p.summary,
      sel: { kind: 'package', name: p.name, pkg: p, update: updates.get(p.name) },
      text: `${p.name} ${p.summary}`,
    }))
  })

  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return rows.filter((r) => !q || r.text.toLowerCase().includes(q))
  })
  const current = $derived(shown.find((r) => r.key === selected)?.sel ?? null)

  const filters = $derived<FilterItem[]>(
    FILTERS.map((f) => ({
      id: f,
      label: t.packages.filters[f],
      icon: f === 'apps' ? 'grid' : f === 'updates' ? 'download' : 'package',
      count:
        f === 'apps' ? apps?.length : f === 'updates' ? inv?.updates.length : inv?.installed.length,
      alert: f === 'updates' && security.length > 0,
    })),
  )

  const attempt = supersedes()

  async function refresh() {
    if (!connected) return
    // A retry replaces a load still waiting on the server.
    const current = attempt()
    loading = true
    try {
      const got = await loadPackages(backend, win.serverID)
      inv = got.inv
      apps = got.apps
      noManager = got.inv === null
      error = ''
    } catch (e) {
      if (current()) error = toUserError(e).message
    } finally {
      if (current()) loading = false
    }
  }

  // The confirmation Changes waits on: the dialog shows the command and what
  // it touches, and answers once.
  let asking = $state.raw<Change | null>(null)
  let answer: ((ok: boolean) => void) | null = null

  function ask(change: Change): Promise<boolean> {
    return new Promise((resolve) => {
      answer = resolve
      asking = change
    })
  }

  function answered(ok: boolean) {
    asking = null
    const done = answer
    answer = null
    done?.(ok)
  }

  // Stopping asks too, and this is where: the dialog shows the command that is
  // running and what interrupting a package manager can leave behind. The
  // answer goes back to Changes.stop, which asked for it.
  let stopping = $state.raw<Shown | null>(null)
  let stopAnswer: ((ok: boolean) => void) | null = null

  function askStop(shown: Shown): Promise<boolean> {
    return new Promise((resolve) => {
      stopAnswer = resolve
      stopping = shown
    })
  }

  function stopped(ok: boolean) {
    stopping = null
    const done = stopAnswer
    stopAnswer = null
    done?.(ok)
  }

  // Root is needed for every change. On an SSH host the command goes to a
  // terminal for the user to check and run (.claude/docs/SECURITY.md); on a
  // host with no terminal Davish runs the same command itself, through sudo,
  // and the panel shows what it printed.
  // What the change prints arrives while it runs, so the panel fills up
  // instead of waiting for the end: a window that says nothing for minutes
  // looks stuck, which is how an update that had finished was reported.
  const changes = new Changes({
    plan: (manager, op, names, isRoot) => backend.plan(manager, op, names, isRoot),
    runPlan: (manager, op, names, isRoot) => backend.runPlan(manager, op, names, isRoot),
    preview: (id, manager, op, names) => backend.preview(id, manager, op, names),
    run: (id, manager, op, names, isRoot) => backend.run(id, manager, op, names, isRoot),
    lines: (id, cb) =>
      onPackagesLines((p) => {
        if (p.serverID === id) cb(p.lines)
      }),
    stop: (id) => backend.stop(id),
    confirmStop: (shown) => askStop(shown),
    terminal: (id, command) => openTerminalAt(id, undefined, command),
    confirm: (change) => ask(change),
    sudo: (id, command, act) => withSudo(id, command, act),
  })

  /** Carries out op on the manager's packages, the way this host allows. */
  async function start(op: PackageOp, names: string[]) {
    if (!inv || !server) return false
    planError = ''
    const ran = await changes.start(server, inv.manager, op, names, root)
    // A change Davish ran itself has just moved packages: read the lists
    // again. The terminal path cannot know when the user pressed Enter, so
    // it stays as it was.
    if (ran && runsHere) void refresh()
    return ran
  }

  /** Installs the name typed in the dialog, then closes it. */
  async function installPackage() {
    const name = installName.trim()
    if (!name) return
    if (await start('install', [name])) {
      installing = false
      installName = ''
    } else {
      // The command could not be made (a name apt would read as an option,
      // say) or sudo asked and got nothing: the dialog says why.
      planError = changes.shown?.error ?? ''
    }
  }

  // The packages a change touches, for the confirmation. A removal has been
  // played on the host by now, so the list is every package it would take away,
  // the named ones and the ones that depend on them; when the host could not
  // say, the names asked for are all Davish can promise.
  const touched = $derived.by((): string[] => {
    const c = asking
    if (!c || !inv) return []
    if (c.preview && !c.preview.failed) return c.preview.packages
    if (c.names.length > 0) return c.names
    return (c.op === 'upgrade-security' ? security : inv.updates).map((u) => u.name)
  })

  // What the dialog says before the list: a removal says what it takes away,
  // and a host that could not be asked says so rather than list what was named
  // as if it were everything.
  const touchedLabel = $derived(
    asking?.op === 'remove' ? t.packages.runRemoves : t.packages.runTouches,
  )

  // Spotlight asked for a program, or a security alert asked for the Updates
  // section: show what was asked, whatever the window showed before.
  $effect(() => {
    if (!selectRequests.list.some((r) => r.appId === 'packages' && r.serverID === win.serverID))
      return
    untrack(() => {
      const req = selectRequests.take('packages', win.serverID)
      if (!req) return
      const want = wanted(req)
      filter = want.filter
      query = ''
      selected = want.key === null ? null : `app:${want.key}`
    })
  })

  // Load when the server comes up and when the window regains focus; no
  // polling, as every read is a command in the audit log.
  $effect(() => {
    if (connected) untrack(() => void refresh())
  })
  let wasFocused = untrack(() => ctx.focused)
  $effect(() => {
    const f = ctx.focused
    if (f && !wasFocused && connected) untrack(() => void refresh())
    wasFocused = f
  })

  useAppMenu(
    () => [],
    () => void refresh(),
  )
</script>

<FilterShell
  group={server?.name ?? ''}
  {filters}
  bind:filter={() => filter, (f) => ((filter = f as Filter), (selected = null))}
  sidebarLabel={t.packages.sections}
  searchLabel={t.packages.search}
  bind:query
  refreshing={!connected || loading}
  ready={connected && apps !== null && (inv !== null || noManager)}
  footer={inv
    ? `${t.packages.count(shown.length)} · ${t.packages.manager(managerName(inv.manager))}`
    : apps
      ? t.packages.count(shown.length)
      : ''}
  {error}
  onrefresh={() => void refresh()}
>
  {#snippet actions()}
    <button
      class="tool"
      aria-label={t.packages.install}
      title={t.packages.install}
      disabled={!inv}
      onclick={() => {
        planError = ''
        installing = true
      }}
    >
      <Icon name="plus" size={15} strokeWidth={2.2} />
    </button>
  {/snippet}
  {#snippet placeholder()}
    {#if !connected}
      <Empty icon="server" title={t.packages.offline} hint={t.packages.offlineHint} />
    {:else}
      <LoadState
        serverID={win.serverID}
        {error}
        icon="package"
        loading={t.packages.loading}
        onretry={() => void refresh()}
      />
    {/if}
  {/snippet}
  {#snippet list()}
    <StatusList
      items={shown}
      {selected}
      label={t.packages.search}
      empty={query
        ? t.packages.noMatch
        : noManager && filter !== 'apps'
          ? t.packages.noManager
          : t.packages.empty[filter]}
      onselect={(k) => (selected = k)}
    />
  {/snippet}
  {#snippet detail()}
    {#if changes.shown}
      <RunResult
        shown={changes.shown}
        onstop={() => void changes.stop()}
        onclose={() => changes.clear()}
      />
    {/if}
    {#if current}
      <PackageInspector
        serverID={win.serverID}
        {root}
        {runsHere}
        sel={current}
        onterminal={(op, n) => void start(op, n)}
      />
    {:else if filter === 'updates' && inv}
      <section class="summary">
        {#if listsDays < 0 || listsDays >= STALE_DAYS}
          <p class="warn">
            <Icon name="warning" size={14} />
            {listsDays < 0 ? t.packages.listsNever : t.packages.listsOld(listsDays)}
          </p>
        {/if}
        {#if security.length > 0}
          <p class="sec">{t.notifications.securityUpdates(security.length, server?.name ?? '')}</p>
        {/if}
        <div class="actions">
          <button
            type="button"
            class="btn"
            disabled={changes.busy}
            onclick={() => void start('refresh', [])}>{t.packages.refresh}</button
          >
          {#if inv.updates.length > 0}
            <button
              type="button"
              class="btn btn-primary"
              disabled={changes.busy}
              onclick={() => void start('upgrade-all', [])}>{t.packages.upgradeAll}</button
            >
          {/if}
          {#if security.length > 0}
            <button
              type="button"
              class="btn"
              disabled={changes.busy}
              onclick={() =>
                void start(
                  'upgrade-security',
                  inv?.manager === 'apt' || inv?.manager === 'apk'
                    ? security.map((u) => u.name)
                    : [],
                )}>{t.packages.upgradeSecurity}</button
            >
          {/if}
        </div>
        <p class="muted">
          {runsHere
            ? t.packages.runHintHost
            : root
              ? t.packages.terminalHintRoot
              : t.packages.terminalHint}
        </p>
      </section>
    {:else}
      <Empty icon="package" title={t.packages.noSelection} />
    {/if}
  {/snippet}
</FilterShell>

<Dialog
  open={installing}
  title={t.packages.installTitle}
  width={420}
  onclose={() => (installing = false)}
>
  <form id="install-package" onsubmit={(e) => (e.preventDefault(), void installPackage())}>
    <label class="field">
      <span>{t.packages.installName}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        class="input mono"
        spellcheck="false"
        autocomplete="off"
        autofocus
        bind:value={installName}
      />
      <small>{runsHere ? t.packages.installHintHere : t.packages.installHint}</small>
    </label>
    {#if planError}<p class="bad">{planError}</p>{/if}
  </form>
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (installing = false)}>{t.common.cancel}</button
    >
    <button
      type="submit"
      form="install-package"
      class="btn btn-primary"
      disabled={!installName.trim() || changes.busy}
      >{runsHere ? t.packages.runHere : t.packages.installAction}</button
    >
  {/snippet}
</Dialog>

<!-- A host with no terminal cannot be handed the command to run itself, so
     the same command runs here: the dialog shows it and what it changes
     first. -->
<ConfirmCommand
  command={asking?.command ?? null}
  title={t.packages.runTitle}
  body={t.packages.runBody}
  action={t.packages.runHere}
  tone="primary"
  note={t.packages.runNote}
  busy={changes.busy}
  onclose={() => answered(false)}
  onconfirm={() => answered(true)}
>
  {#snippet extra()}
    <!-- What the flags answer, so nobody waits for a prompt that never comes
         (PlanRun in internal/packages/actions.go). -->
    <p class="answers">{t.packages.runAnswers}</p>
    <!-- A removal was played on the host first: the list below is everything
         it would take away, dependencies included. -->
    {#if asking?.preview?.failed}
      <p class="touches">{t.packages.runPreviewFailed}</p>
      {#if asking.preview.why}<pre class="names">{asking.preview.why}</pre>{/if}
    {/if}
    {#if touched.length > 0}
      <p class="touches">{touchedLabel}</p>
      <pre class="names">{touched.slice(0, NAMES_SHOWN).join('\n')}</pre>
      {#if touched.length > NAMES_SHOWN}
        <p class="touches">{t.packages.runMore(touched.length - NAMES_SHOWN)}</p>
      {/if}
    {/if}
  {/snippet}
</ConfirmCommand>

<!-- Stopping asks first: the command that is running now, and what interrupting
     a package manager can leave behind on the host. -->
<ConfirmCommand
  command={stopping?.command ?? null}
  title={t.packages.stopTitle}
  body={t.packages.stopBody}
  action={t.packages.runStop}
  note={t.packages.stopWarn}
  onclose={() => stopped(false)}
  onconfirm={() => stopped(true)}
/>

<style>
  .summary {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px;
  }

  .warn {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    margin: 0;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    color: var(--fg);
    font-size: var(--text-sm);
  }

  .warn :global(svg) {
    flex-shrink: 0;
    margin-top: 2px;
    color: var(--warn);
  }

  .sec {
    margin: 0;
    color: var(--danger);
    font-weight: 600;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .muted {
    margin: 0;
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .bad {
    margin: 8px 0 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .spacer {
    flex: 1;
  }

  .touches {
    margin: 0;
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .answers {
    margin: 0 0 10px;
    color: var(--fg-muted);
    font-size: var(--text-sm);
    line-height: 1.45;
  }

  .names {
    max-height: 180px;
    margin: 0;
    overflow-y: auto;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    -webkit-user-select: text;
    user-select: text;
  }
</style>
