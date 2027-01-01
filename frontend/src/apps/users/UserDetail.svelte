<script lang="ts">
  // One account: what it is, and the rights form (ADR 0057 §2). Saving and
  // removing go through the app's confirmation, which shows the command.
  import type { ContainerAction, Grants, ServiceAction, User } from '../../lib/api/users'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import {
    ACTIONS,
    BOX_ACTIONS,
    applyRole,
    grantsProblem,
    noGrants,
    normal,
    sameGrants,
    unitOf,
  } from './model'

  interface Props {
    user: User
    /** What the account has now; null while it is read. */
    current: Grants | null
    /** Service units the server has, offered when adding one. */
    units: string[]
    /** Docker containers the server has, offered when adding one. */
    boxes: string[]
    busy: boolean
    onsave: (want: Grants) => void
    onremove: () => void
    oninvite: () => void
  }

  let { user, current, units, boxes, busy, onsave, onremove, oninvite }: Props = $props()
  const u = t.users

  let draft = $state<Grants>(noGrants())
  let folderPath = $state('')
  let unitTyped = $state('')
  let boxTyped = $state('')
  let problem = $state('')

  // A new account or a fresh read resets the form.
  $effect(() => {
    draft = structuredClone($state.snapshot(current) ?? noGrants())
    problem = ''
  })

  const changed = $derived(current !== null && !sameGrants(draft, current))

  function addFolder() {
    const p = folderPath.trim()
    if (!p) return
    draft.folders.push({ path: p, write: false })
    problem = grantsProblem(draft)
    if (problem) draft.folders.pop()
    else folderPath = ''
  }

  function addUnit() {
    const unit = unitOf(unitTyped)
    if (!unit) return
    draft.services.push({ unit, actions: ['restart'] })
    problem = grantsProblem(draft)
    if (problem) draft.services.pop()
    else unitTyped = ''
  }

  function addBox() {
    const name = boxTyped.trim()
    if (!name) return
    draft.containers.push({ name, actions: ['logs', 'restart'] })
    problem = grantsProblem(draft)
    if (problem) draft.containers.pop()
    else boxTyped = ''
  }

  function toggleBox(i: number, a: ContainerAction) {
    const c = draft.containers[i]
    if (!c) return
    c.actions = c.actions.includes(a) ? c.actions.filter((x) => x !== a) : [...c.actions, a]
  }

  function toggle(i: number, a: ServiceAction) {
    const s = draft.services[i]
    if (!s) return
    s.actions = s.actions.includes(a) ? s.actions.filter((x) => x !== a) : [...s.actions, a]
  }

  function save() {
    problem = grantsProblem(draft)
    if (!problem) onsave(normal($state.snapshot(draft)))
  }

  const facts = $derived<[string, string][]>([
    ['UID', String(user.uid)],
    [u.home, user.home],
    [u.shell, user.shell],
    [u.groups, user.groups.join(', ')],
    [u.keys, user.keys < 0 ? u.keysUnknown : u.keysCount(user.keys)],
    [u.password, user.locked ? u.locked : u.unlocked],
    [u.ends, user.expires || u.never],
  ])

  const switches = [
    { key: 'nginx', label: u.nginx, warn: '' },
    { key: 'cron', label: u.cron, warn: '' },
    { key: 'journal', label: u.journal, warn: u.journalWarn },
    { key: 'docker', label: u.docker, warn: u.dockerWarn },
    { key: 'sudo', label: u.sudo, warn: u.sudoWarn },
  ] as const
</script>

