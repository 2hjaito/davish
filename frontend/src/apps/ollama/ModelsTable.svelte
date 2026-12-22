<script lang="ts">
  import { toUserError } from '../../lib/api/errors'
  import type { OllamaModel, PullProgress } from '../../lib/api/ollama'
  import { formatBytes } from '../../lib/format'
  import { locale, t } from '../../lib/i18n'
  import { brandIcons } from '../../lib/ui/brandIcons'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import { backend } from './backend'
  import { age, instanceKey, needsConfirm, pullPercent, type ShownInstance } from './ollama'
  import { onInstanceChange } from './watch.svelte'

  interface Props {
    serverID: string
    instance: ShownInstance
  }

  let { serverID, instance }: Props = $props()
  const ctx = getWindowContext()
  const o = t.ollama
  const mark = brandIcons.ollama

  let models = $state.raw<OllamaModel[] | null>(null)
  let error = $state('')
  let flash = $state('')
  let sort = $state<'name' | 'size' | 'modified'>('name')
  /** This instance's pulls, running or failed, by key. */
  let pulls = $state.raw<Record<string, PullProgress>>({})

  let pullOpen = $state(false)
  let pullName = $state('')
  let pullError = $state('')
  let confirm = $state.raw<{ kind: 'update' | 'delete'; model: string; command: string } | null>(
    null,
  )
  let busy = $state(false)

  const without = (all: Record<string, PullProgress>, key: string) =>
    Object.fromEntries(Object.entries(all).filter(([k]) => k !== key))

  const mine = (p: PullProgress) =>
    p.serverID === serverID && p.host === instance.host && p.port === instance.port

  const sorted = $derived.by(() => {
    const list = [...(models ?? [])]
    if (sort === 'size') list.sort((a, b) => b.size - a.size)
    else if (sort === 'modified') list.sort((a, b) => b.modified.localeCompare(a.modified))
    else list.sort((a, b) => a.name.localeCompare(b.name))
    return list
  })
  const total = $derived((models ?? []).reduce((n, m) => n + m.size, 0))
  const pullRows = $derived(Object.values(pulls).sort((a, b) => a.model.localeCompare(b.model)))
  let now = $state(Date.now())

  async function load(quiet = false) {
    const at = instance
    const key = instanceKey(at)
    try {
      const list = await backend.models(serverID, at.host, at.port)
      if (key !== instanceKey(instance)) return
      models = list
      error = ''
      now = Date.now()
    } catch (e) {
      if (key !== instanceKey(instance)) return
      if (!quiet || models === null) error = toUserError(e).message
    }
  }

  async function loadPulls() {
    const running = await backend.pulls(serverID)
    pulls = Object.fromEntries(running.filter(mine).map((p) => [p.key, p]))
  }

  // Another instance starts from scratch; the same one found again does not.
  onInstanceChange(
    () => instance,
    () => {
      models = null
      error = ''
      flash = ''
      pulls = {}
      void load()
      void loadPulls()
    },
  )

  // Pull progress, from whichever window started it.
  $effect(() =>
    backend.onPull((p) => {
      if (!mine(p)) return
      if (!p.done || p.error) {
        pulls = { ...pulls, [p.key]: p }
        return
      }
      pulls = without(pulls, p.key)
      if (!p.canceled) {
        flash = o.pulled(p.model)
        void load(true)
      }
    }),
  )

  // What is in memory changes on its own; look again while the window is in front.
  $effect(() => {
    const timer = setInterval(() => {
      if (ctx.focused) void load(true)
    }, 10_000)
    return () => clearInterval(timer)
  })

  function openPull() {
    pullName = ''
    pullError = ''
    pullOpen = true
  }

  async function submitPull() {
    const name = pullName.trim()
    if (!name) return
    pullError = ''
    if (needsConfirm(models, name)) {
      try {
        confirm = {
          kind: 'update',
          model: name,
          command: await backend.pullLine(instance.host, instance.port, name),
        }
        pullOpen = false
      } catch (e) {
        pullError = toUserError(e).message
      }
      return
    }
    if (await startPull(name)) pullOpen = false
  }

  async function startPull(name: string): Promise<boolean> {
    try {
      const p = await backend.pull(serverID, instance.host, instance.port, name)
      pulls = { ...pulls, [p.key]: p }
      flash = ''
      return true
    } catch (e) {
      const msg = toUserError(e).message
      if (pullOpen) pullError = msg
      else flash = msg
      return false
    }
  }

  function dismiss(key: string) {
    pulls = without(pulls, key)
  }

  async function askUpdate(m: OllamaModel) {
    try {
      confirm = {
        kind: 'update',
        model: m.name,
        command: await backend.pullLine(instance.host, instance.port, m.name),
      }
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  async function askDelete(m: OllamaModel) {
    try {
      confirm = {
        kind: 'delete',
        model: m.name,
        command: await backend.deleteLine(instance.host, instance.port, m.name),
      }
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  async function confirmed() {
    const c = confirm
    if (!c) return
    busy = true
    try {
      if (c.kind === 'update') {
        await startPull(c.model)
      } else {
        await backend.delete(serverID, instance.host, instance.port, c.model)
        flash = o.deleted(c.model)
        void load(true)
      }
    } catch (e) {
      flash = toUserError(e).message
    } finally {
      busy = false
      confirm = null
    }
  }

  const errText = (e: NonNullable<PullProgress['error']>) => {
    const known = t.errors[e.code as keyof typeof t.errors]
    return known ? `${known} ${e.message}` : e.message
  }
</script>

<div class="models">
  <div class="bar">
    <span class="count">
      {#if models}{o.count(models.length, formatBytes(total))}{/if}
    </span>
    {#if flash}<span class="flash" role="status">{flash}</span>{/if}
    <button class="btn btn-primary" onclick={openPull}>
      <Icon name="download" size={13} strokeWidth={2.2} />
      {o.pull}
    </button>
  </div>

  {#each pullRows as p (p.key)}
    {@const pct = pullPercent(p)}
    <div class="pull" class:failed={!!p.error}>
      <Icon name="download" size={14} />
      <strong class="pname">{p.model}</strong>
      {#if p.error}
        <span class="perror">{errText(p.error)}</span>
        <button class="btn" onclick={() => void startPull(p.model)}>{o.pullAgain}</button>
        <button
          class="icon-btn"
          aria-label={o.dismiss}
          title={o.dismiss}
          onclick={() => dismiss(p.key)}
        >
          <Icon name="close" size={12} strokeWidth={2.2} />
        </button>
      {:else}
        <span class="status">{p.status === 'starting' ? o.starting : p.status}</span>
        <div
          class="meter"
          class:busy={pct === null}
          role="progressbar"
          aria-label={p.model}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={pct ?? undefined}
        >
          <span style:width={pct === null ? undefined : `${pct}%`}></span>
        </div>
        <span class="bytes">
          {#if p.total > 0}{formatBytes(p.completed)} / {formatBytes(p.total)}{/if}
        </span>
        <button
          class="icon-btn"
          aria-label={o.cancelPull}
          title={o.cancelPull}
          onclick={() => void backend.cancelPull(p.key)}
        >
          <Icon name="close" size={12} strokeWidth={2.2} />
        </button>
      {/if}
    </div>
  {/each}

  {#if models === null}
    <Empty icon={error ? 'warning' : mark} title={error || o.loading} />
  {:else if models.length === 0 && pullRows.length === 0}
    <div class="empty">
      <Empty icon={mark} title={o.noModels} hint={o.noModelsHint} />
      <button class="btn btn-primary" onclick={openPull}>{o.pull}</button>
    </div>
  {:else}
    <div class="scroll">
      <table class="table">
        <thead>
          <tr>
            <th>
              <button class="sort" class:on={sort === 'name'} onclick={() => (sort = 'name')}>
                {o.cols.name}
              </button>
            </th>
            <th class="num">
              <button class="sort" class:on={sort === 'size'} onclick={() => (sort = 'size')}>
                {o.cols.size}
              </button>
            </th>
            <th>{o.cols.params}</th>
            <th>{o.cols.quant}</th>
            <th>
              <button
                class="sort"
                class:on={sort === 'modified'}
                onclick={() => (sort = 'modified')}
              >
                {o.cols.modified}
              </button>
            </th>
            <th>{o.cols.loaded}</th>
            <th class="actions"><span class="sr-only">{o.update} / {o.delete}</span></th>
          </tr>
        </thead>
        <tbody>
          {#each sorted as m (m.name)}
            <tr>
              <td class="name" title={m.family}>{m.name}</td>
              <td class="num">{formatBytes(m.size)}</td>
              <td>{m.params}</td>
              <td class="mono">{m.quant}</td>
              <td title={m.modified}>{age(m.modified, now, locale)}</td>
              <td>
                {#if m.loaded}
                  <span class="loaded"><span class="dot"></span>{formatBytes(m.vram)}</span>
                {/if}
              </td>
              <td class="actions">
                <div class="row-actions">
                  <button
                    class="icon-btn"
                    aria-label="{o.update} {m.name}"
                    title={o.update}
                    onclick={() => void askUpdate(m)}
                  >
                    <Icon name="refresh" size={13} />
                  </button>
                  <button
                    class="icon-btn danger"
                    aria-label="{o.delete} {m.name}"
                    title={o.delete}
                    onclick={() => void askDelete(m)}
                  >
                    <Icon name="trash" size={13} />
                  </button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

<Dialog open={pullOpen} title={o.pullTitle} width={440} onclose={() => (pullOpen = false)}>
  <form
    class="form"
    onsubmit={(e) => {
      e.preventDefault()
      void submitPull()
    }}
  >
    <label class="field">
      <span>{o.pullName}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        class="input mono"
        bind:value={pullName}
        placeholder="llama3.2:3b"
        spellcheck="false"
        autocomplete="off"
        autofocus
      />
    </label>
    <small>{o.pullHint}</small>
    {#if pullError}<p class="error" role="alert">{pullError}</p>{/if}
    <button type="submit" hidden aria-hidden="true" tabindex="-1"></button>
  </form>
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (pullOpen = false)}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-primary"
      disabled={!pullName.trim()}
      onclick={() => void submitPull()}>{o.pullButton}</button
    >
  {/snippet}
</Dialog>

<ConfirmCommand
  command={confirm?.command ?? null}
  title={confirm
    ? confirm.kind === 'update'
      ? o.updateTitle(confirm.model)
      : o.deleteTitle(confirm.model)
    : ''}
  body={confirm?.kind === 'update' ? o.updateBody : o.deleteBody}
  action={confirm?.kind === 'update' ? o.update : o.delete}
  tone={confirm?.kind === 'update' ? 'primary' : 'danger'}
  {busy}
  onclose={() => (confirm = null)}
  onconfirm={() => void confirmed()}
/>

<style>
  .models {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .bar {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 14px 6px;
  }

  .count {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }

  .flash {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .bar .btn {
    margin-inline-start: auto;
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .pull {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 4px 14px;
    padding: 8px 12px;
    border-radius: 10px;
    background: var(--fill-soft);
    font-size: var(--text-sm);
  }

  .pull.failed {
    box-shadow: inset 3px 0 0 var(--danger);
  }

  .pname {
    font-weight: 600;
    white-space: nowrap;
  }

  .status {
    width: 150px;
    flex-shrink: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
  }

  .perror {
    flex: 1;
    min-width: 0;
    color: var(--danger);
  }

  .meter {
    flex: 1;
    min-width: 80px;
    height: 6px;
    border-radius: 3px;
    background: var(--fill-track);
    overflow: hidden;
  }

  .meter span {
    display: block;
    height: 100%;
    background: var(--accent);
    transition: width var(--dur-slow) var(--ease-out);
  }

  .meter.busy span {
    width: 30%;
    animation: slide 1.2s ease-in-out infinite;
  }

  @keyframes slide {
    from {
      translate: -100% 0;
    }
    to {
      translate: 340% 0;
    }
  }

  .bytes {
    min-width: 130px;
    text-align: end;
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  .icon-btn {
    display: flex;
    border: 0;
    background: none;
    padding: 5px;
    border-radius: var(--control-radius);
    color: var(--fg-muted);
  }

  .icon-btn:hover {
    background: var(--row-hover);
    color: var(--fg);
  }

  .icon-btn.danger:hover {
    color: var(--danger);
  }

  .empty {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding-bottom: 40px;
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow: auto;
    /* The space above the table is a margin, not padding: padding leaves a
       strip above the sticky header where scrolled rows show. */
    margin-top: 4px;
    padding: 0 10px 10px;
  }

  .table {
    width: 100%;
    border-collapse: separate;
    border-spacing: 0;
    font-size: var(--text-sm);
  }

  th {
    position: sticky;
    top: 0;
    z-index: 1;
    padding: 7px 8px;
    text-align: start;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-label);
    /* --content-bg is 90% opaque: two layers keep the rows scrolling under the
       header from showing through (as in Docker and Database). */
    background:
      linear-gradient(var(--content-bg), var(--content-bg)),
      linear-gradient(var(--content-bg), var(--content-bg));
    border-bottom: 1px solid var(--divider);
    white-space: nowrap;
  }

  td {
    padding: 0 8px;
    height: 38px;
    border-bottom: 1px solid var(--divider-soft);
    white-space: nowrap;
  }

  tbody tr:hover {
    background: var(--fill-soft);
  }

  .num {
    text-align: end;
    font-variant-numeric: tabular-nums;
  }

  td.name {
    font-weight: 500;
    max-width: 280px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .sort {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
  }

  .sort.on {
    color: var(--fg);
    text-decoration: underline;
    text-underline-offset: 3px;
  }

  .loaded {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--fg-muted);
  }

  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }

  td.actions,
  th.actions {
    width: 1%;
    text-align: end;
  }

  td.actions {
    padding-inline-end: 4px;
  }

  .row-actions {
    display: flex;
    justify-content: flex-end;
    gap: 2px;
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }

  .form {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  small {
    color: var(--fg-subtle);
  }

  .error {
    margin: 0;
    color: var(--danger);
  }

  .spacer {
    flex: 1;
  }
</style>
