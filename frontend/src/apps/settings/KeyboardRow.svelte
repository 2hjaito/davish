<script lang="ts">
  // One command of Settings → Keyboard: its name and id, its keys as
  // keycaps, and the field that records new ones. Leaving the field keeps
  // the keys pressed in it; Escape drops them.
  import { tick } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import { t } from '../../lib/i18n'
  import { bindings } from '../../lib/keys/bindings.svelte'
  import { COMMANDS, type CommandDef } from '../../lib/keys/commands'
  import { editorOwns } from '../../lib/keys/editorKeys'
  import { sameGroupHolders, shadowed } from '../../lib/keys/keyfile'
  import { keyLabel, keyParts, type OS } from '../../lib/keys/keys'
  import { whyNotFor } from '../../lib/keys/rules'
  import Icon from '../../lib/ui/Icon.svelte'
  import { groupName } from './keyboardGroups'
  import { recordKey, tabMove } from './recorder'

  interface Props {
    command: CommandDef
    os: OS
    /** This row's field is open. */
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
  const keys = $derived(bindings.keys(id))
  const labels = $derived(bindings.labels(id))
  const changed = $derived(bindings.changed(id))
  // CodeMirror may take these keys first while typing in the Editor.
  const editorMay = $derived(command.group === 'global' && keys.some((k) => editorOwns(k, os)))

  /** The keys pressed so far in the field. */
  let pending = $state<string | null>(null)
  /** Enter or Escape already closed the field: its blur changes nothing. */
  let settled = false
  let keysButton = $state<HTMLButtonElement>()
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
    settled = false
    onrecord()
  }

  /** Gives the focus to the keys, once the control that had it is gone. */
  function refocus() {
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

  /** Closes the field, keeping the keys pressed in it when they may be used. */
  async function close(keep: boolean, focusKeys: boolean) {
    settled = true
    const key = keep && !refusal ? pending : null
    const takeFrom = holders.map((c) => c.id)
    ondone()
    if (focusKeys) refocus()
    if (!key || (keys.length === 1 && keys[0] === key && !takeFrom.length)) return
    await save(() => bindings.set(id, [key], takeFrom))
  }

  function onkeydown(e: KeyboardEvent) {
    // Tab and Shift+Tab leave the field, which keeps what it shows.
    if (tabMove(e)) return
    const step = recordKey(e, os)
    // Enter on keys that may not be used leaves the field open for others.
    if (step.kind === 'keep') {
      if (!refusal) void close(true, true)
    } else if (step.kind === 'cancel') void close(false, true)
    else if (step.kind === 'pending') pending = step.key
  }

  function onblur() {
    // Another app taking the focus leaves the field open for when Davish has it back.
    if (!recording || settled || !document.hasFocus()) return
    void close(true, false)
  }

  async function remove() {
    refocus()
    await save(() => bindings.set(id, []))
  }

  async function reset() {
    refocus()
    await save(() => bindings.reset(id))
  }
</script>

<div class="item" class:recording>
  <div class="line">
    <span class="head">
      <span class="label">
        {label}
        {#if changed}<span class="dot" title={t.keyboard.changed}></span>{/if}
      </span>
      <small class="id selectable">{id}</small>
      {#if editorMay}<small>{t.keyboard.editorNote}</small>{/if}
    </span>
    {#if recording}
      <!-- Focus moves here when recording starts, as a dialog's field would. -->
      <!-- svelte-ignore a11y_autofocus -->
      <input
        class="capture"
        class:refused={!!refusal}
        readonly
        autofocus
        aria-label={t.keyboard.change(label)}
        aria-describedby="keys-note-{id}"
        placeholder={t.keyboard.record}
        value={pending ? keyLabel(pending, os) : ''}
        {onkeydown}
        {onblur}
      />
    {:else}
      <span class="tools">
        {#if changed}
          <button
            class="tool"
            disabled={locked}
            title={t.keyboard.reset}
            aria-label="{t.keyboard.reset}: {label}"
            onclick={() => void reset()}
          >
            <Icon name="reset" size={13} strokeWidth={2.2} />
          </button>
        {/if}
        {#if keys.length}
          <button
            class="tool"
            disabled={locked}
            title={t.keyboard.remove}
            aria-label="{t.keyboard.remove}: {label}"
            onclick={() => void remove()}
          >
            <Icon name="trash" size={13} strokeWidth={2.2} />
          </button>
        {/if}
      </span>
      <button
        bind:this={keysButton}
        class="keys"
        disabled={locked}
        title={t.keyboard.change(label)}
        aria-label="{t.keyboard.change(label)}: {labels || t.keyboard.unbound}"
        onclick={start}
      >
        {#each keys as k, i (k)}
          {#if i > 0}<span class="or" aria-hidden="true">/</span>{/if}
          <span class="combo" aria-hidden="true">
            {#each keyParts(k, os) as part, j (j)}<kbd>{part}</kbd>{/each}
          </span>
        {:else}
          <span class="none" aria-hidden="true">—</span>
        {/each}
      </button>
    {/if}
  </div>
  {#if failed}<p class="failed">{failed}</p>{/if}
  {#if recording}
    <div class="notes" id="keys-note-{id}" aria-live="polite">
      {#if refusal}
        <p class="refused">{t.keyboard.reasons[refusal]}</p>
      {/if}
      {#each notes as n (n)}
        <p>{n}</p>
      {/each}
    </div>
  {/if}
</div>

<style>
  /* A row of the pane's cards: name and id, then the keys at the end. */
  .item {
    padding: 0 16px;
  }

  .item:not(:first-child) {
    border-top: 1px solid var(--divider-soft);
  }

  .line {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 56px;
    padding: 10px 0;
  }

  .head {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .label {
    display: flex;
    align-items: center;
    gap: 7px;
    color: var(--fg);
  }

  /* Changed from its default. */
  .dot {
    flex-shrink: 0;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--accent);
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

  /* Reset and remove show while the row is hovered or has the focus. */
  .tools {
    flex-shrink: 0;
    display: flex;
    gap: 2px;
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .item:hover .tools,
  .item:focus-within .tools {
    opacity: 1;
  }

  .tool {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--fg-muted);
    transition:
      background var(--dur-fast) var(--ease-out),
      color var(--dur-fast) var(--ease-out);
  }

  .tool:hover:not(:disabled) {
    background: var(--fill-soft);
    color: var(--fg);
  }

  .tool:disabled {
    opacity: 0.35;
  }

  /* The keys, one keycap each; a click records new ones. */
  .keys {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding: 3px;
    border: 1px solid transparent;
    border-radius: 8px;
    background: none;
    color: inherit;
    transition:
      border-color var(--dur-fast) var(--ease-out),
      background var(--dur-fast) var(--ease-out);
  }

  .item:hover .keys:not(:disabled),
  .keys:focus-visible {
    border-color: var(--divider);
  }

  .keys:hover:not(:disabled) {
    background: var(--fill-soft);
  }

  .keys:disabled {
    opacity: 0.45;
  }

  .combo {
    display: flex;
    gap: 4px;
  }

  kbd {
    display: grid;
    place-items: center;
    min-width: 22px;
    height: 22px;
    padding: 0 6px;
    border: 1px solid var(--divider-soft);
    border-radius: 5px;
    background: var(--fill-soft);
    font-family: var(--font-ui);
    font-size: var(--text-sm);
    line-height: 1;
    white-space: nowrap;
  }

  .or,
  .none {
    color: var(--fg-subtle);
  }

  .none {
    min-width: 22px;
    text-align: center;
  }

  .capture {
    flex-shrink: 0;
    width: 200px;
    height: 32px;
    padding: 0 10px;
    border: 1px solid var(--accent);
    border-radius: 8px;
    box-shadow: 0 0 0 3px var(--accent-soft);
    background: var(--content-bg);
    outline: none;
    font-family: var(--font-ui);
    font-size: var(--text-sm);
    text-align: center;
    caret-color: transparent;
  }

  .capture.refused {
    border-color: var(--danger);
  }

  .capture::placeholder {
    color: var(--fg-subtle);
  }

  .failed {
    margin: 0;
    padding: 0 0 10px;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .notes {
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .notes p {
    margin: 0;
    line-height: 1.4;
  }

  .notes p:last-child {
    padding: 0 0 12px;
  }

  .notes .refused {
    color: var(--danger);
  }
</style>
