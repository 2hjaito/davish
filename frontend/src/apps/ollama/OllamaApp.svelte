<script lang="ts">
  import { untrack } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import type { OllamaFound } from '../../lib/api/ollama'
  import { t } from '../../lib/i18n'
  import { ollamaInstances } from '../../lib/stores/ollamaInstances.svelte'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import { sudoPrompt } from '../../lib/stores/sudoPrompt.svelte'
  import { brandIcons } from '../../lib/ui/brandIcons'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import LoadState from '../../lib/ui/LoadState.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import type { AppProps } from '../types'
  import AddInstanceDialog from './AddInstanceDialog.svelte'
  import { backend } from './backend'
  import ModelsTable from './ModelsTable.svelte'
  import Playground from './Playground.svelte'
  import {
    findFailed,
    mergeInstances,
    paneFor,
    type ManualInstance,
    type ShownInstance,
  } from './ollama'

  let { win }: AppProps = $props()
  const ctx = getWindowContext()
  const o = t.ollama
  const mark = brandIcons.ollama
  const SELECTED = 'ollamaSelected'

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')

  let found = $state.raw<OllamaFound | null>(null)
  let finding = $state(false)
  let error = $state('')
  /** What the hand-added instances answered, by id. */
  let probes = $state.raw<Record<string, { version?: string; error?: string }>>({})
  let selectedID = $state(
    untrack(() => load<Record<string, string>>(SELECTED, {})[win.serverID] ?? ''),
  )
  let tab = $state<'models' | 'playground'>('models')
  let adding = $state(false)
  let helpOpen = $state(false)

  const instances = $derived<ShownInstance[]>(
    mergeInstances(found?.instances ?? [], ollamaInstances.of(win.serverID)).map((i) =>
      i.source === 'manual' ? { ...i, ...probes[i.id] } : i,
    ),
  )
  const selected = $derived(
    instances.find((i) => i.id === selectedID) ?? instances.find((i) => i.version) ?? instances[0],
  )

  const pane = $derived(paneFor(connected, found, selected))

  async function find() {
    finding = true
    error = ''
    void probeManual()
    try {
      found = await backend.find(win.serverID)
    } catch (e) {
      // Instances added by hand stay usable; the error shows as a note.
      found = findFailed(found)
      error = toUserError(e).message
    } finally {
      finding = false
    }
  }

  async function probe(m: ManualInstance) {
    const id = `manual:${m.host}:${m.port}`
    try {
      const version = await backend.version(win.serverID, m.host, m.port)
      probes = { ...probes, [id]: { version } }
    } catch (e) {
      probes = { ...probes, [id]: { error: toUserError(e).code } }
    }
  }

  async function probeManual() {
    await Promise.all(ollamaInstances.of(win.serverID).map((m) => probe(m)))
  }

  $effect(() => {
    if (connected) untrack(() => void find())
  })

  function select(i: ShownInstance) {
    selectedID = i.id
    save(SELECTED, { ...load<Record<string, string>>(SELECTED, {}), [win.serverID]: i.id })
  }

  function added(m: ManualInstance, version: string) {
    ollamaInstances.add(win.serverID, m)
    const id = `manual:${m.host}:${m.port}`
    probes = { ...probes, [id]: { version } }
    adding = false
    // A found instance at the same address stays the one listed.
    const same = instances.find((i) => i.host === m.host && i.port === m.port)
    select(
      same ?? { id, name: `${m.host}:${m.port}`, source: 'manual', host: m.host, port: m.port },
    )
  }

  function remove(i: ShownInstance) {
    ollamaInstances.remove(win.serverID, { host: i.host, port: i.port })
    if (selectedID === i.id) selectedID = ''
  }

  async function searchWithSudo() {
    if (await sudoPrompt.ask(win.serverID, 'sudo docker ps')) void find()
  }

  const errorText = (code: string) => t.errors[code as keyof typeof t.errors] ?? code
</script>

