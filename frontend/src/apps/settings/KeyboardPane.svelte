<script lang="ts">
  // Settings → Keyboard: every command by group, its keys, and a recorder
  // to change them. Changes go to keybindings.json (bindings.svelte.ts).
  import { onMount } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import { hasRuntime } from '../../lib/api/runtime'
  import { t } from '../../lib/i18n'
  import { bindings } from '../../lib/keys/bindings.svelte'
  import type { CommandDef } from '../../lib/keys/commands'
  import type { Problem } from '../../lib/keys/keyfile'
  import { currentOS, keyLabel } from '../../lib/keys/keys'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { commandGroups, groupName, matchesQuery } from './keyboardGroups'
  import KeyboardRow from './KeyboardRow.svelte'
  import { recordKey } from './recorder'

  type Skipped = Extract<Problem, { kind: 'entry' }>

  const os = currentOS()

  // A hand edit made while Davish kept the focus shows when the pane opens.
  onMount(() => void bindings.load())

  let query = $state('')
  /** Search by pressing keys instead of typing. */
  let byKeys = $state(false)
  let pressed = $state<string | null>(null)
  let searchInput = $state<HTMLInputElement>()

  const show = $derived.by((): ((c: CommandDef) => boolean) => {
    if (!byKeys) {
      const q = query
      return (c) => matchesQuery(c, q)
    }
    if (!pressed) return () => true
    const ids = new Set(bindings.commandsWith(pressed).map((c) => c.id))
    return (c) => ids.has(c.id)
  })
  const groups = $derived(commandGroups(os, show))

  const syntax = $derived.by(() => {
    const s = bindings.syntax
    return s?.kind === 'syntax' ? s : null
  })
  const skipped = $derived(bindings.problems.filter((p): p is Skipped => p.kind === 'entry'))

  /** The command whose recorder is open; none while the file does not parse. */
  let recording = $state<string | null>(null)
  const open = $derived(syntax ? null : recording)

  let error = $state('')
  let confirming = $state(false)

  function toggleByKeys() {
    byKeys = !byKeys
    pressed = null
    searchInput?.focus()
  }

  function onSearchKey(e: KeyboardEvent) {
    if (!byKeys) {
      if (e.key === 'Escape' && query) {
        e.stopPropagation()
        query = ''
      }
      return
    }
    // Every key is the search's, ⌘W included; Escape clears, then leaves.
    const step = recordKey(e, os)
    if (step.kind === 'pending') pressed = step.key
    else if (step.kind === 'cancel') {
      if (pressed) pressed = null
      else byKeys = false
    }
  }

  async function run(action: () => Promise<void>) {
    error = ''
    try {
      await action()
    } catch (err) {
      error = toUserError(err).message
    }
  }

  function resetAll() {
    confirming = false
    recording = null
    void run(() => bindings.resetAll())
  }
</script>

<div class="top">
  <div class="bar">
    <div class="search">
      <Icon name="search" size={13} />
      <input
        bind:this={searchInput}
        type="search"
        spellcheck="false"
        readonly={byKeys}
        placeholder={byKeys ? t.keyboard.pressKeys : t.keyboard.search}
        aria-label={byKeys ? t.keyboard.byKeys : t.keyboard.search}
        value={byKeys ? (pressed ? keyLabel(pressed, os) : '') : query}
        oninput={(e) => {
          // Only the clear button types here while pressing keys.
          if (byKeys) pressed = null
          else query = e.currentTarget.value
        }}
        onkeydown={onSearchKey}
      />
      <button
        class="by-keys"
        aria-pressed={byKeys}
        aria-label={t.keyboard.byKeys}
        title={t.keyboard.byKeys}
        onclick={toggleByKeys}
      >
        <Icon name="keyboard" size={15} />
      </button>
    </div>
    <button
      class="reveal"
      disabled={!hasRuntime}
      aria-label={t.keyboard.show}
      title={hasRuntime ? t.keyboard.show : t.keyboard.appOnly}
      onclick={() => void run(() => bindings.reveal())}
    >
      <Icon name="file" size={15} />
    </button>
  </div>
  <!-- In the sticky bar, so a failed save is seen wherever the list is scrolled to. -->
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

