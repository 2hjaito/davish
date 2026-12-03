<script lang="ts">
  // One command of Settings → Keyboard: its name and id, its keys, and the
  // recorder that changes them.
  import { tick } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import { t } from '../../lib/i18n'
  import { bindings } from '../../lib/keys/bindings.svelte'
  import { COMMANDS, type CommandDef } from '../../lib/keys/commands'
  import { editorOwns } from '../../lib/keys/editorKeys'
  import { sameGroupHolders, shadowed } from '../../lib/keys/keyfile'
  import { keyLabel, type OS } from '../../lib/keys/keys'
  import { whyNotFor } from '../../lib/keys/rules'
  import Icon from '../../lib/ui/Icon.svelte'
  import { groupName } from './keyboardGroups'
  import { recordKey, tabMove } from './recorder'

  interface Props {
    command: CommandDef
    os: OS
    /** This row's recorder is open. */
    recording: boolean
    /** keybindings.json does not parse: nothing may be changed. */
    locked: boolean
    onrecord: () => void
    ondone: () => void
    onerror: (message: string) => void
  }

  let { command, os, recording, locked, onrecord, ondone, onerror }: Props = $props()

  const id = $derived(command.id)
  const label = $derived(command.label())
  const keys = $derived(bindings.labels(id))
  const changed = $derived(bindings.changed(id))
  // CodeMirror may take these keys first while typing in the Editor.
  const editorMay = $derived(
    command.group === 'global' && bindings.keys(id).some((k) => editorOwns(k, os)),
  )

  /** The keys pressed so far while recording. */
  let pending = $state<string | null>(null)
  let keysButton = $state<HTMLButtonElement>()
  let captureInput = $state<HTMLInputElement>()
  let removeButton = $state<HTMLButtonElement>()
  /** Why this row's last save failed, until the next action on the row. */
  let failed = $state('')

  const refusal = $derived(pending ? whyNotFor(command, pending, os) : null)
  const map = $derived(new Map(COMMANDS.map((c) => [c.id, bindings.keys(c.id)])))
  // Same group: keeping the keys takes them away from these.
  const holders = $derived(
    pending && !refusal ? sameGroupHolders(map, id, pending) : ([] as CommandDef[]),
  )

  const names = (list: CommandDef[]) => list.map((c) => c.label()).join(', ')

  /** What the keys pressed mean for this command, one sentence each. */
  const notes = $derived.by(() => {
    if (!pending || refusal) return []
    const out: string[] = []
    if (holders.length) out.push(t.keyboard.alsoUsedBy(names(holders)))
    const others = shadowed(map, id, pending)
    if (command.group !== 'global') {
      if (others.length) out.push(t.keyboard.takesPlaceOf(names(others), groupName(command.group)))
    } else {
      for (const c of others) out.push(t.keyboard.givesWay(c.label(), groupName(c.group)))
      if (editorOwns(pending, os)) out.push(t.keyboard.editorNote)
    }
    return out
  })

  function start() {
    failed = ''
    pending = null
    onrecord()
  }

  /** Closes the recorder and gives the focus back to the keys. */
  function finish() {
    ondone()
    void tick().then(() => keysButton?.focus())
  }

  async function save(run: () => Promise<void>) {
    failed = ''
    onerror('')
    try {
      await run()
    } catch (err) {
      // A file that stopped parsing shows its own banner.
      if (!bindings.syntax) {
        failed = toUserError(err).message
        onerror(failed)
      }
    }
  }

  async function keep() {
    const key = pending
    if (!key || refusal) return
    const takeFrom = holders.map((c) => c.id)
    finish()
    await save(() => bindings.set(id, [key], takeFrom))
  }

  async function remove() {
    finish()
    await save(() => bindings.set(id, []))
  }

  /** Keys on the action buttons: Escape cancels, Shift+Tab from Remove goes back to the field. */
  function onactionkey(e: KeyboardEvent) {
    if (e.key === 'Escape' && !e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey) {
      e.preventDefault()
      e.stopPropagation()
      finish()
    } else if (tabMove(e) === 'back' && e.target === removeButton) {
      e.preventDefault()
      e.stopPropagation()
      captureInput?.focus()
    }
  }

  /** The recorder stays open while the focus moves among its own controls. */
  function onfocusout(e: FocusEvent) {
    // Only the recorder's own controls count: the keys button that opened it
    // fires this too as it goes away.
    if (!recording || !(e.target instanceof Element) || !e.target.closest('.capture, .recorder'))
      return
    const next = e.relatedTarget
    if (next instanceof Node && e.currentTarget instanceof Node && e.currentTarget.contains(next))
      return
    ondone()
  }

  function onkeydown(e: KeyboardEvent) {
    // Tab reaches Remove, Cancel and Keep instead of being recorded.
    if (tabMove(e) === 'forward') {
      e.preventDefault()
      e.stopPropagation()
      removeButton?.focus()
      return
    }
    if (tabMove(e) === 'back') return
    const step = recordKey(e, os)
    if (step.kind === 'keep') void keep()
    else if (step.kind === 'cancel') finish()
    else if (step.kind === 'pending') pending = step.key
  }
