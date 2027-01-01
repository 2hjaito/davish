<script lang="ts">
  // Users (ADR 0057): a server's Linux accounts with a fixed SSH key, and
  // what each may do. Every change shows its command first; the server
  // checks again what the form checked.
  import { untrack } from 'svelte'
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import { onAccessInbox } from '../../lib/api/events'
  import type { AccountAskView, Grants, Listing, Removal, Spec } from '../../lib/api/users'
  import { pendingAccessSection, pendingAccountLink } from '../../lib/deeplink.svelte'
  import AccessApp from '../access/AccessApp.svelte'
  import { formatBytes } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import StatusList, { type StatusItem } from '../../lib/ui/StatusList.svelte'
  import { backend as services } from '../services/backend'
  import { backend as dockerBackend } from '../docker/backend'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import { changeWords, filled, nameProblem } from './model'
  import ApproveDialog from './ApproveDialog.svelte'
  import InviteDialog from './InviteDialog.svelte'
  import JoinDialog from './JoinDialog.svelte'
  import UserDetail from './UserDetail.svelte'

  let { win }: AppProps = $props()
  const u = t.users

  type Filter = 'all' | 'davish' | 'other' | AccessFilter
  /** Davish Access lives here as sections of its own (ADR 0057 step 6). */
  type AccessFilter = 'access-server' | 'access-approve' | 'access-log' | 'access-mine'
  type AccessSection = 'server' | 'approve' | 'log' | 'mine'
  const ACCOUNT_FILTERS = ['all', 'davish', 'other'] as const
  const ACCESS_FILTERS: AccessFilter[] = [
    'access-server',
    'access-approve',
    'access-log',
    'access-mine',
  ]
  const FILTERS: Filter[] = [...ACCOUNT_FILTERS, ...ACCESS_FILTERS]
  const isAccess = (f: Filter): f is AccessFilter => f.startsWith('access-')
  const saved = load('users', { filter: 'all' as Filter })
  let filter = $state<Filter>(FILTERS.includes(saved.filter) ? saved.filter : 'all')
  $effect(() => save('users', { filter }))

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')

  let listing = $state.raw<Listing | null>(null)
  let loading = $state(false)
  let error = $state('')
  let query = $state('')
  let selected = $state<string | null>(null)
  let current = $state.raw<Grants | null>(null)
  let units = $state.raw<string[]>([])
  /** Container names the server has, offered when adding one (ADR 0060). */
  let boxes = $state.raw<string[]>([])
  let busy = $state(false)
  let notice = $state('')

  async function refresh() {
    if (!connected) return
    loading = true
    error = ''
    try {
      await withSudo(win.serverID, 'sudo sh -c "getent passwd …"', async () => {
        listing = await backend.usersList(win.serverID)
      })
    } catch (e) {
      error = toUserError(e).message
    } finally {
      loading = false
    }
    void readSelected()
    services
      .list(win.serverID)
      .then((l) => (units = l.map((x) => x.name).filter((n) => n.endsWith('.service'))))
      .catch(() => (units = []))
    dockerBackend
      .list(win.serverID)
      .then((l) => (boxes = l.map((c) => c.name).sort()))
      .catch(() => (boxes = []))
  }

  $effect(() => {
    if (connected) void refresh()
  })

  // ---------- invitations (ADR 0057 §3) ----------
  const v = u.invite
  let inviting = $state<string | null>(null)
  let requests = $state.raw<string[]>([])
  let approving = $state(false)
  let approveInitial = $state('')
  let joining = $state(false)
  let joinInitial = $state('')
  /** A reply the owner has to hand on, when there was no mailbox. */
  let replyText = $state('')
  let replyCopied = $state(false)

  const readRequests = () =>
    backend
      .usersPendingRequests()
      .then((r) => (requests = r ?? []))
      .catch(() => {})
  $effect(() => {
    void readRequests()
    return onAccessInbox((p) => {
      const q = p as { accounts?: number; approved?: string[] }
      if (q.accounts) void readRequests()
      if (q.approved?.length) notice = v.inboxApproved
    })
  })

  // A davish://account link: an invitation to answer, a reply to take, or
  // a request to approve.
  $effect(() => {
    const link = pendingAccountLink.link
    if (!link) return
    untrack(() => {
      pendingAccountLink.link = null
      if (link.tab === 'accountApprove') {
        approveInitial = link.text
        approving = true
      } else if (link.text.includes(':account-reply.')) {
        void takeReply(link.text)
      } else {
        joinInitial = link.text
        joining = true
      }
    })
  })

  async function takeReply(text: string) {
    const joins = await backend.usersJoins().catch(() => ({}) as Record<string, boolean>)
    for (const [id, approved] of Object.entries(joins)) {
      if (approved) continue
      try {
        await backend.usersAnswer(id, text)
        notice = v.inboxApproved
        return
      } catch {
        // Not this one.
      }
    }
    error = t.errors.INVALID_INPUT
  }

  async function reviewApprove(text: string, view: AccountAskView) {
    error = ''
    try {
      const plan = await backend.usersPlanApprove(text)
      approving = false
      pending = {
        title: v.approveCmdTitle(view.ask.name || '—', view.ask.user),
        body: v.approveCmdBody,
        action: v.approve.replace('…', ''),
        tone: 'primary',
        command: plan.command,
        terminal: plan.terminal,
        run: async () => {
          const r = await backend.usersApprove(text, plan.command)
          if (r.sent) notice = v.approvedSent(view.ask.name || view.ask.user)
          else {
            replyText = r.reply
            replyCopied = false
          }
          await readRequests()
        },
      }
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function readSelected() {
    current = null
    const name = selected
    if (!name || !connected) return
    try {
      const c = await backend.usersReadGrants(win.serverID, name)
      if (selected === name) current = filled(c.grants)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  const rows = $derived.by<StatusItem[]>(() =>
    (listing?.users ?? [])
      .filter((x) => filter === 'all' || (filter === 'davish') === x.davish)
      .filter((x) => !query.trim() || x.name.includes(query.trim().toLowerCase()))
      .map((x) => ({
        key: x.name,
        name: x.name,
        health: x.login === 'no' ? 'failed' : x.login === 'unknown' ? 'busy' : 'ok',
        note: groupsNote(x.groups.filter((g) => g !== x.name && g !== 'davish-users')),
        title: x.home,
      })),
  )
  /** Three groups at most, so a long list never pushes the name out of its row. */
  const groupsNote = (gs: string[]) =>
    gs.length > 3 ? `${gs.slice(0, 3).join(', ')} +${gs.length - 3}` : gs.join(', ')
  const user = $derived(listing?.users.find((x) => x.name === selected) ?? null)

  const ACCESS_ICONS = { server: 'server', approve: 'userCheck', log: 'list', mine: 'key' } as const
  const filters = $derived<FilterItem[]>([
    ...ACCOUNT_FILTERS.map((f) => ({
      id: f,
      label: u.filters[f],
      icon: f === 'davish' ? ('userCheck' as const) : ('users' as const),
      count: (listing?.users ?? []).filter((x) => f === 'all' || (f === 'davish') === x.davish)
        .length,
    })),
    ...ACCESS_FILTERS.map((f, i) => {
      const sec = f.slice('access-'.length) as AccessSection
      return {
        id: f,
        label: t.access.filters[sec],
        icon: ACCESS_ICONS[sec],
        section: i === 0 ? t.apps.access : undefined,
      }
    }),
  ])

  // The Access section shown, kept with the Users filter.
  let accessSection = $state<AccessSection>('server')
  $effect(() => {
    if (isAccess(filter)) accessSection = filter.slice('access-'.length) as AccessSection
  })
  $effect(() => {
    const f = `access-${accessSection}` as AccessFilter
    if (isAccess(untrack(() => filter)) && untrack(() => filter) !== f) filter = f
  })

  // "Open Access" (a link, a revoke, the menu) for this server shows its
  // section here; the embedded Access then takes the link or the revoke as
  // it always did. Each opener names its section, used once.
  $effect(() => {
    const want = pendingAccessSection.section
    if (!want || pendingAccessSection.serverID !== win.serverID) return
    untrack(() => {
      pendingAccessSection.section = ''
      filter = `access-${want}`
    })
  })

  // ---------- confirmations ----------
  let pending = $state.raw<{
    title: string
    body: string
    action: string
    tone: 'danger' | 'primary'
    command: string
    terminal: string
    extra?: 'change' | 'removal'
    run: () => Promise<unknown>
  } | null>(null)
  let change = $state.raw<{ add: string[]; remove: string[] } | null>(null)
  let removal = $state.raw<Removal | null>(null)
  let dropHome = $state(false)

  async function confirm() {
    const p = pending
    if (!p) return
    busy = true
    try {
      const ok = await withSudo(win.serverID, p.command, p.run, p.terminal)
      if (ok) pending = null
      await refresh()
    } catch (e) {
      error = toUserError(e).message
      pending = null
      await refresh()
    } finally {
      busy = false
    }
  }

  // ---------- new account ----------
  let adding = $state(false)
  let form = $state<Spec>({ name: '', key: '', expires: '' })
  let formError = $state('')

  async function reviewCreate() {
    const spec: Spec = {
      name: form.name.trim().toLowerCase(),
      key: form.key.trim(),
      expires: form.expires,
    }
    formError = nameProblem(spec.name)
    if (formError) return
    try {
      const plan = await backend.usersPlanCreate(win.serverID, spec)
      adding = false
      pending = {
        title: u.createTitle(spec.name),
        body: u.createBody,
        action: u.create,
        tone: 'primary',
        command: plan.command,
        terminal: plan.terminal,
        run: async () => {
          await backend.usersCreate(win.serverID, spec, plan.command)
          selected = spec.name
          notice = u.created(spec.name)
        },
      }
    } catch (e) {
      formError = toUserError(e).message
    }
  }

  // ---------- rights ----------
  async function reviewGrants(want: Grants) {
    const name = selected
    if (!name) return
    error = ''
    try {
      const gp = await backend.usersPlanGrants(win.serverID, name, want)
      change = { add: gp.change.add ?? [], remove: gp.change.remove ?? [] }
      pending = {
        title: u.grantsTitle(name),
        body: u.grantsBody,
        action: u.save.replace('…', ''),
        tone: 'primary',
        command: gp.plan.command,
        terminal: gp.plan.terminal,
        extra: 'change',
        run: async () => {
          await backend.usersApplyGrants(win.serverID, name, want, gp.plan.command)
          notice = u.saved
        },
      }
    } catch (e) {
      error = toUserError(e).message
    }
  }

  // ---------- removal ----------
  async function reviewRemove(drop: boolean) {
    const name = selected
    if (!name) return
    error = ''
    try {
      const r = await backend.usersReadRemoval(win.serverID, name)
      removal = {
        ...r,
        grants: filled(r.grants),
        processes: r.processes ?? [],
        elsewhere: r.elsewhere ?? [],
      }
      const plan = await backend.usersPlanRemove(win.serverID, name, drop)
      pending = {
        title: u.removeTitle(name),
        body: u.removeBody,
        action: u.removeAccount.replace('…', ''),
        tone: 'danger',
        command: plan.command,
        terminal: plan.terminal,
        extra: 'removal',
        run: async () => {
          const kept = await backend.usersRemove(win.serverID, name, drop, plan.command)
          selected = null
          notice = kept ? u.kept(name, kept) : u.removed(name)
        },
      }
    } catch (e) {
      error = toUserError(e).message
    }
  }

  function startRemove() {
    dropHome = false
    void reviewRemove(false)
  }

  const hasGrants = (g: Grants) =>
    g.folders.length > 0 ||
    g.services.length > 0 ||
    g.containers.length > 0 ||
    g.nginx ||
    g.docker ||
    g.journal ||
    g.sudo ||
    g.cron
</script>

{#snippet accountDetail()}
  {#if user}
    {#key user.name}
      <UserDetail
        {user}
        {current}
        {units}
        {boxes}
        {busy}
        onsave={(g) => void reviewGrants(g)}
        oninvite={() => (inviting = user.name)}
        onremove={startRemove}
      />
    {/key}
  {:else}
    <Empty icon="users" title={u.noSelection} />
  {/if}
{/snippet}

<FilterShell
  group={server?.name ?? ''}
  {filters}
  bind:filter={() => filter, (f) => ((filter = f as Filter), (selected = null))}
  sidebarLabel={u.sections}
  searchLabel={u.search}
  bind:query
  refreshing={loading}
  ready={isAccess(filter) || (connected && listing !== null)}
  footer={isAccess(filter) ? '' : notice || u.count(rows.length)}
  detail={isAccess(filter) ? undefined : accountDetail}
  {error}
  onrefresh={() => void refresh()}
>
  {#snippet actions()}
    <button
      class="tool"
      class:badge={requests.length > 0}
      aria-label={requests.length ? v.requestsCount(requests.length) : v.requests}
      title={requests.length ? v.requestsCount(requests.length) : v.requests}
      onclick={() => {
        approveInitial = ''
        approving = true
      }}
    >
      <Icon name="userCheck" size={15} strokeWidth={2.2} />
    </button>
    <button
      class="tool"
      aria-label={v.join}
      title={v.join}
      onclick={() => {
        joinInitial = ''
        joining = true
      }}
    >
      <Icon name="link" size={15} strokeWidth={2.2} />
    </button>
    <button
      class="tool"
      aria-label={u.add}
      title={u.add}
      disabled={!connected}
      onclick={() => {
        form = { name: '', key: '', expires: '' }
        formError = ''
        adding = true
      }}
    >
      <Icon name="plus" size={15} strokeWidth={2.2} />
    </button>
  {/snippet}
  {#snippet placeholder()}
    {#if !connected}
      <Empty icon="server" title={u.offline} hint={u.offlineHint} />
    {:else}
      <Empty icon="users" title={error || u.loading} />
    {/if}
  {/snippet}
  {#snippet list()}
    {#if isAccess(filter)}
      <AccessApp {win} embedded bind:section={accessSection} />
    {:else}
      <StatusList
        items={rows}
        {selected}
        label={u.search}
        empty={query ? u.noMatch : u.empty}
        onselect={(k) => {
          selected = k
          notice = ''
          void readSelected()
        }}
      />
    {/if}
  {/snippet}
</FilterShell>

<InviteDialog
  serverID={win.serverID}
  serverName={server?.name ?? ''}
  user={inviting}
  onclose={() => (inviting = null)}
/>

<ApproveDialog
  open={approving}
  pending={requests}
  initial={approveInitial}
  {busy}
  onclose={() => (approving = false)}
  onapprove={(text, view) => void reviewApprove(text, view)}
/>

<JoinDialog
  open={joining}
  initial={joinInitial}
  onclose={() => (joining = false)}
  onjoined={() => {}}
/>

<Dialog open={replyText !== ''} title={v.approveTitle} width={460} onclose={() => (replyText = '')}>
  <p>{v.approvedReply}</p>
  <textarea class="input mono reply" rows="3" readonly value={replyText}></textarea>
  {#snippet footer()}
    <span class="spacer"></span>
    <button
      type="button"
      class="btn btn-primary"
      onclick={async () => {
        await copyText(replyText)
        replyCopied = true
      }}>{replyCopied ? v.copied : v.copyText}</button
    >
  {/snippet}
</Dialog>

<Dialog open={adding} title={u.add} width={480} onclose={() => (adding = false)}>
  <form id="users-new" onsubmit={(e) => (e.preventDefault(), void reviewCreate())}>
    <label class="field">
      <span>{u.name}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        class="input"
        bind:value={form.name}
        placeholder="hood"
        autofocus
        spellcheck="false"
        autocapitalize="off"
        autocomplete="off"
      />
    </label>
    <label class="field">
      <span>{u.key}</span>
      <textarea
        class="input mono"
        rows="3"
        bind:value={form.key}
        placeholder="ssh-ed25519 AAAA… hood@laptop"
        spellcheck="false"></textarea>
      <small class="muted">{u.keyHint}</small>
    </label>
    <label class="field">
      <span>{u.expires}</span>
      <input class="input" type="date" bind:value={form.expires} />
      <small class="muted">{u.expiresHint}</small>
    </label>
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
  </form>
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (adding = false)}>{u.cancel}</button>
    <button type="submit" form="users-new" class="btn btn-primary" disabled={!form.name.trim()}
      >{u.create}</button
    >
  {/snippet}
</Dialog>

<ConfirmCommand
  command={pending?.command ?? null}
  title={pending?.title ?? ''}
  body={pending?.body ?? ''}
  action={pending?.action ?? ''}
  tone={pending?.tone ?? 'danger'}
  {busy}
  onclose={() => (pending = null)}
  onconfirm={() => void confirm()}
>
  {#snippet extra()}
    {#if pending?.extra === 'change' && change}
      <div class="box">
        {#if change.add.length}<p><strong>{u.adds}</strong></p>
          <ul>
            {#each change.add as k (k)}<li>{changeWords(k)}</li>{/each}
          </ul>{/if}
        {#if change.remove.length}<p><strong>{u.takes}</strong></p>
          <ul>
            {#each change.remove as k (k)}<li>{changeWords(k)}</li>{/each}
          </ul>{/if}
      </div>
    {:else if pending?.extra === 'removal' && removal}
      <div class="box">
        <p><strong>{u.removeWill}</strong></p>
        <ul>
          {#if hasGrants(removal.grants)}<li>{u.rightsBack}</li>{/if}
          {#if removal.processes.length}<li>{u.processes(removal.processes.join(', '))}</li>{/if}
          {#if removal.crontab}<li>{u.crontab}</li>{/if}
          {#if removal.homeFiles < 0}
            <li>{u.homeNone}</li>
          {:else if !dropHome}
            <li>{u.homeKeptNote(removal.home)}</li>
          {:else}
            <li class="danger-text">
              {u.homeHas(removal.home, removal.homeFiles, formatBytes(removal.homeBytes))}
            </li>
          {/if}
        </ul>
        {#if removal.homeFiles >= 0}
          <label class="check">
            <input
              type="checkbox"
              checked={dropHome}
              disabled={busy}
              onchange={(e) => {
                dropHome = e.currentTarget.checked
                void reviewRemove(dropHome)
              }}
            />
            {u.dropHome}
          </label>
        {/if}
        {#if removal.elsewhere.length}
          <p>{u.elsewhere}</p>
          <pre class="mono">{removal.elsewhere.join('\n')}{removal.more ? '\n' + u.more : ''}</pre>
        {/if}
      </div>
    {/if}
  {/snippet}
</ConfirmCommand>

<style>
  .badge {
    color: var(--accent);
  }
  .reply {
    width: 100%;
    box-sizing: border-box;
  }
  #users-new {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .spacer {
    flex: 1;
  }
  .muted {
    color: var(--fg-muted);
  }
  .error {
    color: var(--danger);
    font-size: var(--text-sm);
    margin: 0;
  }
  .box {
    font-size: var(--text-sm);
  }
  .box p {
    margin: 4px 0;
  }
  .box ul {
    margin: 0 0 6px;
    padding-left: 18px;
  }
  .box pre {
    margin: 0;
    font-size: var(--text-xs);
    white-space: pre-wrap;
  }
  .danger-text {
    color: var(--danger);
  }
  .check {
    display: flex;
    gap: 6px;
    align-items: center;
    margin: 6px 0;
  }
</style>