{#if syntax}
  <div class="banner" role="alert">
    <Icon name="warning" size={16} />
    <div class="text">
      <strong>{t.keyboard.syntax(syntax.line, syntax.column)}</strong>
      <code class="selectable">{syntax.message}</code>
      <small>{t.keyboard.syntaxHint}</small>
    </div>
  </div>
{/if}

{#if skipped.length}
  <div class="group"><h3>{t.keyboard.skipped}</h3></div>
  <div class="card">
    {#each skipped as p (p.index)}
      <div class="skip">
        <span class="entry">{t.keyboard.entry(p.index + 1)}</span>
        <code class="selectable">{JSON.stringify(p.key)} → {p.command || '?'}</code>
        <small>{t.keyboard.reasons[p.reason]}</small>
      </div>
    {/each}
  </div>
{/if}

{#each groups as g (g.group)}
  <div class="group">
    <h3>{groupName(g.group)}</h3>
    {#if g.group === 'terminal' && os !== 'mac'}<small>{t.keyboard.terminalNote}</small>{/if}
  </div>
  <div class="card">
    {#each g.commands as c (c.id)}
      <KeyboardRow
        command={c}
        {os}
        recording={open === c.id}
        locked={!!syntax}
        onrecord={() => {
          error = ''
          recording = c.id
        }}
        ondone={() => {
          if (recording === c.id) recording = null
        }}
        onerror={(m) => (error = m)}
      />
    {/each}
  </div>
{:else}
  <p class="none">{t.keyboard.noMatch}</p>
{/each}

<div class="foot">
  <button class="btn" onclick={() => (confirming = true)}>{t.keyboard.resetAll}</button>
</div>

<Dialog open={confirming} title={t.keyboard.resetAllTitle} onclose={() => (confirming = false)}>
  <p class="body">{t.keyboard.resetAllBody}</p>
  {#snippet footer()}
    <!-- Cancelling is the safe choice, so it has the focus. -->
    <!-- svelte-ignore a11y_autofocus -->
    <button type="button" class="btn" autofocus onclick={() => (confirming = false)}
      >{t.keyboard.cancel}</button
    >
    <button type="button" class="btn btn-danger" onclick={resetAll}>{t.keyboard.resetAll}</button>
  {/snippet}
</Dialog>

<style>
  /* The search stays in view over the long list. */
  .top {
    position: sticky;
    top: -6px;
    z-index: 1;
    margin: -6px -20px 0;
    padding: 6px 20px 8px;
    /* Twice: --content-bg lets rows scrolling under it show through. */
    background: linear-gradient(var(--content-bg), var(--content-bg)), var(--content-bg);
  }

  /* The phone's pane has narrower sides (SettingsApp): reaching past them
     made the whole pane scroll sideways. */
  :global([data-phone]:not([data-wide])) .top {
    margin-inline: -14px;
    padding-inline: 14px;
  }

  /* Search and the file, in a card of their own over the list. */
  .bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px;
    border: 1px solid var(--divider);
    border-radius: var(--card-radius);
    background: var(--card-bg);
  }

  /* An input's frame, with the press-keys toggle at its end. */
  .search {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 7px;
    height: 32px;
    padding: 0 4px 0 10px;
    border: 1px solid var(--divider);
    border-radius: 8px;
    background: var(--content-bg);
    color: var(--fg-subtle);
    transition:
      border-color var(--dur-fast) var(--ease-out),
      box-shadow var(--dur-fast) var(--ease-out);
  }

  .search:focus-within {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    padding: 2px 0;
    background: none;
    outline: none;
    color: var(--fg);
  }

  .by-keys {
    display: flex;
    padding: 3px 5px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--fg-muted);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .by-keys:hover {
    background: var(--fill-track);
  }

  .by-keys[aria-pressed='true'] {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .reveal {
    flex-shrink: 0;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    padding: 0;
    border: 1px solid var(--divider);
    border-radius: 8px;
    background: var(--content-bg);
    color: var(--fg-muted);
    transition:
      background var(--dur-fast) var(--ease-out),
      color var(--dur-fast) var(--ease-out);
  }

  .reveal:hover:not(:disabled) {
    background: var(--fill-soft);
    color: var(--fg);
  }

  .reveal:disabled {
    opacity: 0.45;
  }

  .error {
    margin: 6px 0 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .banner {
    display: flex;
    gap: 10px;
    padding: 10px 14px;
    border-radius: 10px;
    background: var(--diff-removed);
    color: var(--danger);
  }

  .banner .text {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
    color: var(--fg);
  }

  .banner code {
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    word-break: break-word;
  }

  /* A title over each group's card. */
  h3 {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    color: var(--fg);
  }

  .group {
    display: flex;
    flex-direction: column;
    gap: 3px;
    margin: 14px 0 -2px 16px;
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .card {
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--divider);
    border-radius: var(--card-radius);
    background: var(--card-bg);
  }

  .skip {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 10px 16px;
  }

  .skip + .skip {
    border-top: 1px solid var(--divider-soft);
  }

  .skip code {
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    word-break: break-all;
  }

  .entry {
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .none {
    margin: 12px;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .foot {
    display: flex;
    justify-content: flex-end;
  }

  .body {
    margin: 0;
    line-height: 1.45;
  }
</style>
