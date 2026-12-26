<script lang="ts">
  import { bindings, titled } from '../../lib/keys/bindings.svelte'
  import { useCommands } from '../../lib/keys/handlers.svelte'
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { untrack } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import {
    LOG_PAGE,
    type Change,
    type Commit,
    type Diff,
    type Repo,
    type Status,
  } from '../../lib/api/git'
  import { locale, t } from '../../lib/i18n'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import NotInstalled from '../../lib/ui/NotInstalled.svelte'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import StatusList, { type StatusItem } from '../../lib/ui/StatusList.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import FoldersDialog from './FoldersDialog.svelte'
  import CloneDialog from './CloneDialog.svelte'
  import ActionMenu from '../../lib/ui/ActionMenu.svelte'
  import GitGraph from './GitGraph.svelte'
  import RepoInspector, { type Selected } from './RepoInspector.svelte'
  import AccountCard from './AccountCard.svelte'
  import AccountPage from './AccountPage.svelte'
  import Avatar from './Avatar.svelte'
  import { accountName, accountPicture } from './account'
  import { identities } from './identities.svelte'
  import { groupRepos, myKey } from './groups'

  type Tab = 'changes' | 'history'

  let { win }: AppProps = $props()
  const ctx = getWindowContext()

  // Folders and the open repository are kept per server.
  const saved = load('git', {
    tab: 'changes' as Tab,
    folders: {} as Record<string, string[]>,
    repo: {} as Record<string, string>,
  })
  let tab = $state<Tab>(saved.tab === 'history' ? 'history' : 'changes')
  let folders = $state<Record<string, string[]>>(saved.folders)
  let lastRepo = $state<Record<string, string>>(saved.repo)
  let repos = $state.raw<Repo[] | null>(null)
  let findError = $state('')
  /** The server has no git: offer to install it. */
  let missing = $state(false)
  let finding = $state(false)
  let repo = $state('')
  let cloneMode = $state<'clone' | 'init' | 'remote' | null>(null)
  let status = $state.raw<Status | null>(null)
  let commits = $state.raw<Commit[] | null>(null)
  let more = $state(false)
  let loadingMore = false
  let error = $state('')
  let query = $state('')
  let selected = $state<string | null>(null)
  let diff = $state.raw<Diff | null>(null)
  let diffError = $state('')
  let editingFolders = $state(false)
  /** The account page is open in place of a repository. */
  const isPhone = import.meta.env.MODE === 'mobile'
  let showAccount = $state(false)

  $effect(() => save('git', { tab, folders, repo: lastRepo }))

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')
  const extra = $derived(folders[win.serverID] ?? [])

  // Two repositories may share a name; the parent folder tells them apart.
  // Grouped by the account or org of each origin remote; one group alone
  // takes the sidebar heading instead of a section.
  const groups = $derived(groupRepos(repos ?? [], myKey(identities.get(win.serverID).identity)))
  const groupLabel = (key: string) => key || t.git.noRemote
  const sidebarGroup = $derived(
    groups.length === 1 ? (groups[0]?.key ?? '') || (server?.name ?? '') : '',
  )

  // Two repositories may share a name; the parent folder tells them apart.
  const filters = $derived<FilterItem[]>(
    groups.flatMap((g) =>
      g.repos.map((r, i) => {
        const twin = (repos ?? []).some((o) => o !== r && o.name === r.name)
        const parent = r.path.slice(0, r.path.length - r.name.length - 1)
        return {
          id: r.path,
          label: twin ? `${r.name} — ${parent.split('/').pop() || '/'}` : r.name,
          icon: 'gitBranch',
          count: r.path === repo && status ? status.changes.length || undefined : undefined,
          section: groups.length > 1 && i === 0 ? groupLabel(g.key) : undefined,
        }
      }),
    ),
  )

  function changeNote(c: Change): string {
    if (c.conflict) return t.git.conflict
    const letter = c.worktree !== '.' ? c.worktree : c.index
    const state = t.git.states[letter] ?? letter
    return c.index !== '.' && c.index !== '?' ? `${state} · ${t.git.staged}` : state
  }

  const dateTime = (s: number) => new Date(s * 1000).toLocaleString(locale)
  const date = (s: number) => new Date(s * 1000).toLocaleDateString(locale)

  type Row = StatusItem & { sel: Selected; text: string }

  const rows = $derived.by<Row[]>(() => {
    if (tab === 'changes')
      return (status?.changes ?? []).map((c) => ({
        key: `f:${c.path}`,
        name: c.path,
        health: c.conflict ? 'failed' : c.index === '?' ? 'off' : 'busy',
        note: changeNote(c),
        title: c.origPath ? t.git.renamedFrom(c.origPath) : c.path,
        sel: { kind: 'change', change: c },
        text: `${c.path} ${c.origPath}`,
      }))
    return (commits ?? []).map((c) => ({
      key: `c:${c.hash}`,
      name: c.subject,
      health: 'ok',
      note: date(c.time),
      title: `${c.short} · ${c.author} · ${dateTime(c.time)}`,
      sel: { kind: 'commit', commit: c },
      text: `${c.subject} ${c.hash} ${c.author} ${c.refs.map((r) => r.name).join(' ')}`,
    }))
  })

  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return rows.filter((r) => !q || r.text.toLowerCase().includes(q))
  })
  const current = $derived(shown.find((r) => r.key === selected)?.sel ?? null)

  const footer = $derived.by(() => {
    if (!status) return ''
    const where = status.branch || t.git.detached
    return tab === 'changes'
      ? `${where} · ${t.git.count(status.changes.length)}`
      : `${where} · ${t.git.commits(commits?.length ?? 0)}`
  })

  async function findRepos() {
    if (finding || !connected) return
    finding = true
    try {
      const found = await backend.find(win.serverID, extra)
      repos = found
      findError = ''
      missing = false
      if (!found.some((r) => r.path === repo)) {
        const last = lastRepo[win.serverID]
        repo = found.find((r) => r.path === last)?.path ?? found[0]?.path ?? ''
      }
    } catch (e) {
      const u = toUserError(e)
      findError = u.message
      missing = u.code === 'CMD_MISSING'
      if (missing) repos = null
    } finally {
      finding = false
    }
  }

  // Who the server works as: read once per session (identities), not
  // polled, as it asks GitHub and GitLab over ssh.
  const ident = $derived(identities.get(win.serverID))
  const identity = $derived(ident.identity)

  // A clone lands where the search may not look; its folder is added.
  async function cloned(dir: string) {
    await findRepos()
    if (!(repos ?? []).some((r) => r.path === dir)) {
      folders = { ...folders, [win.serverID]: [...extra.filter((f) => f !== dir), dir] }
      await findRepos()
    }
    if ((repos ?? []).some((r) => r.path === dir)) {
      repo = dir
      showAccount = false
    }
  }

  // Answers for a repository no longer open are dropped.
  async function loadStatus(dir: string) {
    try {
      const st = await backend.status(win.serverID, dir)
      if (dir !== repo) return
      status = st
      error = ''
    } catch (e) {
      if (dir !== repo) return
      status = null
      error = toUserError(e).message
    }
  }

  // Scrolling loads pages on its own up to this many commits; only past it
  // does the Load more button show, so a slow machine is not left drawing a
  // huge history.
  const AUTO_LOAD_MAX = 1000

  // Each page gets a new callback, so the list checks the end again.
  const loadMore = $derived.by(() => {
    const n = commits?.length ?? 0
    if (!more || query.trim() || n === 0 || n >= AUTO_LOAD_MAX) return undefined
    return () => void loadLog(repo, n)
  })

  async function loadLog(dir: string, skip: number) {
    if (skip > 0) {
      if (loadingMore) return
      loadingMore = true
    }
    try {
      const page = await backend.log(win.serverID, dir, skip)
      if (dir !== repo) return
      commits = skip === 0 ? page : [...(commits ?? []), ...page]
      more = page.length === LOG_PAGE
    } catch (e) {
      if (dir !== repo) return
      error = toUserError(e).message
    } finally {
      if (skip > 0) loadingMore = false
    }
  }

  function refresh() {
    void findRepos()
    if (showAccount) void identities.load(win.serverID, true)
    if (!repo) return
    void loadStatus(repo)
    if (tab === 'history') void loadLog(repo, 0)
  }

  // Opening a repository starts it fresh.
  $effect(() => {
    const dir = repo
    untrack(() => {
      status = null
      commits = null
      selected = null
      error = ''
      if (!dir) return
      lastRepo = { ...lastRepo, [win.serverID]: dir }
      void loadStatus(dir)
    })
  })

  $effect(() => {
    if (tab === 'history' && repo && commits === null) untrack(() => void loadLog(repo, 0))
  })

  // The diff of what is selected, dropped when the selection moves on.
  $effect(() => {
    const sel = current
    untrack(() => {
      diff = null
      diffError = ''
    })
    if (!sel) return
    const dir = repo
    const req =
      sel.kind === 'commit'
        ? { dir, commit: sel.commit.hash, file: '', untracked: false }
        : { dir, commit: '', file: sel.change.path, untracked: sel.change.index === '?' }
    backend
      .diff(win.serverID, req)
      .then((d) => {
        if (current === sel) diff = d
      })
      .catch((e: unknown) => {
        if (current === sel) diffError = toUserError(e).message
      })
  })

  // Load when the server comes up and when the window regains focus; no
  // polling, as every read is a command in the audit log.
  $effect(() => {
    if (connected)
      untrack(() => {
        void findRepos()
        void identities.load(win.serverID)
      })
  })
  let wasFocused = untrack(() => ctx.focused)
  $effect(() => {
    const f = ctx.focused
    // Coming back after installing git looks for repositories again.
    if (f && !wasFocused && connected && missing) untrack(() => void findRepos())
    else if (f && !wasFocused && connected && repo) untrack(() => void loadStatus(repo))
    wasFocused = f
  })

  function setFolders(next: string[]) {
    folders = { ...folders, [win.serverID]: next }
    void findRepos()
  }

  useAppMenu(
    () => [
      {
        label: `${t.git.addFolder}…`,
        command: 'git.addFolder',
        run: () => (editingFolders = true),
        disabled: !connected,
      },
    ],
    refresh,
  )

  // No keys by default; as the clone button and the "+" menu beside it, while enabled.
  useCommands({
    'git.clone': { run: () => (cloneMode = 'clone'), when: () => connected },
    'git.init': { run: () => (cloneMode = 'init'), when: () => connected },
    'git.setRemote': { run: () => (cloneMode = 'remote'), when: () => connected && !!repo },
  })