</script>

<!-- Focus events only: the keys are handled on the controls themselves. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="item" {onfocusout}>
  <div class="line">
    <span class="head">
      <span class="label">{label}</span>
      <small class="id selectable">{id}</small>
      {#if editorMay}<small>{t.keyboard.editorNote}</small>{/if}
    </span>
    {#if recording}
      <!-- Focus moves here when recording starts, as a dialog's field would. -->
      <!-- svelte-ignore a11y_autofocus -->
      <input
        bind:this={captureInput}
        class="input capture"
        readonly
        autofocus
        aria-label={t.keyboard.change(label)}
        placeholder={t.keyboard.record}
        value={pending ? keyLabel(pending, os) : ''}
        {onkeydown}
      />
    {:else}
      <button
        bind:this={keysButton}
        class="keys"
        disabled={locked}
        title={t.keyboard.change(label)}
        aria-label="{t.keyboard.change(label)}: {keys || t.keyboard.unbound}"
        onclick={start}
      >
        {#if keys}<kbd>{keys}</kbd>{:else}<span class="none" aria-hidden="true">—</span>{/if}
      </button>
    {/if}
    <span class="state">
      {#if changed}
        <span class="dot" title={t.keyboard.changed}></span>
        <button
          class="reset"
          disabled={locked}
          title={t.keyboard.reset}
          aria-label="{t.keyboard.reset}: {label}"
          onclick={() => void save(() => bindings.reset(id))}
        >
          <Icon name="reset" size={12} strokeWidth={2.2} />
        </button>
      {/if}
    </span>
  </div>
  {#if failed}<p class="failed">{failed}</p>{/if}
  {#if recording}
    <!-- Clicks here keep the focus in the recorder, so its keys stay its own. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="recorder" onmousedown={(e) => e.preventDefault()} onkeydown={onactionkey}>
      <div class="notes" aria-live="polite">
        {#if refusal}
          <p class="refused">{t.keyboard.reasons[refusal]}</p>
        {/if}
        {#each notes as n (n)}
          <p>{n}</p>
        {/each}
      </div>
      <div class="actions">
        <button bind:this={removeButton} type="button" class="btn" onclick={() => void remove()}
          >{t.keyboard.remove}</button
        >
        <button type="button" class="btn" onclick={finish}>{t.keyboard.cancel}</button>
        <button
          type="button"
          class="btn btn-primary"
          disabled={!pending || !!refusal}
          onclick={() => void keep()}>{t.keyboard.keep}</button
        >
      </div>
    </div>
  {/if}
</div>

<style>
  /* A row of Settings' cards, with the recorder opening under it. */
  .item:not(:first-child) {
    border-top: 1px solid var(--divider-soft);
  }

  .line {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 40px;
    padding: 8px 0;
  }

  .head {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .id {
    align-self: flex-start;
    font-family: var(--font-mono);
    color: var(--fg-subtle);
    cursor: text;
  }

  .keys {
    flex-shrink: 0;
    min-width: 56px;
    padding: 3px 6px;
    border: 0;
    border-radius: var(--control-radius);
    background: none;
    color: inherit;
    text-align: end;
    transition: background var(--dur-fast) var(--ease-out);
  }

  .keys:hover:not(:disabled) {
    background: var(--fill-track);
  }

  .keys:disabled {
    opacity: 0.45;
  }

  kbd {
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    padding: 2px 6px;
    border-radius: 5px;
    background: var(--fill-soft);
    white-space: nowrap;
  }

  .none {
    color: var(--fg-subtle);
  }

  .capture {
    flex-shrink: 0;
    width: 190px;
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    text-align: center;
    caret-color: transparent;
  }

  .capture::placeholder {
    font-family: var(--font-ui);
    color: var(--fg-subtle);
  }

  /* Changed: a dot and the way back. Always as wide, so keys line up. */
  .state {
    flex-shrink: 0;
    width: 32px;
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--accent);
  }

  .reset {
    display: flex;
    padding: 3px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--fg-muted);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .reset:hover:not(:disabled) {
    background: var(--fill-track);
    color: var(--fg);
  }

  .reset:disabled {
    opacity: 0.35;
  }

  .failed {
    margin: 0;
    padding: 0 0 8px;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .recorder {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px 16px;
    padding: 0 0 10px;
  }

  .notes {
    flex: 1;
    min-width: 0;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .notes p {
    margin: 0;
    line-height: 1.4;
  }

  .notes .refused {
    color: var(--danger);
  }

  .actions {
    display: flex;
    gap: 8px;
    flex-shrink: 0;
  }
</style>
