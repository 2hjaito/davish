<script lang="ts">
  import { toUserError } from '../../lib/api/errors'
  import { type Entry, filesPlanRemove, filesRemove, type RemovePlan } from '../../lib/api/files'
  import { t } from '../../lib/i18n'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import NeedsRoot from '../../lib/ui/NeedsRoot.svelte'

  interface Props {
    serverID: string
    /** What to delete, in the order shown; the dialog is closed while null. */
    entries: Entry[] | null
    /** removed is how many were deleted before it closed. */
    onclose: (removed: number) => void
  }

  let { serverID, entries, onclose }: Props = $props()

  let plans = $state.raw<RemovePlan[] | null>(null)
  let error = $state('')
  let sudo = $state('')
  let typed = $state('')
  let busy = $state(false)
  let removed = $state(0)

  // Each item gets the plan the single delete would show, from Go: the
  // commands listed are exactly the ones that run.
  $effect(() => {
    const es = entries
    plans = null
    error = ''
    sudo = ''
    typed = ''
    removed = 0
    if (es) void loadPlans(es)
  })

  async function loadPlans(es: Entry[], from = es) {
    try {
      const ps = await Promise.all(from.map((e) => filesPlanRemove(serverID, e.path)))
      if (entries === es) plans = ps
    } catch (err) {
      error = toUserError(err).message
    }
  }

  const nonEmpty = $derived(plans?.filter((p) => p.nonEmpty).length ?? 0)
  const count = $derived(String(plans?.length ?? 0))
  // Folders with content are confirmed a second time by typing the count.
  const ready = $derived(
    !!plans && plans.length > 0 && !busy && (nonEmpty === 0 || typed === count),
  )

  function note(p: RemovePlan): string {
    if (p.kind === 'link') return t.files.manyLink
    if (p.nonEmpty) return t.files.manyNonEmpty
    return p.dir ? t.files.manyEmptyDir : ''
  }

  /** One at a time, in the order listed; the first failure stops the rest. */
  async function confirm() {
    const ps = plans
    if (!ps || !ready) return
    busy = true
    error = ''
    try {
      for (const [i, p] of ps.entries()) {
        try {
          if (!(await withSudo(serverID, p.sudo, () => filesRemove(serverID, p)))) {
            plans = ps.slice(i)
            return
          }
        } catch (err) {
          const ue = toUserError(err)
          if (ue.code === 'FS_PERMISSION_DENIED' || ue.code === 'FS_PROTECTED') sudo = p.sudo
          error = t.files.manyStopped(p.name, removed, entries?.length ?? 0, ue.message)
          // What is left stays listed, so the user sees what did not run.
          plans = ps.slice(i)
          // It changed since the user looked: show what would run now.
          const es = entries
          if (ue.code === 'FS_STALE' && es) {
            const left = new Set(ps.slice(i).map((x) => x.path))
            void loadPlans(
              es,
              es.filter((e) => left.has(e.path)),
            )
          }
          return
        }
        removed++
      }
      onclose(removed)
    } finally {
      busy = false
    }
  }
</script>

<Dialog
  open={entries !== null}
  title={t.files.deleteManyTitle(entries?.length ?? 0)}
  width={520}
  onclose={() => onclose(removed)}
>
  {#if !plans && !error}
    <p class="muted">{t.files.loadingPlan}</p>
  {/if}
  {#if plans}
    <p>{nonEmpty > 0 ? t.files.deleteManyNonEmpty(nonEmpty) : t.files.deleteMany}</p>
    <ul class="items">
      {#each plans as p (p.path)}
        <li>
          <Icon name={p.kind === 'link' ? 'link' : p.dir ? 'folder' : 'file'} size={14} />
          <span class="name">{p.name}</span>
          {#if note(p)}<span class="note" class:warn={p.nonEmpty}>{note(p)}</span>{/if}
        </li>
      {/each}
    </ul>
    <p class="muted small">{t.files.deleteManyOrder}</p>
    <pre class="command">{plans.map((p) => p.command).join('\n')}</pre>
    {#if nonEmpty > 0}
      <label class="field confirm">
        <span>{t.files.typeName(count)}</span>
        <input
          class="input mono"
          type="text"
          bind:value={typed}
          autocomplete="off"
          spellcheck="false"
          onkeydown={(e) => e.key === 'Enter' && void confirm()}
        />
      </label>
    {/if}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if sudo}<NeedsRoot {serverID} command={sudo} onopen={() => onclose(removed)} />{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <!-- Cancelling is the safe choice, so it has the focus. -->
    <!-- svelte-ignore a11y_autofocus -->
    <button type="button" class="btn" autofocus onclick={() => onclose(removed)}
      >{t.files.cancel}</button
    >
    <button
      type="button"
      class="btn btn-danger"
      disabled={!ready || sudo !== ''}
      onclick={() => void confirm()}
    >
      {busy ? t.files.deleting : t.files.deleteManyAction(plans?.length ?? 0)}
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

  /* Every item by name, so the effect is seen and not only the commands. */
  .items {
    margin: 0 0 10px;
    padding: 4px 0;
    max-height: 180px;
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

  .note {
    flex-shrink: 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .note.warn {
    color: var(--danger);
    font-weight: 600;
  }

  /* The exact commands, as SECURITY.md asks of every destructive action. */
  .command {
    margin: 0 0 10px;
    padding: 8px 10px;
    max-height: 140px;
    overflow-y: auto;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    word-break: break-all;
    -webkit-user-select: text;
    user-select: text;
  }

  .confirm {
    margin-bottom: 10px;
  }

  .spacer {
    flex: 1;
  }
</style>
