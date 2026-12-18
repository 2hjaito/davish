<script lang="ts">
  import { untrack } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import type { Entry } from '../../lib/api/files'
  import {
    type Accounts,
    filesAccounts,
    filesPerm,
    filesPlanPerm,
    KEEP_MODE,
    type PermPlan,
    type PermRequest,
  } from '../../lib/api/perm'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import NeedsRoot from '../../lib/ui/NeedsRoot.svelte'
  import { common, formatOctal, parseOctal, symbolic, toggle, WHAT, WHO, bit } from './perm'

  interface Props {
    serverID: string
    /** What to change, links left out; the dialog is closed while null. */
    entries: Entry[] | null
    /** How many links the selection held, which are left alone. */
    links: number
    /** changed is true once the server applied it. */
    onclose: (changed: boolean) => void
  }

  let { serverID, entries, links, onclose }: Props = $props()

  let accounts = $state.raw<Accounts | null>(null)
  let noAccounts = $state(false)
  let mode = $state(0)
  let modeText = $state('')
  /** The mode is sent only once the user changed it. */
  let modeTouched = $state(false)
  let owner = $state('')
  let group = $state('')
  let plan = $state.raw<PermPlan | null>(null)
  let error = $state('')
  let sudo = $state('')
  let busy = $state(false)

  const g = t.files.perm

  // A new selection starts from the mode the items share, or the first's.
  $effect(() => {
    const es = entries
    plan = null
    error = ''
    sudo = ''
    owner = ''
    group = ''
    modeTouched = false
    if (!es || es.length === 0) return
    mode = (common(es.map((e) => e.perm & 0o777)) ?? es[0]?.perm ?? 0) & 0o777
    modeText = formatOctal(mode)
    // Read once; loading them must not reset what the user set.
    untrack(() => {
      if (!accounts && !noAccounts)
        filesAccounts(serverID).then(
          (a) => (accounts = a),
          () => (noAccounts = true),
        )
    })
  })

  const request = $derived<PermRequest | null>(
    entries && entries.length > 0
      ? {
          paths: entries.map((e) => e.path),
          mode: modeTouched ? mode : KEEP_MODE,
          owner,
          group,
        }
      : null,
  )
  const nothing = $derived(!!request && request.mode === KEEP_MODE && !owner && !group)

  // The exact command for what is set now, from Go, before anything runs.
  $effect(() => {
    const req = request
    plan = null
    error = ''
    sudo = ''
    if (!req || nothing) return
    const timer = setTimeout(() => {
      filesPlanPerm(serverID, req).then(
        (p) => {
          if (request === req) plan = p
        },
        (e: unknown) => {
          if (request === req) error = toUserError(e).message
        },
      )
    }, 150)
    return () => clearTimeout(timer)
  })

  function setBit(who: (typeof WHO)[number], what: (typeof WHAT)[number], on: boolean) {
    mode = toggle(mode, who, what, on)
    modeText = formatOctal(mode)
    modeTouched = true
  }

  function typed(text: string) {
    modeText = text
    const m = parseOctal(text)
    if (m === null) return
    mode = m
    modeTouched = true
  }

  const name = (list: Accounts['users'] | undefined, id: number) =>
    list?.find((a) => a.id === id)?.name ?? String(id)
  const currentOwner = $derived(entries ? common(entries.map((e) => e.uid)) : null)
  const currentGroup = $derived(entries ? common(entries.map((e) => e.gid)) : null)

  async function apply() {
    const req = request
    const p = plan
    if (!req || !p || busy) return
    busy = true
    error = ''
    try {
      await filesPerm(serverID, req, p)
      onclose(true)
    } catch (e) {
      const ue = toUserError(e)
      error = ue.message
      if (ue.code === 'FS_PERMISSION_DENIED') sudo = p.sudo
      // Something changed since: show what would run now.
      if (ue.code === 'FS_STALE')
        filesPlanPerm(serverID, req).then(
          (np) => (plan = np),
          () => {},
        )
    } finally {
      busy = false
    }
  }
</script>

<Dialog
  open={entries !== null}
  title={!entries
    ? ''
    : entries.length === 1
      ? g.title(entries[0]?.name ?? '')
      : g.manyTitle(entries.length)}
  width={500}
  onclose={() => onclose(false)}