</script>

<FilterShell
  group={sidebarGroup}
  {filters}
  bind:filter={() => (showAccount ? '' : repo), (r) => ((repo = r), (showAccount = false))}
  sidebarLabel={t.git.repos}
  searchLabel={t.git.search}
  filterSearchLabel={t.git.searchRepos}
  page={showAccount && connected ? accountPage : undefined}
  onpageclose={() => (showAccount = false)}
  pageTitle={t.git.account.title}
  bind:query
  refreshing={!connected || finding}
  ready={connected && (repos?.length ?? 0) > 0}
  {footer}
  {error}
  listWidth={tab === 'history' ? '58%' : '42%'}
  splitKey="git-{tab}"
  onrefresh={refresh}
>
  {#snippet sidebarTop()}
    <!-- A phone has the account as a round picture in the toolbar instead. -->
    {#if connected && !isPhone}
      <AccountCard
        {identity}
        active={showAccount}
        onclick={() => {
          showAccount = true
          void identities.load(win.serverID)
        }}
      />
    {/if}
  {/snippet}
  {#snippet actions()}
    {#if isPhone}
      <!-- One row on a phone: everything else in ⋯, the account at the end. -->
      <ActionMenu
        small
        label={t.git.clone.more}
        actions={[
          {
            label: t.git.addFolder,
            disabled: !connected,
            run: () => (editingFolders = true),
          },
          {
            label: t.git.clone.title.clone,
            disabled: !connected,
            run: () => (cloneMode = 'clone'),
          },
          {
            label: t.git.clone.title.init,
            disabled: !connected,
            run: () => (cloneMode = 'init'),
          },
          {
            label: t.git.clone.title.remote,
            disabled: !connected || !repo,
            run: () => (cloneMode = 'remote'),
          },
        ]}
      />
      {#if connected}
        <button
          type="button"
          class="avatar"
          aria-label={t.git.account.title}
          onclick={() => {
            showAccount = true
            void identities.load(win.serverID)
          }}
        >
          <Avatar
            name={accountName(identity) || '?'}
            email={identity?.gitEmail ?? ''}
            src={accountPicture(identity)}
            size={32}
          />
        </button>
      {/if}
    {:else}
      <div class="btn-group">
        <button
          type="button"
          class="btn-sm"
          title={titled(t.git.addFolder, 'git.addFolder')}
          disabled={!connected}
          onclick={() => (editingFolders = true)}
        >
          <Icon name="plus" size={13} />
          {t.git.addFolder}
        </button>
        <button
          type="button"
          class="btn-sm"
          title={titled(t.git.clone.title.clone, 'git.clone')}
          disabled={!connected}
          onclick={() => (cloneMode = 'clone')}
        >
          <Icon name="download" size={13} />
          {t.git.clone.button}
        </button>
        <ActionMenu
          small
          label={t.git.clone.more}
          actions={[
            {
              label: t.git.clone.title.init,
              keys: bindings.label('git.init'),
              disabled: !connected,
              run: () => (cloneMode = 'init'),
            },
            {
              label: t.git.clone.title.remote,
              keys: bindings.label('git.setRemote'),
              disabled: !connected || !repo,
              run: () => (cloneMode = 'remote'),
            },
          ]}
        />
      </div>
    {/if}
  {/snippet}
  {#snippet placeholder()}
    {#if !connected}
      <Empty icon="server" title={t.git.offline} hint={t.git.offlineHint} />
    {:else if missing}
      <NotInstalled
        serverID={win.serverID}
        tool="git"
        name="Git"
        icon="gitBranch"
        onretry={() => void findRepos()}
      />
    {:else if findError}
      <Empty icon="warning" title={findError} />
    {:else if repos === null}
      <Empty icon="gitBranch" title={t.git.finding} />
    {:else}
      <Empty icon="gitBranch" title={t.git.noRepos} hint={t.git.noReposHint} />
    {/if}
  {/snippet}
  {#snippet list()}
    <div class="tabs" role="group" aria-label={t.git.repos}>
      {#each ['changes', 'history'] as const as id (id)}
        <button
          type="button"
          class="tab"
          class:active={tab === id}
          aria-pressed={tab === id}
          onclick={() => ((tab = id), (selected = null))}
        >
          <Icon name={id === 'changes' ? 'file' : 'gitCommit'} size={13} />
          {t.git.tabs[id]}
          {#if id === 'changes' && status && status.changes.length > 0}
            <span class="count">{status.changes.length}</span>
          {/if}
        </button>
      {/each}
    </div>
    {#if tab === 'changes' && status?.truncated}<p class="warn">{t.git.truncated}</p>{/if}
    {#if tab === 'history' && commits}
      <GitGraph
        commits={shown.flatMap((r) => (r.sel.kind === 'commit' ? [r.sel.commit] : []))}
        graph={!query.trim()}
        selected={selected?.startsWith('c:') ? selected.slice(2) : null}
        label={t.git.tabs.history}
        empty={query ? t.git.noMatch : t.git.noCommits}
        onselect={(h) => (selected = `c:${h}`)}
        onmore={loadMore}
      />
    {:else}
      <StatusList
        items={shown}
        {selected}
        label={t.git.tabs[tab]}
        empty={query
          ? t.git.noMatch
          : status === null && !error
            ? t.git.loading
            : tab === 'changes'
              ? t.git.noChanges
              : t.git.loading}
        onselect={(k) => (selected = k)}
      />
    {/if}
    {#if tab === 'history' && more && !query && !loadMore}
      <button type="button" class="more" onclick={() => void loadLog(repo, commits?.length ?? 0)}
        >{t.git.loadMore}</button
      >
    {/if}
  {/snippet}
  {#snippet detail()}
    <RepoInspector
      serverID={win.serverID}
      dir={repo}
      {status}
      sel={current}
      {diff}
      {diffError}
      onchanged={() => {
        void loadStatus(repo)
        commits = null
      }}
    />
  {/snippet}
</FilterShell>

{#snippet accountPage()}
  <AccountPage serverID={win.serverID} {identity} pending={ident.pending} error={ident.error} />
{/snippet}

<CloneDialog
  serverID={win.serverID}
  mode={cloneMode}
  {repo}
  {identity}
  pending={ident.pending}
  oncloned={(dir) => void cloned(dir)}
  onclose={() => (cloneMode = null)}
/>
<FoldersDialog
  open={editingFolders}
  folders={extra}
  onchange={setFolders}
  onclose={() => (editingFolders = false)}
/>

<style>
  .tabs {
    display: flex;
    gap: 4px;
    padding: 8px 12px 4px;
  }

  .tab {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 3px 10px;
    border: 0;
    border-radius: var(--control-radius);
    background: none;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .tab:hover {
    background: var(--row-hover);
  }

  .tab.active {
    background: var(--fill-soft);
    color: var(--fg);
    font-weight: 600;
  }

  .count {
    padding: 0 6px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: var(--text-xxs);
    font-variant-numeric: tabular-nums;
  }

  .warn {
    margin: 2px 16px;
    font-size: var(--text-xs);
    color: var(--warn);
  }

  .more {
    margin: 0 16px 8px;
    padding: 4px;
    border: 0;
    border-radius: var(--control-radius);
    background: none;
    color: var(--accent);
    font-size: var(--text-sm);
  }

  .more:hover {
    background: var(--row-hover);
  }

  /* The account in a phone's toolbar: a round picture at its end. */
  .avatar {
    display: flex;
    padding: 4px;
    border: 0;
    border-radius: 50%;
    background: none;
    line-height: 0;
  }
</style>
