<script module lang="ts">
  // Placeholder values typed this session, by server, so the same container
  // need not be typed twice. Memory only: never written to settings.
  const remembered: Record<string, Record<string, string>> = {}
</script>

<script lang="ts">
  import { untrack } from 'svelte'

  import { copyText } from '../../lib/api/clipboard'
  import { t } from '../../lib/i18n'
  import { bindings } from '../../lib/keys/bindings.svelte'
  import { isMac } from '../../lib/shell/platform'
  import { snippets } from '../../lib/stores/snippets.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import AliasField from '../snippets/AliasField.svelte'
  import {
    ALIAS_PREFIX,
    aliasTakenBy,
    fillVars,
    parseTags,
    secretVar,
    validAlias,
    varsIn,
  } from '../snippets/extras'
  import { looksSecret, type Snippet, visibleOn } from '../snippets/snippets'

  interface Props {
    serverID: string
    serverName: string
    /** pick: choose a command to type; save: keep `selection` as a command. */
    mode: 'pick' | 'save'
    /** The text selected in the terminal, for save. */
    selection?: string
    /** A command to ask the {{placeholders}} of right away (a short name expanded). */
    fill?: Snippet
    /** Types text at the prompt; never followed by Enter. */
    oninsert: (text: string) => void
    onclose: () => void
  }

  let {
    serverID,
    serverName,
    mode,
    selection = '',
    fill: start,
    oninsert,
    onclose,
  }: Props = $props()

  const s = t.snippets
  const copyKey = isMac ? '⌘↩' : 'Ctrl+Enter'

  // pick
  let query = $state('')
  let index = $state(0)
  let copied = $state(false)
  const rows = $derived(visibleOn(snippets.list, serverID, query))

  // fill: the command chosen, while its {{placeholders}} are asked for.
  let filling = $state<{ name: string; command: string; vars: string[] } | null>(null)
  let values = $state<Record<string, string>>({})

  // save: the form starts from the selection, once
  let command = $state(untrack(() => selection).trim())
  let name = $state('')
  let tags = $state('')
  let alias = $state('')
  let shared = $state(untrack(() => serverID) === '')
  const secret = $derived(looksSecret(command))
  const clash = $derived(aliasTakenBy(snippets.list, alias, shared ? '' : serverID)?.name ?? '')
  const canSave = $derived(name.trim() !== '' && command.trim() !== '' && !clash)

  let field = $state<HTMLInputElement>()
  // Focus as soon as the field exists: keys typed right after the shortcut
  // must land here, not in the terminal behind.
  $effect(() => {
    void filling
    field?.focus()
  })

  function choose(p: Snippet | undefined) {
    if (!p) return
    const cmd = p.command
    const vars = varsIn(cmd)
    if (vars.length === 0) {
      oninsert(cmd)
      return
    }
    const mem = remembered[serverID] ?? {}
    values = Object.fromEntries(vars.map((v) => [v, mem[v] ?? '']))
    filling = { name: p.name, command: cmd, vars }
  }

  // A short name expanded to a command with {{placeholders}}: straight to its form.
  choose(untrack(() => start))

  function fill(e: SubmitEvent) {
    e.preventDefault()
    if (!filling) return
    const mem = (remembered[serverID] ??= {})
    for (const v of filling.vars) if (!secretVar(v) && values[v]) mem[v] = values[v]
    oninsert(fillVars(filling.command, values))
  }

  async function copy(p: Snippet | undefined) {
    if (p && (await copyText(p.command))) {
      copied = true
      setTimeout(() => (copied = false), 1200)
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const n = rows.length
      if (n) index = (index + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (e.metaKey || e.ctrlKey) void copy(rows[index])
      else choose(rows[index])
    }
  }

  function save(e: SubmitEvent) {
    e.preventDefault()
    if (!canSave) return
    snippets.add({
      name: name.trim(),
      command: command.trim(),
      serverID: shared ? '' : serverID,
      tags: parseTags(tags),
      ...(validAlias(alias) ? { alias } : {}),
    })
    onclose()
  }

  $effect(() => {
    void query
    index = 0
  })

  $effect(() => {
    document
      .querySelector('.snippet-palette [aria-selected="true"]')
      ?.scrollIntoView({ block: 'nearest' })
  })
</script>

<!-- A click beside the panel closes it, like a popover. -->
<div
  class="veil"
  role="presentation"
  onpointerdown={(e) => e.target === e.currentTarget && onclose()}
  onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), onclose())}