>
  {#if entries}
    <ul class="items">
      {#each entries as e (e.path)}
        <li>
          <span class="name">{e.name}</span>
          <code>{symbolic(e.perm)}</code>
          <span class="who">{name(accounts?.users, e.uid)}:{name(accounts?.groups, e.gid)}</span>
        </li>
      {/each}
    </ul>
    {#if links > 0}<p class="muted small">{g.linksLeft(links)}</p>{/if}

    <div class="grid" role="group" aria-label={g.mode}>
      <span></span>
      {#each WHAT as what (what)}<span class="head">{g[what]}</span>{/each}
      {#each WHO as who (who)}
        <span class="head row">{g[who]}</span>
        {#each WHAT as what (what)}
          <input
            type="checkbox"
            aria-label="{g[who]} · {g[what]}"
            checked={(mode & bit(who, what)) !== 0}
            onchange={(ev) => setBit(who, what, ev.currentTarget.checked)}
          />
        {/each}
      {/each}
    </div>

    <div class="row">
      <label class="field octal">
        <span>{g.mode}</span>
        <input
          class="input mono"
          type="text"
          inputmode="numeric"
          maxlength="3"
          value={modeText}
          oninput={(ev) => typed(ev.currentTarget.value)}
          spellcheck="false"
        />
      </label>
      <label class="field">
        <span>{g.owner}</span>
        <select class="input" bind:value={owner} disabled={!accounts}>
          <option value="">
            {g.keep(currentOwner === null ? '…' : name(accounts?.users, currentOwner))}
          </option>
          {#each accounts?.users ?? [] as a (a.name)}<option value={a.name}>{a.name}</option>{/each}
        </select>
      </label>
      <label class="field">
        <span>{g.group}</span>
        <select class="input" bind:value={group} disabled={!accounts}>
          <option value="">
            {g.keep(currentGroup === null ? '…' : name(accounts?.groups, currentGroup))}
          </option>
          {#each accounts?.groups ?? [] as a (a.name)}<option value={a.name}>{a.name}</option
            >{/each}
        </select>
      </label>
    </div>
    {#if noAccounts}<p class="muted small">{g.noAccounts}</p>{/if}
    <p class="muted small">{g.notInside}</p>

    {#if plan?.ssh}<p class="warn" role="alert">{g.ssh}</p>{/if}
    {#if nothing}
      <p class="muted">{g.nothing}</p>
    {:else if plan}
      <pre class="command">{plan.command}</pre>
    {:else if !error}
      <p class="muted">{t.files.loadingPlan}</p>
    {/if}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if sudo}<NeedsRoot {serverID} command={sudo} onopen={() => onclose(false)} />{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => onclose(false)}>{t.files.cancel}</button>
    <button
      type="button"
      class="btn btn-primary"
      disabled={!plan || busy || nothing || sudo !== ''}
      onclick={() => void apply()}
    >
      {busy ? g.applying : g.apply}
    </button>
  {/snippet}
</Dialog>

<style>
  p {
    margin: 0 0 10px;
    line-height: 1.45;
  }

  .muted {
    color: var(--fg-muted);
  }

  .small {
    font-size: var(--text-sm);
  }

  .error,
  .warn {
    color: var(--danger);
  }

  .warn {
    font-weight: 600;
  }

  .items {
    margin: 0 0 10px;
    padding: 4px 0;
    max-height: 140px;
    overflow-y: auto;
    list-style: none;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .items li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 3px 10px;
    min-width: 0;
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .items code,
  .who {
    flex-shrink: 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .items code {
    font-family: var(--font-mono);
  }

  .grid {
    display: grid;
    grid-template-columns: auto repeat(3, 64px);
    align-items: center;
    justify-items: center;
    gap: 6px 0;
    margin: 0 0 12px;
  }

  .head {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-muted);
  }

  .head.row {
    justify-self: start;
    padding-right: 14px;
  }

  .row {
    display: grid;
    grid-template-columns: 72px 1fr 1fr;
    gap: 10px;
    margin-bottom: 8px;
  }

  .command {
    margin: 0 0 10px;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    word-break: break-all;
    -webkit-user-select: text;
    user-select: text;
  }

  .spacer {
    flex: 1;
  }
</style>