<div class="ollama">
  <nav class="sidebar" aria-label={o.instances}>
    <TitleBar bare />
    <div class="list">
      <span class="group">{o.instances}</span>
      {#each instances as i (i.id)}
        <div class="row" class:active={selected?.id === i.id}>
          <button
            class="item"
            aria-current={selected?.id === i.id ? 'true' : undefined}
            title="{i.name} · {o.source[i.source]} · {i.host}:{i.port}"
            onclick={() => select(i)}
          >
            <span class="dot" class:ok={!!i.version} class:bad={!!i.error}></span>
            <span class="name">{i.name}</span>
            <span class="port">:{i.port}</span>
          </button>
          {#if i.source === 'manual'}
            <button class="remove" aria-label={o.remove} title={o.remove} onclick={() => remove(i)}>
              <Icon name="close" size={11} strokeWidth={2.2} />
            </button>
          {/if}
        </div>
      {/each}
    </div>
    <div class="side-actions">
      <button class="side-btn" disabled={!connected} onclick={() => (adding = true)}>
        <Icon name="plus" size={13} strokeWidth={2.2} />
        {o.add}
      </button>
      <button class="side-btn" disabled={!connected || finding} onclick={() => void find()}>
        <span class:spin={finding}><Icon name="refresh" size={13} strokeWidth={2.2} /></span>
        {o.findAgain}
      </button>
    </div>
  </nav>

  <div class="main">
    <!-- Pointer handlers here only add window dragging, as on the title bar. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="toolbar" onpointerdown={ctx.startDrag} ondblclick={ctx.toggleMaximize}>
      <div class="head">
        {#if selected}
          <strong>{selected.name}</strong>
          <span class="meta">
            {o.source[selected.source]} · {selected.host}:{selected.port}{selected.version
              ? ` · v${selected.version}`
              : ''}
          </span>
        {:else}
          <strong>{o.title}</strong>
        {/if}
      </div>
      {#if selected && !selected.error}
        <div class="tabs" role="tablist">
          <button
            role="tab"
            aria-selected={tab === 'models'}
            class:active={tab === 'models'}
            onclick={() => (tab = 'models')}>{o.tabs.models}</button
          >
          <button
            role="tab"
            aria-selected={tab === 'playground'}
            class:active={tab === 'playground'}
            onclick={() => (tab = 'playground')}>{o.tabs.playground}</button
          >
        </div>
      {/if}
      <button
        class="tool"
        aria-label={o.helpLink}
        title={o.helpLink}
        onclick={() => (helpOpen = true)}
      >
        <Icon name="info" size={15} />
      </button>
    </div>

    {#if connected && found && found.docker === 'password'}
      <div class="note">
        <span>{o.dockerPassword}</span>
        <button class="btn" onclick={() => void searchWithSudo()}>{o.dockerSudo}</button>
      </div>
    {:else if connected && found && found.docker === 'denied'}
      <div class="note"><span>{o.dockerDenied}</span></div>
    {:else if connected && found && found.docker === 'error' && !error}
      <div class="note"><span>{o.dockerError}</span></div>
    {/if}
    {#if connected && error && found}
      <div class="note warn" role="alert">
        <span>{error}</span>
        <button class="btn" disabled={finding} onclick={() => void find()}>{o.findAgain}</button>
      </div>
    {/if}

    {#if pane === 'offline'}
      <Empty icon="server" title={o.offline} />
    {:else if pane === 'loading'}
      <LoadState
        serverID={win.serverID}
        {error}
        icon={mark}
        loading={o.finding}
        onretry={() => void find()}
      />
    {:else if pane === 'none' || !selected}
      <div class="none">
        <Empty icon={mark} title={o.none} hint={o.noneHint} />
        <button class="btn btn-primary" onclick={() => (adding = true)}>{o.add}</button>
      </div>
    {:else if pane === 'error'}
      <Empty icon="warning" title={errorText(selected.error ?? '')} />
    {:else}
      {#if tab === 'models'}
        <ModelsTable serverID={win.serverID} instance={selected} />
      {/if}
      <!-- Kept while the window is open, so a chat survives a look at Models. -->
      <div class="pane" hidden={tab !== 'playground'}>
        <Playground serverID={win.serverID} instance={selected} visible={tab === 'playground'} />
      </div>
    {/if}
  </div>
</div>

<AddInstanceDialog
  open={adding}
  serverID={win.serverID}
  onclose={() => (adding = false)}
  onadded={added}
/>

<Dialog open={helpOpen} title={o.helpLink} width={480} onclose={() => (helpOpen = false)}>
  <p class="help">{o.helpBody}</p>
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn btn-primary" onclick={() => (helpOpen = false)}
      >{t.help.close}</button
    >
  {/snippet}
</Dialog>

<style>
  .ollama {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .sidebar {
    width: var(--sidebar-w);
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
  }

  .list {
    flex: 1;
    min-height: 0;
    padding: 4px 10px 10px;
    display: flex;
    flex-direction: column;
    gap: 1px;
    overflow-y: auto;
  }

  .group {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-subtle);
    padding: 6px 8px 4px;
  }

  .row {
    display: flex;
    align-items: center;
    border-radius: var(--control-radius);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .row:hover:not(.active) {
    background: var(--row-hover);
  }

  .row.active {
    background: var(--sidebar-active);
  }

  .item {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 7px;
    text-align: start;
    border: 0;
    background: none;
    color: inherit;
    padding: 5px 8px;
  }

  .dot {
    width: 7px;
    height: 7px;
    flex-shrink: 0;
    border-radius: 50%;
    background: var(--fg-subtle);
  }

  .dot.ok {
    background: var(--ok);
  }

  .dot.bad {
    background: var(--warn);
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .port {
    margin-inline-start: auto;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .remove {
    display: flex;
    border: 0;
    background: none;
    padding: 4px 6px;
    color: var(--fg-subtle);
    visibility: hidden;
  }

  .row:hover .remove,
  .remove:focus-visible {
    visibility: visible;
  }

  .side-actions {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 8px 10px 12px;
    border-top: 1px solid var(--divider-soft);
  }

  .side-btn {
    display: flex;
    align-items: center;
    gap: 7px;
    border: 0;
    background: none;
    color: var(--fg-muted);
    padding: 5px 8px;
    border-radius: var(--control-radius);
    text-align: start;
  }

  .side-btn:hover:not(:disabled) {
    background: var(--row-hover);
  }

  .side-btn:disabled {
    opacity: 0.5;
  }

  .spin {
    display: flex;
    animation: spin 1s linear infinite;
  }

  @keyframes spin {
    to {
      rotate: 360deg;
    }
  }

  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--content-bg);
    border-inline-start: 1px solid var(--divider-soft);
  }

  .toolbar {
    height: var(--window-titlebar-h);
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 10px 0 14px;
    border-bottom: 1px solid var(--divider-soft);
  }

  .head {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: baseline;
    gap: 8px;
    overflow: hidden;
    white-space: nowrap;
  }

  .head strong {
    font-weight: 600;
  }

  .meta {
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--fg-subtle);
    font-size: var(--text-sm);
  }

  .tabs {
    display: flex;
    gap: 2px;
    padding: 2px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .tabs button {
    border: 0;
    background: none;
    color: var(--fg-muted);
    padding: 3px 10px;
    border-radius: calc(var(--control-radius) - 2px);
  }

  .tabs button.active {
    background: var(--content-bg);
    color: var(--fg);
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.12);
  }

  .tool {
    display: flex;
    border: 0;
    background: none;
    padding: 4px;
    color: var(--fg-muted);
    border-radius: var(--control-radius);
  }

  .tool:hover {
    background: var(--row-hover);
  }

  .note {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 14px;
    background: var(--fill-soft);
    border-bottom: 1px solid var(--divider-soft);
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .note span {
    flex: 1;
  }

  .note.warn {
    color: var(--danger);
  }

  .none {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding-bottom: 40px;
  }

  .pane {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .pane[hidden] {
    display: none;
  }

  .help {
    margin: 0;
    line-height: 1.5;
  }

  .spacer {
    flex: 1;
  }

  /* A narrow phone (ADR 0050): the instances as a row of chips above the
     content, their two actions beside, the content full width; the
     sidebar's column took half the screen. */
  :global([data-phone]:not([data-wide])) .ollama {
    flex-direction: column;
  }

  :global([data-phone]:not([data-wide])) .sidebar {
    width: auto;
  }

  :global([data-phone]:not([data-wide])) .sidebar :global(.titlebar),
  :global([data-phone]:not([data-wide])) .group {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .list {
    flex: none;
    flex-direction: row;
    gap: 6px;
    padding: 6px 12px 0;
    overflow-x: auto;
    overflow-y: hidden;
    scrollbar-width: none;
  }

  :global([data-phone]:not([data-wide])) .list:not(:has(.row)) {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .row {
    flex: none;
    min-height: 40px;
    padding-inline-end: 6px;
    border-radius: 999px;
    background: var(--fill-soft);
  }

  :global([data-phone]:not([data-wide])) .side-actions {
    flex-direction: row;
    gap: 8px;
    padding: 8px 12px;
    border-top: 0;
    border-bottom: 1px solid var(--divider-soft);
  }

  :global([data-phone]:not([data-wide])) .side-btn {
    min-height: 40px;
    padding: 6px 14px;
    border-radius: 999px;
    background: var(--fill-soft);
    color: var(--fg);
  }

  :global([data-phone]:not([data-wide])) .main {
    border-inline-start: 0;
  }

  /* With no instance picked the heading only repeated the app's name. */
  :global([data-phone]:not([data-wide])) .head:not(:has(.meta)) {
    visibility: hidden;
  }
</style>