<div class="user-detail">
  <header>
    <h3>{user.name}</h3>
    {#if user.davish}<span class="chip">davish-users</span>{/if}
  </header>

  {#if user.login === 'no'}
    <p class="banner warn" role="status">{u.loginNo}</p>
  {:else if user.login === 'unknown'}
    <p class="banner" role="status">{u.loginUnknown}</p>
  {/if}
  {#if !user.davish}<p class="muted small">{u.notDavish}</p>{/if}

  <dl class="facts">
    {#each facts as [k, v] (k)}
      <dt>{k}</dt>
      <dd class:mono={k === u.home || k === u.shell}>{v}</dd>
    {/each}
  </dl>

  <section class="card">
    <h4>{u.rights}</h4>
    <p class="muted small">{u.rightsHint}</p>

    {#if current === null}
      <p class="muted">{u.loading}</p>
    {:else}
      <h5>{u.folders}</h5>
      {#each draft.folders as f, i (f.path)}
        <div class="line">
          <span class="mono grow" title={f.path}>{f.path}</span>
          <div class="segmented" role="radiogroup" aria-label={f.path}>
            <button role="radio" aria-checked={!f.write} onclick={() => (f.write = false)}
              >{u.read}</button
            >
            <button role="radio" aria-checked={f.write} onclick={() => (f.write = true)}
              >{u.write}</button
            >
          </div>
          <button
            class="tool"
            aria-label={u.removeRow}
            title={u.removeRow}
            onclick={() => draft.folders.splice(i, 1)}
          >
            <Icon name="close" size={14} />
          </button>
        </div>
      {/each}
      <form class="line" onsubmit={(e) => (e.preventDefault(), addFolder())}>
        <input
          class="input mono grow"
          bind:value={folderPath}
          placeholder={u.folderPlaceholder}
          aria-label={u.folderAdd}
          spellcheck="false"
          autocapitalize="off"
        />
        <button class="btn btn-sm" disabled={!folderPath.trim()}>{u.folderAdd}</button>
      </form>
      <p class="muted small">{u.foldersHint}</p>

      <h5>{u.services}</h5>
      {#each draft.services as s, i (s.unit)}
        <div class="svc">
          <div class="line">
            <span class="mono name" title={s.unit}>{s.unit}</span>
            <button
              class="tool"
              aria-label={u.removeRow}
              title={u.removeRow}
              onclick={() => draft.services.splice(i, 1)}
            >
              <Icon name="close" size={14} />
            </button>
          </div>
          <div class="acts">
            {#each ACTIONS as a (a)}
              <label class="check-inline"
                ><input
                  type="checkbox"
                  checked={s.actions.includes(a)}
                  onchange={() => toggle(i, a)}
                />{u.actions[a]}</label
              >
            {/each}
          </div>
        </div>
      {/each}
      <form class="line" onsubmit={(e) => (e.preventDefault(), addUnit())}>
        <input
          class="input mono grow"
          bind:value={unitTyped}
          placeholder={u.servicePlaceholder}
          aria-label={u.services}
          list="users-units"
          spellcheck="false"
          autocapitalize="off"
        />
        <datalist id="users-units">
          {#each units as n (n)}<option value={n}></option>{/each}
        </datalist>
        <button class="btn btn-sm" disabled={!unitTyped.trim()}>{u.serviceAdd}</button>
      </form>

      <h5>{u.boxes}</h5>
      {#each draft.containers as c, i (c.name)}
        <div class="svc">
          <div class="line">
            <span class="mono name" title={c.name}>{c.name}</span>
            <button
              class="tool"
              aria-label={u.removeRow}
              title={u.removeRow}
              onclick={() => draft.containers.splice(i, 1)}
            >
              <Icon name="close" size={14} />
            </button>
          </div>
          <div class="acts">
            {#each BOX_ACTIONS as a (a)}
              <label class="check-inline"
                ><input
                  type="checkbox"
                  checked={c.actions.includes(a)}
                  onchange={() => toggleBox(i, a)}
                />{u.boxActions[a]}</label
              >
            {/each}
          </div>
        </div>
      {/each}
      <form class="line" onsubmit={(e) => (e.preventDefault(), addBox())}>
        <input
          class="input mono grow"
          bind:value={boxTyped}
          placeholder={u.boxPlaceholder}
          aria-label={u.boxes}
          list="users-boxes"
          spellcheck="false"
          autocapitalize="off"
        />
        <datalist id="users-boxes">
          {#each boxes as n (n)}<option value={n}></option>{/each}
        </datalist>
        <button class="btn btn-sm" disabled={!boxTyped.trim()}>{u.boxAdd}</button>
      </form>
      <p class="muted small">{u.boxesHint}</p>

      <div class="line roles">
        <span class="muted small grow">{u.roles}</span>
        <button class="btn btn-sm" onclick={() => (draft = applyRole(draft, 'view'))}
          >{u.roleView}</button
        >
        <button class="btn btn-sm" onclick={() => (draft = applyRole(draft, 'ops'))}
          >{u.roleOps}</button
        >
      </div>

      <div class="switches">
        {#each switches as sw (sw.key)}
          <label class="toggle">
            <span class="txt"
              >{sw.label}{#if sw.warn}<small class="warnline">{sw.warn}</small>{/if}</span
            >
            <input type="checkbox" class="switch" bind:checked={draft[sw.key]} />
          </label>
        {/each}
      </div>

      {#if problem}<p class="error" role="alert">{problem}</p>{/if}
      <div class="row end">
        <button
          class="btn"
          disabled={!changed || busy}
          onclick={() => {
            draft = structuredClone($state.snapshot(current) ?? noGrants())
            problem = ''
          }}>{u.revert}</button
        >
        <button class="btn btn-primary" disabled={!changed || busy} onclick={save}>{u.save}</button>
      </div>
    {/if}
  </section>

  <div class="row">
    <button class="btn btn-sm" disabled={busy} onclick={oninvite}>{u.invite.action}</button>
    <button class="btn btn-sm danger" disabled={busy} onclick={onremove}>{u.removeAccount}</button>
  </div>
</div>

<style>
  .user-detail {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
    overflow-y: auto;
    min-height: 0;
    height: 100%;
    box-sizing: border-box;
  }
  .user-detail > :global(*) {
    flex-shrink: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  h3 {
    margin: 0;
    font-size: var(--text-lg);
  }
  h4 {
    margin: 0;
    font-size: var(--text-md);
  }
  h5 {
    margin: 8px 0 0;
    font-size: var(--text-sm);
    color: var(--fg-muted);
    font-weight: 600;
  }
  .chip {
    font-size: var(--text-xxs);
    padding: 1px 6px;
    border-radius: 999px;
    border: 1px solid var(--divider);
    color: var(--fg-muted);
  }
  .banner {
    margin: 0;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-sm);
  }
  .banner.warn {
    color: var(--danger);
  }
  .facts {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 4px 12px;
    margin: 0;
    font-size: var(--text-sm);
  }
  .facts dt {
    color: var(--fg-muted);
  }
  .facts dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .card {
    border: 1px solid var(--divider);
    border-radius: var(--card-radius);
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    background: var(--card-bg);
  }
  .line {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .grow {
    flex: 1 1 12em;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .segmented {
    display: flex;
    padding: 2px;
    border-radius: 8px;
    background: var(--fill-soft);
  }
  .segmented button {
    padding: 3px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .segmented button[aria-checked='true'] {
    background: var(--chart-surface);
    color: var(--fg);
    font-weight: 600;
    box-shadow: var(--switch-knob-shadow);
  }
  .svc {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .acts {
    display: flex;
    gap: 14px;
    flex-wrap: wrap;
  }
  .check-inline {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--text-xs);
  }
  .tool {
    flex-shrink: 0;
    display: flex;
    padding: 6px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--fg-muted);
  }
  .tool:hover {
    background: var(--fill-soft);
  }
  .switches {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 8px;
  }
  .toggle {
    display: flex;
    gap: 12px;
    align-items: center;
    justify-content: space-between;
    font-size: var(--text-sm);
  }
  .toggle .txt {
    min-width: 0;
  }
  .toggle .switch {
    flex-shrink: 0;
  }
  /* A phone: rows a thumb can hit, as iOS Settings has them. */
  :global(:root[data-phone]) .toggle {
    min-height: 44px;
  }
  :global(:root[data-phone]) .check-inline {
    min-height: 40px;
    gap: 8px;
    font-size: var(--text-sm);
  }
  :global(:root[data-phone]) .check-inline input {
    width: 22px;
    height: 22px;
  }
  .warnline {
    display: block;
    color: var(--warn);
    font-size: var(--text-xs);
  }
  .muted {
    color: var(--fg-muted);
    margin: 0;
  }
  .small {
    font-size: var(--text-xs);
  }
  .error {
    color: var(--danger);
    font-size: var(--text-sm);
    margin: 0;
  }
  .row {
    display: flex;
    gap: 8px;
  }
  .end {
    justify-content: flex-end;
  }
  .danger {
    align-self: flex-start;
    color: var(--danger);
  }
</style>
