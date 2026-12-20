<script lang="ts">
  import { toUserError } from '../../lib/api/errors'
  import type { Entry } from '../../lib/api/files'
  import { filesMove, filesPlanMove, type MovePlan } from '../../lib/api/move'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { parentPath } from './listing'

  interface Props {
    serverID: string
    /** What to move, all in one folder; the dialog is closed while null. */
    entries: Entry[] | null
    /** The folder to offer first, such as the one a drag ended on. */
    dest: string
    /**
     * moved is true when anything may have moved, so the list reloads; all
     * is true only when every item moved.
     */
    onclose: (moved: boolean, all: boolean) => void
  }

  let { serverID, entries, dest: start, onclose }: Props = $props()

  const m = t.files.move

  let dest = $state('')
  let plan = $state.raw<MovePlan | null>(null)
  let error = $state('')
  let busy = $state(false)

  $effect(() => {
    if (entries) dest = start
  })

  const from = $derived(entries?.[0] ? parentPath(entries[0].path) : '')
  /** Only clean full paths reach Go; anything else waits for more typing. */
  const target = $derived(dest.trim().replace(/(.)\/+$/, '$1'))

  // What would happen, from Go, before anything moves.
  $effect(() => {
    const es = entries
    const to = target
    plan = null
    error = ''
    // Where they already are is no move; wait for another folder.
    if (!es || !to.startsWith('/') || to === from) return
    const timer = setTimeout(() => {
      filesPlanMove(
        serverID,
        es.map((e) => e.path),
        to,
      ).then(
        (p) => {
          if (entries === es && target === to) plan = p
        },
        (e: unknown) => {
          if (entries === es && target === to) error = toUserError(e).message
        },
      )
    }, 200)
    return () => clearTimeout(timer)
  })

  const ready = $derived(!!plan && plan.conflicts.length === 0 && !busy)

  async function move() {
    const es = entries
    if (!es || !ready) return
    busy = true
    error = ''
    try {
      await filesMove(
        serverID,
        es.map((e) => e.path),
        target,
      )
      onclose(true, true)
    } catch (e) {
      // Some may have moved before the failure; the list shows where they are.
      error = m.stopped(toUserError(e).message)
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
      ? m.title(entries[0]?.name ?? '')
      : m.manyTitle(entries.length)}
  width={480}
  onclose={() => onclose(error !== '', false)}
>
  {#if entries}
    <ul class="items">
      {#each entries as e (e.path)}
        <li class:taken={plan?.conflicts.includes(e.name)}>
          <Icon name={e.dir ? 'folder' : e.kind === 'link' ? 'link' : 'file'} size={14} />
          <span class="name">{e.name}</span>
          {#if plan?.conflicts.includes(e.name)}<span class="note">{m.taken}</span>{/if}
        </li>
      {/each}
    </ul>
    <label class="field">
      <span>{m.dest}</span>
      <div class="dest">
        <input
          class="input mono"
          type="text"
          bind:value={dest}
          spellcheck="false"
          autocomplete="off"
          onkeydown={(e) => e.key === 'Enter' && void move()}
        />
        {#if from !== '/'}
          <button type="button" class="btn" onclick={() => (dest = parentPath(from))}
            >{m.parent}</button
          >
        {/if}
      </div>
    </label>
    {#if plan && plan.dest !== target}<p class="muted small">{m.real(plan.dest)}</p>{/if}
    {#if plan && plan.conflicts.length > 0}
      <p class="error">{m.conflicts(plan.conflicts.length)}</p>
    {:else}
      <p class="muted small">{m.hint}</p>
    {/if}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => onclose(error !== '', false)}
      >{t.files.cancel}</button
    >
    <button type="button" class="btn btn-primary" disabled={!ready} onclick={() => void move()}>
      {busy ? m.moving : m.action}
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

  .error {
    color: var(--danger);
  }

  .items {
    margin: 0 0 10px;
    padding: 4px 0;
    max-height: 160px;
    overflow-y: auto;
    list-style: none;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .items li {
    display: flex;
    align-items: center;
    gap: 6px;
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

  .taken .name,
  .note {
    color: var(--danger);
  }

  .note {
    flex-shrink: 0;
    font-size: var(--text-xs);
    font-weight: 600;
  }

  .field {
    margin-bottom: 8px;
  }

  .dest {
    display: flex;
    gap: 8px;
  }

  .dest .input {
    flex: 1;
    min-width: 0;
  }

  .spacer {
    flex: 1;
  }
</style>