>
  <div
    class="panel snippet-palette"
    role="dialog"
    aria-label={mode === 'save' ? s.keepTitle : s.pickTitle}
  >
    {#if mode === 'save'}
      <form class="form" onsubmit={save}>
        <p class="heading">{s.keepTitle}</p>
        <label class="field">
          <span>{s.name}</span>
          <input
            bind:this={field}
            class="input"
            type="text"
            bind:value={name}
            placeholder={s.namePlaceholder}
          />
        </label>
        <label class="field">
          <span>{s.command}</span>
          <textarea class="input mono" rows="2" bind:value={command} spellcheck="false"></textarea>
        </label>
        {#if secret}
          <p class="secret"><Icon name="warning" size={13} />{s.secret}</p>
        {/if}
        <label class="field">
          <span>{s.tags}</span>
          <input class="input" type="text" bind:value={tags} placeholder={s.tagsPlaceholder} />
        </label>
        <AliasField bind:value={alias} {clash} />
        <!-- A tab on this computer keeps commands for every server. -->
        <fieldset class="scope" hidden={serverID === ''}>
          <legend>{s.scope}</legend>
          <label
            ><input type="radio" bind:group={shared} value={false} />
            {s.thisServer(serverName)}</label
          >
          <label><input type="radio" bind:group={shared} value={true} /> {s.everyServer}</label>
        </fieldset>
        <div class="actions">
          <button type="button" class="btn" onclick={onclose}>{s.cancel}</button>
          <button type="submit" class="btn btn-primary" disabled={!canSave}>{s.save}</button>
        </div>
      </form>
    {:else if filling}
      <form class="form" onsubmit={fill}>
        <p class="heading">{s.fillTitle(filling.name)}</p>
        <code class="preview">{fillVars(filling.command, values)}</code>
        {#each filling.vars as v, i (v)}
          <label class="field">
            <span class="mono">{v}</span>
            {#if i === 0}
              <input
                bind:this={field}
                class="input mono"
                type={secretVar(v) ? 'password' : 'text'}
                bind:value={values[v]}
                spellcheck="false"
                autocomplete="off"
              />
            {:else}
              <input
                class="input mono"
                type={secretVar(v) ? 'password' : 'text'}
                bind:value={values[v]}
                spellcheck="false"
                autocomplete="off"
              />
            {/if}
          </label>
        {/each}
        <p class="note">{s.fillHint}</p>
        <div class="actions">
          <button type="button" class="btn" onclick={() => (filling = null)}>{s.back}</button>
          <button type="submit" class="btn btn-primary">{s.insert}</button>
        </div>
      </form>
    {:else}
      <label class="searchbox">
        <Icon name="search" size={15} strokeWidth={2.2} />
        <input
          bind:this={field}
          type="text"
          placeholder={s.pickPlaceholder}
          aria-label={s.pickTitle}
          bind:value={query}
          onkeydown={keys}
          spellcheck="false"
          autocomplete="off"
        />
      </label>
      {#if rows.length === 0}
        <p class="none">
          {snippets.list.length === 0 && query === ''
            ? s.pickEmpty(bindings.label('terminal.saveSnippet'))
            : s.noMatch}
        </p>
      {:else}
        <ul role="listbox" aria-label={s.pickTitle}>
          {#each rows as r, i (r.id)}
            <li
              role="option"
              aria-selected={i === index}
              class:active={i === index}
              onpointermove={() => (index = i)}
              onclick={() => choose(r)}
              onkeydown={() => {}}
            >
              <span class="name">{r.name}</span>
              {#if r.alias}
                <span class="tag mono">{ALIAS_PREFIX}{r.alias}</span>
              {/if}
              {#each r.tags ?? [] as tag (tag)}
                <span class="tag">{tag}</span>
              {/each}
              {#if r.serverID === ''}
                <span class="tag">{s.shared}</span>
              {/if}
              <code class="cmd">{r.command}</code>
            </li>
          {/each}
        </ul>
      {/if}
      <p class="hint">
        {copied ? s.copied : s.pickHint(copyKey)}
      </p>
    {/if}
  </div>
</div>

<style>
  .veil {
    position: absolute;
    inset: 0;
    z-index: 5;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding: 28px 20px 20px;
    background: var(--overlay);
  }

  .panel {
    width: min(560px, 100%);
    max-height: 100%;
    display: flex;
    flex-direction: column;
    border-radius: var(--menu-radius);
    overflow: hidden;
    /* Nearly opaque: the terminal's text behind would show through glass,
       and a window's glass cannot blur what is inside the same window. */
    background: var(--content-bg);
    box-shadow: var(--glass-shadow);
    color: var(--fg);
    animation: pop var(--dur) var(--ease-out);
  }

  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.97) translateY(-4px);
    }
  }

  .searchbox {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 10px 14px;
    color: var(--fg-muted);
    border-bottom: 1px solid var(--divider-soft);
  }

  .searchbox input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: none;
    background: transparent;
    font-size: var(--text-lg);
    color: var(--fg);
  }

  ul {
    margin: 0;
    padding: 6px;
    list-style: none;
    overflow-y: auto;
  }

  [role='option'] {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 32px;
    padding: 0 10px;
    border-radius: var(--item-radius);
    cursor: default;
  }

  [role='option'].active {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .name {
    flex-shrink: 0;
    max-width: 45%;
    font-weight: 500;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .tag {
    flex-shrink: 0;
    font-size: var(--text-xxs);
    padding: 0 5px;
    border-radius: 4px;
    background: var(--fill-soft);
    color: var(--fg-muted);
  }

  .active .tag {
    background: color-mix(in srgb, var(--fg-on-accent) 22%, transparent);
    color: var(--fg-on-accent);
  }

  .cmd {
    min-width: 0;
    margin-left: auto;
    padding-left: 10px;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--fg-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .active .cmd {
    color: var(--fg-on-accent);
  }

  .none {
    margin: 0;
    padding: 14px 16px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .hint {
    margin: 0;
    padding: 6px 14px 8px;
    border-top: 1px solid var(--divider-soft);
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .form {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 14px 16px;
    overflow-y: auto;
  }

  .heading {
    margin: 0;
    font-weight: 600;
  }

  .preview {
    padding: 6px 9px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    word-break: break-all;
  }

  .mono {
    font-family: var(--font-mono);
  }

  .note {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .secret {
    display: flex;
    gap: 6px;
    margin: 0;
    font-size: var(--text-xs);
  }

  .secret :global(svg) {
    flex-shrink: 0;
    margin-top: 1px;
    color: var(--warn);
  }

  .scope {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin: 0;
    padding: 0;
    border: 0;
    font-size: var(--text-sm);
  }

  .scope legend {
    float: left;
    margin-right: 6px;
    color: var(--fg-label);
    font-weight: 500;
  }

  .scope label {
    display: flex;
    align-items: center;
    gap: 5px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
