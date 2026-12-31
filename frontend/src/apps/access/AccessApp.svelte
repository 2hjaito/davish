<script lang="ts">
  // Davish Access (ADR 0051, docs/access-spec.md): time-limited, view-only
  // logins by SSH certificate. The owner sets a server up, creates access
  // users, invites, approves requests and revokes; a member adds a server
  // from an invitation, asks, and saves the certificate it gets back.
  import { untrack } from 'svelte'

  import {
    NO_TIME,
    type AskView,
    type Grant,
    type GroupChange,
    type GroupRemoval,
    type GroupTemplate,
    type InviteView,
    type ApproveResult,
    type JoinView,
    type PendingView,
    type Issued,
    type Login,
    type Member,
    type Removal,
    type Scan,
    type Shared,
    type ServerView,
    type UserSpec,
  } from '../../lib/api/access'
  import { backend } from './backend'
  import { copyText } from '../../lib/api/clipboard'
  import { pendingLink, pendingRevoke } from '../../lib/deeplink.svelte'
  import { openURL } from '../../lib/api/runtime'
  import { toUserError } from '../../lib/api/errors'
  import { accountName, checkUserForm } from './formCheck'
  import { locale, t } from '../../lib/i18n'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import { snippets } from '../../lib/stores/snippets.svelte'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import type { AppProps } from '../types'

  const {
    accessAcceptInvite,
    accessAnswer,
    accessApprove,
    accessAsk,
    accessCreateUser,
    accessGrant,
    accessInvite,
    accessListRemoval,
    accessLog,
    accessLogins,
    accessMembers,
    accessOpenRequest,
    accessPin,
    accessPlanRevoke,
    accessPlanUser,
    accessPreviewInvite,
    accessQR,
    accessRemoveSetup,
    accessRemoveUser,
    accessRevoke,
    accessScan,
    accessSetup,
    accessUnpin,
    accessView,
    accessCheckInbox,
    accessShare,
    accessShared,
    accessAddShared,
    accessGroups,
    accessSaveGroup,
    accessDeleteGroup,
    accessPlanGroup,
    accessSetUpGroup,
    accessPlanGroupChange,
    accessChangeGroup,
    accessListGroupRemoval,
    accessRemoveGroup,
    accessInviteToGroup,
    accessPendingJoins,
    accessOpenJoin,
    accessMatchJoin,
    accessApproveJoin,
    accessSendInvite,
    accessPreviewGroupInvite,
    accessJoinGroup,
    accessOffers,
    accessDropOffer,
    accessPendingViews,
    accessApproveMany,
  } = backend

  type Filter = 'server' | 'approve' | 'log' | 'mine'
  const FILTERS: Filter[] = ['server', 'approve', 'log', 'mine']
  const a = t.access
  const fill = (s: string, k: string, v: string | number) => s.replace(`{${k}}`, String(v))
  const isPhone = import.meta.env.MODE === 'mobile'

  let {
    win,
    embedded = false,
    section = $bindable(),
  }: AppProps & {
    /** Shown inside the Users app, which holds the sections (ADR 0057 step 6). */
    embedded?: boolean
    section?: Filter
  } = $props()
  const saved = load('access', { filter: 'server' as Filter })
  // The first section: the one Users asked for, else the one last shown.
  let filter = $state<Filter>(
    untrack(() =>
      embedded && section && FILTERS.includes(section)
        ? section
        : FILTERS.includes(saved.filter)
          ? saved.filter
          : 'server',
    ),
  )
  // Inside Users, the section is the Users app's; a link here moves it too.
  $effect(() => {
    if (embedded && section && section !== untrack(() => filter)) filter = section
  })
  $effect(() => {
    if (embedded && filter !== untrack(() => section)) section = filter
  })
  let query = $state('')
  let error = $state('')
  let loading = $state(false)
  let busy = $state(false)
  $effect(() => save('access', { filter }))

  const srv = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(srv?.state === 'connected')

  const filters = $derived<FilterItem[]>(
    FILTERS.map((f) => ({ id: f, label: a.filters[f], icon: ICONS[f] })),
  )
  const ICONS = { server: 'server', approve: 'userCheck', log: 'list', mine: 'key' } as const

  // ---------- this server ----------
  let view = $state.raw<ServerView | null>(null)
  let users = $derived(view?.status.users ?? [])
  let groups = $derived(view?.status.groups ?? [])
  let logins = $state.raw<Login[]>([])
  /** The group templates on this device (ADR 0054). */
  let templates = $state.raw<GroupTemplate[]>([])
  const groupOf = (u: string) => groups.find((g) => g.members.includes(u))?.name

  async function loadServer() {
    if (!connected) return
    loading = true
    error = ''
    try {
      await withSudo(win.serverID, 'sudo sshd -T', async () => {
        view = await accessView(win.serverID)
      })
      if (view?.status.ours) logins = await accessLogins(win.serverID).catch(() => [])
      templates = await accessGroups().catch(() => [])
      members = await accessMembers().catch(() => [])
    } catch (e) {
      error = toUserError(e).message
    } finally {
      loading = false
    }
  }

  /** A command waiting for the user's yes. */
  let pending = $state.raw<{
    title: string
    body: string
    action: string
    tone: 'danger' | 'primary'
    command: string
    terminal: string
    extra?: 'dropIn' | 'scan' | 'removal' | 'change' | 'groupRemoval'
    /** Folders the command shares, for the scan's setfacl warning. */
    shares?: number
    run: () => Promise<unknown>
  } | null>(null)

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
    } finally {
      busy = false
    }
  }

  function askSetup() {
    if (!view) return
    const v = view
    pending = {
      title: a.setupTitle,
      body: a.setupBody,
      action: a.setupAction,
      tone: 'primary',
      command: v.plan.setup.command,
      terminal: v.plan.setup.terminal,
      extra: 'dropIn',
      run: () => accessSetup(win.serverID, v.plan.setup.command),
    }
  }

  function askRemoveSetup() {
    if (!view) return
    const v = view
    pending = {
      title: a.removeSetupTitle,
      body: a.removeSetupBody,
      action: a.removeAction,
      tone: 'danger',
      command: v.plan.remove.command,
      terminal: v.plan.remove.terminal,
      run: () => accessRemoveSetup(win.serverID, v.plan.remove.command),
    }
  }

  // Adding an access user: the form, then the scan with the confirmation.
  let adding = $state(false)
  let form = $state({ name: '', folders: '', journal: false, expires: '', group: '' })
  let scan = $state.raw<Scan | null>(null)
  /** Why the add-account form was not sent, shown in the form itself. */
  let formError = $state('')

  function spec(): UserSpec {
    return {
      name: 'davish-' + accountName(form.name),
      folders: form.folders
        .split('\n')
        .map((f) => f.trim())
        .filter(Boolean),
      journal: form.journal,
      expires: form.expires ? new Date(form.expires + 'T23:59:59').toISOString() : NO_TIME,
      group: form.group,
    }
  }
  /** The group member an account is being made for, by fingerprint. */
  let createFor = ''
  const slug = (n: string) =>
    n
      .toLowerCase()
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .replace(/đ/g, 'd')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^[^a-z]+|-+$/g, '')
      .slice(0, 20)
  function accountFor(group: string, m: Member) {
    addMember(group)
    form.name = slug(m.name)
    createFor = m.fingerprint
  }
  const waitingIn = (group: string) =>
    members.filter((m) => m.group === group && !m.users?.[win.serverID])
  let groupInvite = $state<{ group: string; person: string; days: number } | null>(null)
  async function makeGroupInvite() {
    const g = groupInvite
    if (!g) return
    save('accessOwner', { name: ownerName })
    groupInvite = null
    try {
      const r = await accessInviteToGroup(g.group, g.person.trim(), ownerName.trim(), g.days)
      await show(a.groups.inviteTitle, a.groups.inviteHint, r.link)
      const v = { g: g.group, o: ownerName.trim() || '—', l: r.link }
      const body = a.groups.mailBody.replace(/\{(g|o|l)\}/g, (_, k: 'g' | 'o' | 'l') => v[k])
      const subject = fill(a.groups.mailSubject, 'g', g.group)
      if (share)
        share = {
          ...share,
          mail: `mailto:?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`,
        }
    } catch (e) {
      error = toUserError(e).message
    }
  }
  function addMember(group: string) {
    form = {
      name: '',
      folders: '',
      journal: !!templates.find((x) => x.name === group)?.journal,
      expires: '',
      group,
    }
    formError = ''
    adding = true
  }

  async function reviewUser() {
    error = ''
    formError = checkUserForm(form.name, spec().folders)
    if (formError) return
    try {
      const u = spec()
      const plan = await accessPlanUser(win.serverID, u)
      scan = await accessScan(win.serverID)
      adding = false
      pending = {
        title: a.createTitle,
        body: a.createBody,
        action: a.createAction,
        tone: 'primary',
        command: plan.create.command,
        terminal: plan.create.terminal,
        extra: 'scan',
        shares: u.folders.length,
        run: async () => {
          await accessCreateUser(win.serverID, u, plan.create.command)
          const fp = createFor
          createFor = ''
          if (!fp) return
          const r = await accessSendInvite(win.serverID, u.name, fp, ownerName.trim())
          await show(a.inviteTitle, a.inviteHint, r.request, r.sent ? a.sentReply : '')
        },
      }
    } catch (e) {
      if (adding) formError = toUserError(e).message
      else error = toUserError(e).message
    }
  }

  let removal = $state.raw<Removal | null>(null)
  let kept = $state('')
  async function askRemoveUser(name: string) {
    error = ''
    try {
      removal = await accessListRemoval(win.serverID, name)
      const plan = await accessPlanUser(win.serverID, {
        name,
        folders: [],
        journal: false,
        expires: NO_TIME,
      })
      pending = {
        title: a.removeUserTitle,
        body: a.removeUserBody,
        action: a.removeAction,
        tone: 'danger',
        command: plan.remove.command,
        terminal: plan.remove.terminal,
        extra: 'removal',
        run: async () => {
          kept = await accessRemoveUser(win.serverID, name, plan.remove.command)
        },
      }
    } catch (e) {
      error = toUserError(e).message
    }
  }

  // ---------- access groups (ADR 0054) ----------
  let groupForm = $state<{
    mode: 'new' | 'apply' | 'edit'
    name: string
    folders: string
    journal: boolean
  } | null>(null)
  const lines = (t: string) =>
    t
      .split('\n')
      .map((f) => f.trim())
      .filter(Boolean)
  function openGroup(mode: 'new' | 'apply' | 'edit', name = '') {
    const tpl = templates.find((x) => x.name === name)
    const here = groups.find((g) => g.name === name)?.folders
    const other = tpl ? Object.values(tpl.servers)[0] : undefined
    groupForm = {
      mode,
      name: name.replace(/^davish-g-/, ''),
      folders: (here ?? tpl?.servers[win.serverID] ?? other ?? []).join('\n'),
      journal: tpl?.journal ?? false,
    }
  }
  let change = $state.raw<GroupChange | null>(null)
  async function reviewGroup() {
    const f = groupForm
    if (!f) return
    error = ''
    try {
      const g = { name: 'davish-g-' + f.name.trim(), folders: lines(f.folders) }
      await accessSaveGroup(g.name, f.journal)
      templates = await accessGroups()
      if (f.mode === 'edit') {
        const c = await accessPlanGroupChange(win.serverID, g)
        change = c
        groupForm = null
        pending = {
          title: a.groups.changeTitle,
          body: a.groups.changeBody,
          action: a.groups.changeAction,
          tone: 'danger',
          command: c.plan.command,
          terminal: c.plan.terminal,
          extra: 'change',
          run: () => accessChangeGroup(win.serverID, g, c.old, c.plan.command),
        }
        return
      }
      const plan = await accessPlanGroup(win.serverID, g)
      scan = await accessScan(win.serverID)
      groupForm = null
      pending = {
        title: a.groups.setUpTitle,
        body: a.groups.setUpBody,
        action: a.groups.setUpAction,
        tone: 'primary',
        command: plan.setUp.command,
        terminal: plan.setUp.terminal,
        extra: 'scan',
        shares: g.folders.length,
        run: () => accessSetUpGroup(win.serverID, g, plan.setUp.command),
      }
    } catch (e) {
      error = toUserError(e).message
    }
  }
  let groupRemoval = $state.raw<GroupRemoval | null>(null)
  async function askRemoveGroup(name: string) {
    error = ''
    try {
      groupRemoval = await accessListGroupRemoval(win.serverID, name)
      const plan = await accessPlanGroup(win.serverID, { name, folders: [] })
      pending = {
        title: a.groups.removeTitle,
        body: a.groups.removeBody,
        action: a.groups.remove,
        tone: 'danger',
        command: plan.remove.command,
        terminal: plan.remove.terminal,
        extra: 'groupRemoval',
        run: () => accessRemoveGroup(win.serverID, name, plan.remove.command),
      }
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function forgetGroup(name: string) {
    await accessDeleteGroup(name).catch((e) => (error = toUserError(e).message))
    templates = await accessGroups().catch(() => [])
  }

  // ---------- QR and text to hand over ----------
  let share = $state.raw<{
    title: string
    hint: string
    text: string
    src: string
    note?: string
    mail?: string
  } | null>(null)
  let copied = $state(false)
  async function show(title: string, hint: string, text: string, note = '') {
    copied = false
    share = { title, hint, text, src: '', note }
    try {
      share = { title, hint, text, src: await accessQR(text), note }
    } catch {
      // The text alone still works.
    }
  }
  async function copyShare() {
    if (share) copied = await copyText(share.text)
  }

  let inviting = $state<string | null>(null)
  let ownerName = $state(load('accessOwner', { name: '' }).name)
  async function makeInvite() {
    const user = inviting
    if (!user) return
    save('accessOwner', { name: ownerName })
    inviting = null
    try {
      await show(
        a.inviteTitle,
        a.inviteHint,
        await accessInvite(win.serverID, user, ownerName.trim()),
      )
    } catch (e) {
      error = toUserError(e).message
    }
  }

  // ---------- approving ----------
  /** Requests that came through the account mailbox. */
  let joins = $state.raw<string[]>([])
  async function loadPending() {
    await accessCheckInbox().catch(() => {})
    views = await accessPendingViews().catch(() => [])
    picked = picked.filter((t) => views.some((v) => v.text === t))
    joins = await accessPendingJoins().catch(() => [])
  }

  // Approving several at once (ADR 0054, step 4): one fingerprint check per
  // server; each request still gets its own certificate. Only members whose
  // safety number was compared can be picked.
  let views = $state.raw<PendingView[]>([])
  let picked = $state<string[]>([])
  let results = $state.raw<(ApproveResult & { who: string })[]>([])
  const pickable = (v: PendingView) => v.view.known && !v.error
  const nameOfText = (t: string) => views.find((v) => v.text === t)?.view.ask.name || '—'
  async function approvePicked() {
    busy = true
    error = ''
    const done: ApproveResult[] = []
    try {
      const byServer: Record<string, string[]> = {}
      for (const t of picked) {
        const s = views.find((v) => v.text === t)?.view.ask.server ?? ''
        byServer[s] = [...(byServer[s] ?? []), t]
      }
      for (const [server, texts] of Object.entries(byServer)) {
        await withSudo(server, 'sudo sshd -T', async () => {
          done.push(...(await accessApproveMany(texts)))
        })
      }
      results = done.map((r) => ({ ...r, who: nameOfText(r.text) }))
      picked = []
      await loadPending()
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }
  let join = $state.raw<JoinView | null>(null)
  let joinedNote = $state('')
  async function matchJoin() {
    try {
      await accessMatchJoin(requestText)
      join = await accessOpenJoin(requestText)
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function approveJoin() {
    if (!join) return
    try {
      const m = await accessApproveJoin(requestText)
      joinedNote = fill(a.groups.joined, 'n', m?.name || '—')
      join = null
      requestText = ''
      joins = await accessPendingJoins().catch(() => [])
    } catch (e) {
      error = toUserError(e).message
    }
  }
  function pick(text: string) {
    requestText = text
    void readRequest()
  }
  let requestText = $state('')
  let ask = $state.raw<AskView | null>(null)
  async function readRequest() {
    error = ''
    ask = null
    join = null
    joinedNote = ''
    try {
      if (requestText.includes(':join.')) {
        join = await accessOpenJoin(requestText)
        return
      }
      ask = await accessOpenRequest(requestText)
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function pin() {
    if (!ask) return
    try {
      await accessPin(ask.ask.member, ask.ask.name, ask.ask.account ?? '', ask.ask.box ?? '')
      ask = await accessOpenRequest(requestText)
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function approve() {
    if (!ask) return
    busy = true
    error = ''
    try {
      const reply = await withSudo(ask.ask.server, 'sudo sshd -T', async () => {
        const r = await accessApprove(requestText)
        await show(a.approve.replyTitle, a.approve.replyHint, r.reply, r.sent ? a.sentReply : '')
        views = await accessPendingViews().catch(() => [])
      })
      if (reply) {
        ask = null
        requestText = ''
      }
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  // ---------- the log ----------
  let log = $state.raw<Issued[]>([])
  let members = $state.raw<Member[]>([])
  async function loadLog() {
    loading = true
    error = ''
    try {
      ;[log, members] = await Promise.all([accessLog(), accessMembers()])
    } catch (e) {
      error = toUserError(e).message
    } finally {
      loading = false
    }
  }
  const stateOf = (e: Issued) =>
    e.revoked ? a.log.revoked : new Date(e.expires) < new Date() ? a.log.expired : a.log.active
  const serverName = (id: string) => servers.list.find((s) => s.id === id)?.name ?? id
  async function askRevoke(e: Issued) {
    error = ''
    try {
      const plan = await accessPlanRevoke(e.server, e.user, [e.serial])
      pending = {
        title: a.log.revokeTitle,
        body: a.log.revokeBody,
        action: a.log.revoke,
        tone: 'danger',
        command: plan.command,
        terminal: plan.terminal,
        run: () => accessRevoke(e.server, e.user, [e.serial], plan.command),
      }
    } catch (err) {
      error = toUserError(err).message
    }
  }
  async function forget(m: Member) {
    await accessUnpin(m.fingerprint).catch((e) => (error = toUserError(e).message))
    members = await accessMembers()
  }

  // ---------- sharing a list (step 8) ----------
  let sharing = $state(false)
  let shareTo = $state<string[]>([])
  let shareServers = $state<string[]>([])
  let shareCommands = $state<string[]>([])
  let shareNote = $state('')
  const mineServers = $derived(servers.list.filter((s) => s.auth !== 'access'))
  async function sendShare() {
    error = ''
    try {
      const cmds = snippets.list
        .filter((x) => shareCommands.includes(x.id))
        .map((x) => ({ name: x.name, command: x.command, tags: x.tags }))
      const sent = await accessShare(shareTo, shareServers, cmds, ownerName.trim())
      shareNote = fill(a.shareSent, 'n', sent.length)
      sharing = false
    } catch (e) {
      error = toUserError(e).message
    }
  }
  const toggle = (list: string[], id: string) =>
    list.includes(id) ? list.filter((x) => x !== id) : [...list, id]

  // ---------- the member's side ----------
  const mine = $derived(servers.list.filter((s) => s.auth === 'access'))
  let grants = $state.raw<Record<string, Grant>>({})
  let inviteText = $state('')
  let preview = $state.raw<InviteView | null>(null)
  let gpreview = $state.raw<{
    invite: { group: string; person: string; ownerName: string }
    safety: string
  } | null>(null)
  let offers = $state.raw<{ text: string; view: InviteView }[]>([])
  async function joinGroup() {
    save('accessName', { name: askForm.name })
    try {
      const r = await accessJoinGroup(inviteText, askForm.name.trim())
      gpreview = null
      inviteText = ''
      await show(a.groups.invitedTo, a.groups.joinHint, r.request, r.sent ? a.groups.sentJoin : '')
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function takeOffer(text: string, add: boolean) {
    try {
      if (add) await accessAcceptInvite(text)
      else await accessDropOffer(text)
      await servers.reload()
      await loadMine()
    } catch (e) {
      error = toUserError(e).message
    }
  }
  let asking = $state<string | null>(null)
  let askForm = $state({ hours: 1, reason: '', name: load('accessName', { name: '' }).name })
  let replyFor = $state<string | null>(null)
  let replyText = $state('')

  let shared = $state.raw<Shared[]>([])
  let addedShared = $state<string[]>([])
  async function addShared(owner: string, i: number) {
    try {
      await accessAddShared(owner, i)
      addedShared = [...addedShared, owner + i]
      await servers.reload()
    } catch (e) {
      error = toUserError(e).message
    }
  }
  function addCommand(c: { name: string; command: string; tags?: string[] }, key: string) {
    snippets.add({ name: c.name, command: c.command, serverID: '', tags: c.tags })
    addedShared = [...addedShared, key]
  }

  async function loadMine() {
    shared = await accessShared().catch(() => [])
    const texts = await accessOffers().catch(() => [])
    offers = (
      await Promise.all(
        texts.map((text) =>
          accessPreviewInvite(text)
            .then((view) => ({ text, view }))
            .catch(() => null),
        ),
      )
    ).filter((x) => x !== null)
    const out: Record<string, Grant> = {}
    for (const s of mine) out[s.id] = await accessGrant(s.id).catch(() => ({}) as Grant)
    grants = out
  }
  async function previewInvite() {
    error = ''
    preview = null
    gpreview = null
    try {
      if (inviteText.includes('ginvite.')) {
        gpreview = await accessPreviewGroupInvite(inviteText)
        return
      }
      preview = await accessPreviewInvite(inviteText)
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function acceptInvite() {
    try {
      await accessAcceptInvite(inviteText)
      preview = null
      inviteText = ''
      await servers.reload()
      await loadMine()
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function makeAsk() {
    const id = asking
    if (!id) return
    save('accessName', { name: askForm.name })
    asking = null
    try {
      const r = await accessAsk(id, askForm.hours * 60, askForm.reason, askForm.name.trim())
      await show(a.mine.askTitle, a.mine.askHint, r.request, r.sent ? a.sentAsk : '')
    } catch (e) {
      error = toUserError(e).message
    }
  }
  async function saveReply() {
    const id = replyFor
    if (!id) return
    try {
      await accessAnswer(id, replyText)
      replyFor = null
      replyText = ''
      await loadMine()
    } catch (e) {
      error = toUserError(e).message
    }
  }
  // sshd's journal writes +0700; Date wants +07:00.
  const when = (iso: string) =>
    new Date(iso.replace(/([+-]\d\d)(\d\d)$/, '$1:$2')).toLocaleString(locale, {
      dateStyle: 'medium',
      timeStyle: 'short',
    })
  const grantLine = (g?: Grant) =>
    !g?.expires
      ? a.mine.noGrant
      : new Date(g.expires) > new Date()
        ? fill(a.mine.until, 'd', when(g.expires))
        : fill(a.mine.expiredAt, 'd', when(g.expires))

  async function refresh() {
    if (filter === 'server') await loadServer()
    else if (filter === 'approve') await loadPending()
    else if (filter === 'log') await loadLog()
    else if (filter === 'mine') await loadMine()
  }
  $effect(() => {
    void filter
    void connected
    untrack(() => void refresh())
  })

  // A davish:// link (lib/deeplink.svelte.ts) fills in the box of its tab
  // and reads it, as a pasted text; accepting it is still the person's call.
  $effect(() => {
    const link = pendingLink.link
    if (!link || pendingLink.serverID !== win.serverID) return
    // Account texts go to the Users app (openAccessLink routes them).
    const tab = link.tab
    if (tab === 'account' || tab === 'accountApprove') return
    untrack(() => {
      pendingLink.link = null
      filter = tab
      if (tab === 'mine') {
        inviteText = link.text
        void previewInvite()
      } else {
        requestText = link.text
        void readRequest()
      }
    })
  })

  // A login notice's Revoke button (lib/wm/intents openAccessRevoke): the
  // issuance log, and the confirmation for that certificate.
  $effect(() => {
    const serial = pendingRevoke.serial
    if (!serial || pendingRevoke.serverID !== win.serverID) return
    untrack(() => {
      pendingRevoke.serial = ''
      filter = 'log'
      void loadLog().then(() => {
        const e = log.find((x) => x.serial === serial && x.server === win.serverID)
        if (e) void askRevoke(e)
      })
    })
  })

  // Phone: the camera reads a code into the open text box.
  let scanning = $state<'request' | 'invite' | 'reply' | null>(null)
  function scanned(data: string) {
    if (scanning === 'request') {
      requestText = data
      void readRequest()
    } else if (scanning === 'invite') {
      inviteText = data
      void previewInvite()
    } else if (scanning === 'reply') replyText = data
    scanning = null
  }
</script>

{#snippet body()}
  <div class="pane">
    {#if filter === 'server'}
      <p class="intro">{a.intro}</p>
      {#if view}
        {@const st = view.status}
        {#if st.blocked.length}
          <section class="card warn">
            <h3><Icon name="warning" size={14} />{a.blocked.title}</h3>
            <ul>
              {#each st.blocked as b (b)}<li>
                  {a.blocked[b as keyof typeof a.blocked] ?? b}
                </li>{/each}
            </ul>
          </section>
        {:else if !st.ours}
          <button class="btn btn-primary" onclick={askSetup}>{a.setup}</button>
        {:else}
          <section class="card">
            <p class="ok"><Icon name="check" size={14} />{a.ready}</p>
            {#if !view.mine}<p class="note">
                {a.notMine} <button class="btn btn-sm" onclick={askSetup}>{a.setupAction}</button>
              </p>{/if}
            {#if Math.abs(st.skew) > 120}<p class="note">{fill(a.skew, 'n', st.skew)}</p>{/if}
            {#if st.badModes.length}
              <p class="note">{a.badModes}</p>
              <pre class="mono">{st.badModes.join('\n')}</pre>
            {/if}
          </section>

          <section class="card">
            <header class="row">
              <h3>{a.users}</h3>
              <button
                class="btn btn-sm"
                onclick={() => {
                  form.group = ''
                  formError = ''
                  adding = true
                }}>{a.addUser}</button
              >
            </header>
            {#if users.length === 0}
              <p class="muted">{a.noUsers}</p>
            {:else}
              <ul class="rows">
                {#each users.filter((u) => u.includes(query)) as u (u)}
                  <li class="line">
                    <span class="mono">{u}</span>
                    {#if groupOf(u)}<span class="chip mono">{groupOf(u)}</span>{/if}
                    <span class="acts">
                      <button class="btn btn-sm" onclick={() => (inviting = u)}>{a.invite}</button>
                      <button class="btn btn-sm" onclick={() => void askRemoveUser(u)}
                        >{a.removeAction}</button
                      >
                    </span>
                  </li>
                {/each}
              </ul>
            {/if}
            {#if kept}<p class="note">{fill(a.homeKept, 'h', kept)}</p>{/if}
          </section>

          <section class="card">
            <header class="row">
              <h3>{a.groups.title}</h3>
              <button class="btn btn-sm" onclick={() => openGroup('new')}>{a.groups.add}</button>
            </header>
            {#if groups.length === 0 && templates.length === 0}
              <p class="muted">{a.groups.none}</p>
            {:else}
              <ul class="rows">
                {#each groups as g (g.name)}
                  <li class="line">
                    <span class="grow"
                      ><span class="mono">{g.name}</span>
                      <small class="muted"
                        >{fill(
                          fill(a.groups.count, 'm', g.members.length),
                          'f',
                          g.folders.length,
                        )}</small
                      ></span
                    >
                    <span class="acts">
                      <button
                        class="btn btn-sm"
                        onclick={() => (groupInvite = { group: g.name, person: '', days: 3 })}
                        >{a.groups.invite}</button
                      >
                      <button class="btn btn-sm" onclick={() => addMember(g.name)}
                        >{a.groups.addMember}</button
                      >
                      <button class="btn btn-sm" onclick={() => openGroup('edit', g.name)}
                        >{a.groups.edit}</button
                      >
                      <button class="btn btn-sm" onclick={() => void askRemoveGroup(g.name)}
                        >{a.groups.remove}</button
                      >
                    </span>
                  </li>
                  {#each waitingIn(g.name) as m (m.fingerprint)}
                    <li class="line sub">
                      <span class="grow"
                        >{m.name || '—'} <small class="muted">{a.groups.waiting}</small></span
                      >
                      <button class="btn btn-sm" onclick={() => accountFor(g.name, m)}
                        >{a.groups.createFor}</button
                      >
                    </li>
                  {/each}
                {/each}
                {#each templates.filter((x) => !groups.some((g) => g.name === x.name)) as x (x.name)}
                  <li class="line">
                    <span class="grow"
                      ><span class="mono">{x.name}</span>
                      <small class="muted">{a.groups.notHere}</small></span
                    >
                    <span class="acts">
                      <button class="btn btn-sm" onclick={() => openGroup('apply', x.name)}
                        >{a.groups.apply}</button
                      >
                      {#if !Object.keys(x.servers).length}<button
                          class="btn btn-sm"
                          onclick={() => void forgetGroup(x.name)}>{a.groups.forget}</button
                        >{/if}
                    </span>
                  </li>
                {/each}
              </ul>
            {/if}
          </section>

          <section class="card">
            <h3>{a.logins}</h3>
            {#if logins.length === 0}
              <p class="muted">{a.noLogins}</p>
            {:else}
              <ul class="rows">
                {#each logins as l (l.time + l.serial)}
                  <li class="line">
                    <span>{when(l.time)}</span><span class="mono">{l.user}</span><span class="muted"
                      >{l.from}</span
                    >
                  </li>
                {/each}
              </ul>
            {/if}
          </section>

          <button class="btn danger-link" onclick={askRemoveSetup}>{a.removeSetup}</button>
        {/if}
      {/if}
    {:else if filter === 'approve'}
      {#if joinedNote}<p class="ok"><Icon name="check" size={14} />{joinedNote}</p>{/if}
      {#if joins.length}
        <section class="card">
          <h3>{a.groups.joins}</h3>
          <ul class="rows">
            {#each joins as p, i (p)}
              <li class="line">
                <span class="grow mono">{i + 1}. {p.slice(0, 48)}…</span>
                <button class="btn btn-sm" onclick={() => pick(p)}>{a.approve.read}</button>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      {#if results.length}
        <section class="card">
          <h3>{a.batch.done}</h3>
          <ul class="rows">
            {#each results as r (r.text)}
              <li class="line">
                <span class="grow"
                  ><strong>{r.who}</strong>
                  <small class="muted"
                    >{r.error ? r.error : r.sent ? a.batch.sent : a.batch.handOver}</small
                  ></span
                >
                {#if r.reply && !r.sent}
                  <button
                    class="btn btn-sm"
                    onclick={() =>
                      void show(a.approve.replyTitle, a.approve.replyHint, r.reply ?? '')}
                    >{a.batch.showReply}</button
                  >
                {/if}
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      {#if views.length}
        <section class="card">
          <header class="row">
            <h3>{a.pending}</h3>
            {#if picked.length}
              <button
                class="btn btn-sm btn-primary"
                disabled={busy}
                onclick={() => void approvePicked()}
                >{fill(a.batch.approve, 'n', picked.length)}</button
              >
            {/if}
          </header>
          <ul class="rows">
            {#each views as v (v.text)}
              <li class="line">
                <input
                  type="checkbox"
                  aria-label={fill(a.batch.pick, 'n', v.view.ask.name || '—')}
                  disabled={!pickable(v)}
                  checked={picked.includes(v.text)}
                  onchange={() => (picked = toggle(picked, v.text))}
                />
                <span class="grow"
                  ><span class="who"
                    ><strong>{v.view.ask.name || '—'}</strong>
                    {#if v.group}<span class="chip mono">{v.group}</span>{/if}
                    {#if !v.view.known}<span class="chip">{a.batch.unverified}</span>{/if}</span
                  >
                  <small class="muted"
                    >{v.view.serverName || a.approve.unknownServer} ·
                    <span class="mono">{v.view.ask.user}</span>{v.view.ask.reason
                      ? ' · ' + v.view.ask.reason
                      : ''}</small
                  >
                  {#if v.error}<small class="warnline">{v.error}</small>{/if}</span
                >
                <button class="btn btn-sm" onclick={() => pick(v.text)}>{a.approve.read}</button>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      <section class="card">
        <label class="field">
          <span>{a.approve.paste}</span>
          <textarea rows="4" bind:value={requestText} placeholder="DAVISH-ACCESS1:request…"
          ></textarea>
          <small class="muted">{a.approve.pasteHint}</small>
        </label>
        <div class="row">
          {#if isPhone}<button class="btn" onclick={() => (scanning = 'request')}
              >{a.approve.scan}</button
            >{/if}
          <button
            class="btn btn-primary"
            disabled={!requestText.trim()}
            onclick={() => void readRequest()}>{a.approve.read}</button
          >
        </div>
      </section>
      {#if join}
        <section class="card">
          <dl class="facts">
            <dt>{a.groups.invitedAs}</dt>
            <dd>
              {join.person}
              {#if !join.known}<span class="chip">{a.groups.unverified}</span>{/if}
            </dd>
            <dt>{a.approve.member}</dt>
            <dd>{join.join.name || '—'}</dd>
            <dt>{a.groups.group}</dt>
            <dd class="mono">{join.join.group}</dd>
            <dt>{a.approve.safety}</dt>
            <dd class="safety">{join.safety}</dd>
          </dl>
          {#if !join.known}
            <p class="note">{a.groups.compareJoin}</p>
            <button class="btn" onclick={() => void matchJoin()}
              >{fill(a.approve.pin, 'n', join.person)}</button
            >
          {:else}
            <button class="btn btn-primary" onclick={() => void approveJoin()}
              >{a.groups.approveJoin}</button
            >
          {/if}
        </section>
      {/if}
      {#if ask}
        <section class="card">
          <dl class="facts">
            <dt>{a.approve.member}</dt>
            <dd>
              {ask.ask.name || '—'}
              {#if ask.known}<span class="chip">{a.approve.known}</span>{/if}
            </dd>
            <dt>{a.approve.server}</dt>
            <dd>{ask.serverName || a.approve.unknownServer}</dd>
            <dt>{a.approve.account}</dt>
            <dd class="mono">{ask.ask.user}</dd>
            <dt>{a.approve.until}</dt>
            <dd>{when(ask.policy.ValidBefore)}</dd>
            {#if ask.ask.reason}<dt>{a.approve.reason}</dt>
              <dd>{ask.ask.reason}</dd>{/if}
            <dt>{a.approve.safety}</dt>
            <dd class="safety">{ask.safety}</dd>
          </dl>
          {#if !ask.known}
            <p class="note">{a.approve.compare}</p>
            <button class="btn" onclick={() => void pin()}
              >{fill(a.approve.pin, 'n', ask.ask.name || '—')}</button
            >
          {:else}
            <button
              class="btn btn-primary"
              disabled={busy || !ask.serverName}
              onclick={() => void approve()}>{a.approve.approve}</button
            >
          {/if}
        </section>
      {/if}
    {:else if filter === 'log'}
      <section class="card">
        {#if log.length === 0}
          <p class="muted">{a.log.empty}</p>
        {:else}
          <ul class="rows">
            {#each log.filter( (e) => (e.memberName + e.user + serverName(e.server)).includes(query) ) as e (e.serial)}
              <li class="line">
                <span class="grow">
                  <span
                    ><strong>{e.memberName || '—'}</strong> · {serverName(e.server)} ·
                    <span class="mono">{e.user}</span></span
                  >
                  <small class="muted"
                    >{when(e.time)} → {when(e.expires)}{e.reason ? ' · ' + e.reason : ''}</small
                  >
                </span>
                <span class="chip">{stateOf(e)}</span>
                {#if stateOf(e) === a.log.active}
                  <button class="btn btn-sm" onclick={() => void askRevoke(e)}
                    >{a.log.revoke}</button
                  >
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
      </section>
      <section class="card">
        <header class="row">
          <h3>{a.log.members}</h3>
          {#if members.length}
            <button class="btn btn-sm" onclick={() => (sharing = true)}>{a.share}</button>
          {/if}
        </header>
        {#if shareNote}<p class="ok"><Icon name="check" size={14} />{shareNote}</p>{/if}
        {#if members.length === 0}
          <p class="muted">{a.log.noMembers}</p>
        {:else}
          <ul class="rows">
            {#each members as m (m.fingerprint)}
              <li class="line">
                <span class="grow"
                  >{m.name || '—'} <small class="mono muted">{m.fingerprint}</small></span
                >
                <button class="btn btn-sm" onclick={() => void forget(m)}>{a.log.forget}</button>
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    {:else}
      <section class="card">
        <label class="field">
          <span>{a.mine.add}</span>
          <textarea rows="3" bind:value={inviteText} placeholder="DAVISH-ACCESS1:invite…"
          ></textarea>
          <small class="muted">{a.mine.addHint}</small>
        </label>
        <div class="row">
          {#if isPhone}<button class="btn" onclick={() => (scanning = 'invite')}
              >{a.approve.scan}</button
            >{/if}
          <button
            class="btn btn-primary"
            disabled={!inviteText.trim()}
            onclick={() => void previewInvite()}>{a.approve.read}</button
          >
        </div>
        {#if preview}
          <dl class="facts">
            <dt>{a.approve.server}</dt>
            <dd>
              {preview.invite.name}
              <small class="muted">{preview.invite.host}:{preview.invite.port}</small>
            </dd>
            <dt>{a.approve.account}</dt>
            <dd class="mono">{preview.invite.user}</dd>
            <dt>{a.mine.owner}</dt>
            <dd>{preview.invite.ownerName || '—'}</dd>
            <dt>{a.approve.safety}</dt>
            <dd class="safety">{preview.safety}</dd>
          </dl>
          <p class="note">{a.mine.compare}</p>
          <button class="btn btn-primary" onclick={() => void acceptInvite()}
            >{a.mine.accept}</button
          >
        {/if}
        {#if gpreview}
          <dl class="facts">
            <dt>{a.groups.group}</dt>
            <dd class="mono">{gpreview.invite.group}</dd>
            <dt>{a.mine.owner}</dt>
            <dd>{gpreview.invite.ownerName || '—'}</dd>
            <dt>{a.groups.invitedAs}</dt>
            <dd>{gpreview.invite.person}</dd>
            <dt>{a.approve.safety}</dt>
            <dd class="safety">{gpreview.safety}</dd>
          </dl>
          <p class="note">{a.groups.compareInvite}</p>
          <label class="field"
            ><span>{a.mine.yourName}</span><input
              class="input"
              bind:value={askForm.name}
              maxlength="64"
            /></label
          >
          <button class="btn btn-primary" onclick={() => void joinGroup()}
            >{a.groups.joinAction}</button
          >
        {/if}
      </section>
      {#if offers.length}
        <section class="card">
          <h3>{a.groups.offers}</h3>
          <ul class="rows">
            {#each offers as o (o.text)}
              <li class="line">
                <span class="grow"
                  ><strong>{o.view.invite.name}</strong>
                  <small class="muted mono"
                    >{o.view.invite.user}@{o.view.invite.host} · {o.view.invite.ownerName}</small
                  ></span
                >
                <span class="acts">
                  <button class="btn btn-sm" onclick={() => void takeOffer(o.text, true)}
                    >{a.groups.addOffer}</button
                  >
                  <button class="btn btn-sm" onclick={() => void takeOffer(o.text, false)}
                    >{a.groups.dropOffer}</button
                  >
                </span>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      <section class="card">
        {#if mine.length === 0}
          <p class="muted">{a.mine.none}</p>
        {:else}
          <ul class="rows">
            {#each mine as s (s.id)}
              <li class="line">
                <span class="grow"
                  ><strong>{s.name}</strong>
                  <small class="muted">{grantLine(grants[s.id])}</small></span
                >
                <span class="acts">
                  <button class="btn btn-sm" onclick={() => (asking = s.id)}>{a.mine.ask}</button>
                  <button class="btn btn-sm" onclick={() => (replyFor = s.id)}
                    >{a.mine.reply}</button
                  >
                </span>
              </li>
            {/each}
          </ul>
        {/if}
      </section>
      {#each shared as sh (sh.owner)}
        <section class="card">
          <h3>{a.sharedTitle} · {fill(a.sharedFrom, 'n', sh.list.ownerName || '—')}</h3>
          <ul class="rows">
            {#each sh.list.servers as e, i (e.host + e.port + i)}
              <li class="line">
                <span class="grow"
                  ><strong>{e.name}</strong>
                  <small class="muted mono">{e.user}@{e.host}:{e.port}</small></span
                >
                {#if addedShared.includes(sh.owner + i)}
                  <span class="chip">{a.added}</span>
                {:else}
                  <button class="btn btn-sm" onclick={() => void addShared(sh.owner, i)}
                    >{a.add}</button
                  >
                {/if}
              </li>
            {/each}
            {#each sh.list.commands as c, i (c.name + i)}
              <li class="line">
                <span class="grow"
                  ><strong>{c.name}</strong> <small class="muted mono">{c.command}</small></span
                >
                {#if addedShared.includes(sh.owner + 'c' + i)}
                  <span class="chip">{a.added}</span>
                {:else}
                  <button class="btn btn-sm" onclick={() => addCommand(c, sh.owner + 'c' + i)}
                    >{a.addCommand}</button
                  >
                {/if}
              </li>
            {/each}
          </ul>
        </section>
      {/each}
    {/if}
  </div>
{/snippet}

{#if embedded}
  <!-- Inside the Users app (ADR 0057 step 6): its shell holds the sections. -->
  <div class="embedded">
    {#if error}<p class="embedded-error" role="alert">{error}</p>{/if}
    {#if filter === 'server' && !connected}
      <Empty icon="server" title={a.offline} />
    {:else}
      {@render body()}
    {/if}
  </div>
{:else}
  <FilterShell
    group={srv?.name ?? ''}
    {filters}
    bind:filter
    sidebarLabel={a.sections}
    searchLabel={a.search}
    bind:query
    refreshing={loading}
    ready={filter !== 'server' || connected}
    footer=""
    {error}
    onrefresh={() => void refresh()}
  >
    {#snippet placeholder()}
      <Empty icon="server" title={a.offline} />
    {/snippet}
    {#snippet list()}
      {@render body()}
    {/snippet}
  </FilterShell>
{/if}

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
    {#if pending?.extra === 'dropIn' && view}
      <pre class="mono box">{view.plan.dropIn}</pre>
    {:else if pending?.extra === 'scan' && scan}
      <div class="box">
        {#if !scan.acl && pending.shares}<p class="warnline">{a.scanNoACL}</p>{/if}
        {#if scan.secrets.length || scan.homes.length || !scan.hidepid}
          <p><strong>{a.scanTitle}</strong></p>
          {#if scan.secrets.length}<p>{a.scanSecrets}</p>
            <pre class="mono">{scan.secrets.join('\n')}</pre>{/if}
          {#if scan.homes.length}<p>{a.scanHomes}</p>
            <pre class="mono">{scan.homes.join('\n')}</pre>{/if}
          {#if !scan.hidepid}<p>{a.scanHidepid}</p>{/if}
        {:else}
          <p>{a.scanClean}</p>
        {/if}
      </div>
    {:else if pending?.extra === 'change' && change}
      <div class="box">
        {#if change.added.length}<p><strong>{a.groups.added}</strong></p>
          <pre class="mono">{change.added.join('\n')}</pre>{/if}
        {#if change.dropped.length}<p><strong>{a.groups.dropped}</strong></p>
          <pre class="mono">{change.dropped.join('\n')}</pre>{/if}
        {#if change.members.length}<p><strong>{a.groups.affects}</strong></p>
          <pre class="mono">{change.members.join('\n')}</pre>{/if}
      </div>
    {:else if pending?.extra === 'groupRemoval' && groupRemoval}
      <div class="box">
        {#if groupRemoval.members.length}<p class="warnline">{a.groups.hasMembers}</p>
          <pre class="mono">{groupRemoval.members.join('\n')}</pre>{/if}
        {#if groupRemoval.folders.length}<p><strong>{a.removeWill}</strong></p>
          <pre class="mono">{groupRemoval.folders.join('\n')}</pre>{/if}
      </div>
    {:else if pending?.extra === 'removal' && removal}
      <div class="box">
        <p><strong>{a.removeWill}</strong></p>
        <ul>
          {#if removal.account}<li>{a.account}</li>{/if}
          {#each removal.folders as f (f)}<li class="mono">{f}</li>{/each}
          {#if removal.processes.length}<li>{a.processes}: {removal.processes.join(', ')}</li>{/if}
          {#if removal.home === 'plain'}<li>{a.homePlain}</li>{:else if removal.home === 'used'}<li>
              {a.homeUsed}
            </li>{/if}
        </ul>
      </div>
    {/if}
  {/snippet}
</ConfirmCommand>

<Dialog open={adding} title={a.addUser} width={460} onclose={() => (adding = false)}>
  <label class="field">
    <span>{a.name}</span>
    <span class="prefixed"
      ><span class="mono muted">davish-</span><input
        class="input"
        bind:value={form.name}
        placeholder="intern"
      /></span
    >
  </label>
  {#if groups.length}
    <label class="field">
      <span>{a.groups.group}</span>
      <select class="input" bind:value={form.group}>
        <option value="">{a.groups.noGroup}</option>
        {#each groups as g (g.name)}<option value={g.name}>{g.name}</option>{/each}
      </select>
    </label>
  {/if}
  <label class="field">
    <span>{a.folders}</span>
    <textarea rows="3" bind:value={form.folders} placeholder="/var/www/site"></textarea>
    <small class="muted">{a.foldersHint}</small>
  </label>
  <label class="check"><input type="checkbox" bind:checked={form.journal} /> {a.journal}</label>
  <label class="field">
    <span>{a.expires}</span>
    <input class="input" type="date" bind:value={form.expires} />
  </label>
  {#if formError}<p class="form-error" role="alert">{formError}</p>{/if}
  <div class="row end">
    <button class="btn btn-primary" disabled={!form.name.trim()} onclick={() => void reviewUser()}
      >{a.createAction}</button
    >
  </div>
</Dialog>

<Dialog
  open={groupForm !== null}
  title={groupForm?.mode === 'new' ? a.groups.add : (groupForm?.name ?? '')}
  width={460}
  onclose={() => (groupForm = null)}
>
  {#if groupForm}
    <label class="field">
      <span>{a.groups.name}</span>
      <span class="prefixed"
        ><span class="mono muted">davish-g-</span><input
          class="input"
          bind:value={groupForm.name}
          disabled={groupForm.mode !== 'new'}
          placeholder="intern"
        /></span
      >
    </label>
    <label class="field">
      <span>{a.folders}</span>
      <textarea rows="3" bind:value={groupForm.folders} placeholder="/var/www/site"></textarea>
      <small class="muted">{a.foldersHint}</small>
    </label>
    <label class="check"
      ><input type="checkbox" bind:checked={groupForm.journal} /> {a.journal}</label
    >
    <div class="row end">
      <button
        class="btn btn-primary"
        disabled={!groupForm.name.trim()}
        onclick={() => void reviewGroup()}
        >{groupForm.mode === 'edit' ? a.groups.changeAction : a.groups.setUpAction}</button
      >
    </div>
  {/if}
</Dialog>

<Dialog
  open={groupInvite !== null}
  title={a.groups.inviteTitle}
  width={420}
  onclose={() => (groupInvite = null)}
>
  {#if groupInvite}
    <label class="field">
      <span>{a.groups.person}</span>
      <input class="input" bind:value={groupInvite.person} maxlength="64" />
    </label>
    <label class="field">
      <span>{a.ownerName}</span>
      <input class="input" bind:value={ownerName} maxlength="64" />
    </label>
    <label class="field">
      <span>{a.groups.days}</span>
      <select class="input" bind:value={groupInvite.days}>
        {#each [1, 3, 7] as d (d)}<option value={d}>{fill(a.groups.daysN, 'n', d)}</option>{/each}
      </select>
    </label>
    <div class="row end">
      <button
        class="btn btn-primary"
        disabled={!groupInvite.person.trim()}
        onclick={() => void makeGroupInvite()}>{a.groups.invite}</button
      >
    </div>
  {/if}
</Dialog>

<Dialog
  open={inviting !== null}
  title={a.inviteTitle}
  width={420}
  onclose={() => (inviting = null)}
>
  <label class="field">
    <span>{a.ownerName}</span>
    <input class="input" bind:value={ownerName} />
  </label>
  <div class="row end">
    <button class="btn btn-primary" onclick={() => void makeInvite()}>{a.invite}</button>
  </div>
</Dialog>

<Dialog open={asking !== null} title={a.mine.ask} width={420} onclose={() => (asking = null)}>
  <label class="field">
    <span>{a.mine.duration}</span>
    <select class="input" bind:value={askForm.hours}>
      {#each [1, 2, 4, 8] as h (h)}<option value={h}>{fill(a.hours, 'n', h)}</option>{/each}
    </select>
  </label>
  <label class="field"
    ><span>{a.approve.reason}</span><input
      class="input"
      bind:value={askForm.reason}
      maxlength="200"
    /></label
  >
  <label class="field"
    ><span>{a.mine.yourName}</span><input
      class="input"
      bind:value={askForm.name}
      maxlength="64"
    /></label
  >
  <div class="row end">
    <button class="btn btn-primary" onclick={() => void makeAsk()}>{a.mine.ask}</button>
  </div>
</Dialog>

<Dialog open={replyFor !== null} title={a.mine.reply} width={460} onclose={() => (replyFor = null)}>
  <textarea rows="4" bind:value={replyText} placeholder="DAVISH-ACCESS1:reply…"></textarea>
  <div class="row end">
    {#if isPhone}<button class="btn" onclick={() => (scanning = 'reply')}>{a.approve.scan}</button
      >{/if}
    <button class="btn btn-primary" disabled={!replyText.trim()} onclick={() => void saveReply()}
      >{a.mine.save}</button
    >
  </div>
</Dialog>

<Dialog open={sharing} title={a.shareTitle} width={520} onclose={() => (sharing = false)}>
  <p class="muted">{a.shareHint}</p>
  <p><strong>{a.shareTo}</strong></p>
  {#each members as m (m.fingerprint)}
    <label class="check">
      <input
        type="checkbox"
        disabled={!m.account}
        checked={shareTo.includes(m.fingerprint)}
        onchange={() => (shareTo = toggle(shareTo, m.fingerprint))}
      />
      {m.name || m.fingerprint}
      {#if !m.account}<small class="muted">· {a.shareNoAccount}</small>{/if}
    </label>
  {/each}
  <p><strong>{a.shareServers}</strong></p>
  {#each mineServers as sv (sv.id)}
    <label class="check">
      <input
        type="checkbox"
        checked={shareServers.includes(sv.id)}
        onchange={() => (shareServers = toggle(shareServers, sv.id))}
      />
      {sv.name} <small class="muted mono">{sv.user}@{sv.host}</small>
    </label>
  {/each}
  {#if snippets.list.length}
    <p><strong>{a.shareCommands}</strong></p>
    {#each snippets.list as sn (sn.id)}
      <label class="check">
        <input
          type="checkbox"
          checked={shareCommands.includes(sn.id)}
          onchange={() => (shareCommands = toggle(shareCommands, sn.id))}
        />
        {sn.name}
      </label>
    {/each}
  {/if}
  <label class="field">
    <span>{a.ownerName}</span>
    <input class="input" bind:value={ownerName} />
  </label>
  <div class="row end">
    <button
      class="btn btn-primary"
      disabled={!shareTo.length || (!shareServers.length && !shareCommands.length)}
      onclick={() => void sendShare()}>{a.shareSend}</button
    >
  </div>
</Dialog>

<Dialog open={share !== null} title={share?.title ?? ''} width={440} onclose={() => (share = null)}>
  {#if share?.src}<img class="qr" src={share.src} alt={share.title} />{/if}
  {#if share?.note}<p class="ok"><Icon name="check" size={14} />{share.note}</p>{/if}
  <p class="muted">{share?.hint}</p>
  <textarea class="mono" rows="3" readonly value={share?.text ?? ''}></textarea>
  <div class="row end">
    {#if share?.mail}<button class="btn" onclick={() => openURL(share?.mail ?? '')}
        >{a.groups.email}</button
      >{/if}
    <button class="btn" onclick={() => void copyShare()}>{copied ? a.copied : a.copy}</button>
  </div>
</Dialog>

{#if import.meta.env.MODE === 'mobile' && scanning}
  {#await import('../../mobile/Scanner.svelte') then m}
    <m.default onresult={(d: string) => scanned(d)} onclose={() => (scanning = null)} />
  {/await}
{/if}

<style>
  .pane {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 12px;
    padding: 14px;
    overflow: auto;
  }
  .pane > .card,
  .pane > .intro {
    align-self: stretch;
  }
  .intro,
  .muted {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .card {
    border: 1px solid var(--divider);
    border-radius: var(--card-radius);
    padding: 12px;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    background: var(--card-bg);
  }
  .card > :global(*) {
    max-width: 100%;
  }
  .card > .rows,
  .card > .field,
  .card > .facts,
  .card > header,
  .card > pre {
    align-self: stretch;
  }
  .card.warn {
    border-color: var(--warn);
  }
  h3 {
    margin: 0;
    font-size: var(--text-md);
    display: flex;
    gap: 6px;
    align-items: center;
  }
  .row {
    display: flex;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
  }
  .row.end {
    justify-content: flex-end;
    margin-top: 8px;
  }
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .line {
    display: flex;
    gap: 8px;
    align-items: center;
    padding: 6px 0;
    border-top: 1px solid var(--divider-soft);
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .line.sub {
    padding-inline-start: 16px;
  }
  .line:first-child {
    border-top: none;
  }
  .grow {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    /* A request text has no space to break at; it must not run under the
       row's button. */
    overflow-wrap: anywhere;
  }
  .acts {
    margin-left: auto;
    display: flex;
    gap: 6px;
  }
  .ok {
    display: flex;
    gap: 6px;
    align-items: center;
    margin: 0;
  }
  .note,
  .form-error {
    margin: 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }
  .warnline {
    font-size: var(--text-sm);
    margin: 0;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: var(--text-xs);
  }
  pre {
    margin: 0;
    white-space: pre-wrap;
    word-break: break-all;
  }
  .box {
    margin-top: 8px;
    padding: 8px;
    border-radius: 8px;
    background: var(--content-bg);
    border: 1px solid var(--divider-soft);
    max-height: 220px;
    overflow: auto;
    font-size: var(--text-sm);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 8px;
  }
  textarea {
    width: 100%;
    box-sizing: border-box;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    resize: vertical;
  }
  .prefixed {
    display: flex;
    align-items: center;
    gap: 4px;
  }

  /* "davish-g-" stays on one line; the field takes the rest. */
  .prefixed > .mono {
    flex: none;
    white-space: nowrap;
  }

  .prefixed > .input {
    flex: 1;
    min-width: 0;
  }
  .check {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    font-size: var(--text-sm);
    margin-bottom: 8px;
  }
  .facts {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 4px 12px;
    margin: 0;
  }
  .facts dt {
    color: var(--fg-muted);
  }
  .facts dd {
    margin: 0;
  }
  .safety {
    font-family: var(--font-mono);
    font-size: var(--text-lg);
    letter-spacing: 0.08em;
  }
  .chip {
    font-size: var(--text-xxs);
    padding: 1px 6px;
    border-radius: 999px;
    border: 1px solid var(--divider);
  }
  .danger-link {
    align-self: flex-start;
    color: var(--danger);
  }
  .embedded {
    height: 100%;
    min-height: 0;
    overflow-y: auto;
  }
  .embedded-error {
    margin: 12px 16px 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }
  .qr {
    display: block;
    width: 260px;
    max-width: 100%;
    margin: 0 auto 8px;
    image-rendering: pixelated;
  }
</style>
