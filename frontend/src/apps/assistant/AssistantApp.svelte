<script lang="ts">
  import { onDestroy, tick, untrack } from 'svelte'

  import type { AssistantInfo } from '../../lib/api/assistant'
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import { hasRuntime } from '../../lib/api/runtime'
  import { t } from '../../lib/i18n'
  import { openApp } from '../../lib/shell/menuModel.svelte'
  import { servers } from '../../lib/stores/servers.svelte'
  import { settings } from '../../lib/stores/settings.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { openTerminalAt } from '../../lib/wm/intents.svelte'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import MarkdownView from '../files/MarkdownView.svelte'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import { Conversation, oneLine, type Part } from './conversation.svelte'

  let { win }: AppProps = $props()
  const a = t.assistant

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(!hasRuntime || server?.state === 'connected')

  // Claude Code, as the backend found it; null while it looks.
  let info = $state<AssistantInfo | null>(null)
  let cliPath = $state(untrack(() => settings.assistantCli))

  async function find() {
    info = null
    info = await backend.find(settings.assistantCli).catch((e: unknown): AssistantInfo => ({
      path: '',
      version: '',
      problem: 'broken',
      detail: toUserError(e).message,
    }))
  }
  void find()

  function savePath() {
    settings.set('assistantCli', cliPath.trim())
    void find()
  }

  let chat = $state(new Conversation())
  let input = $state('')
  let starting = false
  let list = $state<HTMLElement>()
  let copied = $state<string | null>(null)

  $effect(() => backend.onEvent((e) => chat.apply(e)))

  // Follow the answer as it grows.
  $effect(() => {
    const last = chat.turns.at(-1)
    void last?.parts.length
    void chat.turns.length
    void tick().then(() => list?.scrollTo({ top: list.scrollHeight }))
  })

  async function ask(text: string) {
    text = text.trim()
    if (!text || chat.busy || starting || !connected) return
    input = ''
    chat.ask(text)
    try {
      if (!chat.session || chat.ended) {
        starting = true
        chat.session = await backend.start(win.serverID, settings.assistantCli)
      }
      await backend.send(chat.session, text)
    } catch (e) {
      chat.fail(toUserError(e).message)
    } finally {
      starting = false
    }
  }

  function stop() {
    chat.stop()
    if (chat.session) void backend.stop(chat.session)
  }

  function newChat() {
    if (chat.session && !chat.ended) void backend.stop(chat.session)
    chat = new Conversation()
  }

  onDestroy(() => {
    if (chat.session && !chat.ended) void backend.stop(chat.session)
  })

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault()
      void ask(input)
    }
  }

  async function copy(text: string) {
    if (await copyText(text)) {
      copied = text
      setTimeout(() => {
        if (copied === text) copied = null
      }, 1500)
    }
  }

  const toolLabel = (p: Extract<Part, { kind: 'tool' }>) =>
    (a.tools as Record<string, string>)[p.tool] ?? a.toolOther(p.tool)

  /** The arguments worth showing beside a tool: not the server, which is this one. */
  const toolArgs = (input: Record<string, unknown>) =>
    Object.entries(input)
      .filter(([k]) => k !== 'server')
      .map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      .join(', ')
</script>

<TitleBar>
  <span class="title">{server ? a.about(server.name) : win.title}</span>
  <button
    class="tool"
    aria-label={a.newChat}
    title={a.newChat}
    disabled={chat.turns.length === 0}
    onclick={newChat}
  >
    <Icon name="plus" size={15} strokeWidth={2.2} />
  </button>
</TitleBar>

{#snippet codeBlock(text: string)}
  {@const line = oneLine(text)}
  <div class="code">
    <pre>{text}</pre>
    <div class="code-tools">
      <button class="btn btn-sm" onclick={() => void copy(text)}>
        <Icon name={copied === text ? 'check' : 'copy'} size={12} />
        {copied === text ? a.copied : a.copy}
      </button>
      {#if line}
        <button class="btn btn-sm" onclick={() => openTerminalAt(win.serverID, undefined, line)}>
          <Icon name="terminal" size={12} />
          {t.common.runInTerminal}
        </button>
      {/if}
    </div>
  </div>
{/snippet}

<div class="body">
  {#if info === null}
    <Empty icon="zap" title={a.looking} />
  {:else if info.problem}
    <div class="setup">
      <Empty
        icon="warning"
        title={info.problem === 'notFound'
          ? a.notFound
          : info.problem === 'unsupported'
            ? a.unsupported
            : a.broken}
        hint={info.problem === 'notFound'
          ? a.notFoundHint
          : info.problem === 'unsupported'
            ? a.unsupportedHint
            : info.detail}
      />
      <label class="path">
        <span>{a.pathLabel}</span>
        <input
          class="input"
          bind:value={cliPath}
          placeholder="/usr/local/bin/claude"
          spellcheck="false"
          autocomplete="off"
        />
        <small>{a.pathHint}</small>
      </label>
      <button class="btn btn-primary" onclick={savePath}>{t.install.check}</button>
    </div>
  {:else}
    {#if !settings.assistantNoticeSeen}
      <div class="notice" role="note">
        <div>
          <strong>{a.noticeTitle}</strong>
          <p>{a.noticeBody}</p>
        </div>
        <button class="btn btn-sm" onclick={() => settings.set('assistantNoticeSeen', true)}
          >{a.noticeOk}</button
        >
      </div>
    {/if}

    <div class="list" bind:this={list} aria-live="polite">
      {#if chat.turns.length === 0}
        <div class="start">
          <Empty
            icon="zap"
            title={a.emptyTitle(server?.name ?? win.title)}
            hint={connected ? a.emptyHint : a.notConnected}
          />
          {#if connected}
            <div class="suggestions">
              {#each a.suggestions as s (s)}
                <button class="chip" onclick={() => void ask(s)}>{s}</button>
              {/each}
            </div>
          {/if}
        </div>
      {/if}
      {#each chat.turns as turn, i (i)}
        {#if turn.role === 'user'}
          <div class="turn user"><div class="bubble selectable">{turn.text}</div></div>
        {:else}
          <div class="turn assistant">
            {#each turn.parts as p, j (j)}
              {#if p.kind === 'tool'}
                <details class="step" class:failed={p.failed}>
                  <summary>
                    <span class="dot" class:busy={!p.done}></span>
                    <span class="what">{toolLabel(p)}</span>
                    {#if toolArgs(p.input)}<span class="args">{toolArgs(p.input)}</span>{/if}
                    <span class="state">
                      {!p.done ? a.toolRunning : p.failed ? a.toolFailed : ''}
                    </span>
                  </summary>
                  {#if p.result}<pre class="result selectable">{p.result}</pre>{/if}
                </details>
              {:else}
                <div class="answer selectable">
                  <MarkdownView text={p.text} code={codeBlock} />
                </div>
              {/if}
            {/each}
            {#if turn.busy && !turn.parts.some((p) => p.kind === 'text')}
              <p class="muted">{a.looking}</p>
            {/if}
            {#if turn.error}
              <p class="error selectable" role="alert">{turn.error}</p>
            {:else if turn.stopped}
              <p class="muted">{a.stopped}</p>
            {/if}
            {#if !turn.busy && turn.parts.some((p) => p.kind === 'tool')}
              <button class="plain" onclick={() => openApp('audit')}>{a.commandLog}</button>
            {/if}
          </div>
        {/if}
      {/each}
      {#if chat.ended && !chat.busy}
        <p class="muted ended">{a.ended}</p>
      {/if}
    </div>

    <div class="composer">
      <textarea
        class="input"
        rows="2"
        placeholder={a.placeholder}
        aria-label={a.placeholder}
        bind:value={input}
        {onkeydown}
        disabled={!connected}></textarea>
      {#if chat.busy}
        <button class="btn" onclick={stop}>
          <Icon name="stop" size={13} />
          {a.stop}
        </button>
      {:else}
        <button
          class="btn btn-primary"
          disabled={!input.trim() || !connected}
          onclick={() => void ask(input)}>{a.send}</button
        >
      {/if}
    </div>
    <p class="using">{a.using(info.version)}</p>
  {/if}
</div>

<style>
  .title {
    flex: 1;
    overflow: hidden;
    text-align: center;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .tool {
    display: flex;
    padding: 3px;
    border: 0;
    background: none;
    color: var(--fg-muted);
  }

  .tool:disabled {
    opacity: 0.4;
  }

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--content-bg);
  }

  .setup {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    margin: auto;
    padding: 20px;
    max-width: 420px;
  }

  .path {
    display: flex;
    flex-direction: column;
    gap: 4px;
    width: 100%;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .path small {
    color: var(--fg-subtle);
  }

  .notice {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin: 10px 14px 0;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--fill-soft);
    font-size: var(--text-sm);
  }

  .notice .btn {
    flex: none;
    white-space: nowrap;
  }

  .notice p {
    margin: 2px 0 0;
    color: var(--fg-muted);
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 12px 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .start {
    margin: auto 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }

  .suggestions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
  }

  .chip {
    padding: 5px 11px;
    border: 1px solid var(--divider);
    border-radius: 999px;
    background: var(--surface);
    color: var(--fg);
    font: inherit;
    font-size: var(--text-sm);
    cursor: pointer;
  }

  .chip:hover {
    border-color: var(--accent);
  }

  .turn {
    display: flex;
    flex-direction: column;
    max-width: 88%;
  }

  .turn.user {
    align-self: flex-end;
  }

  .turn.assistant {
    align-self: flex-start;
    gap: 6px;
    width: 88%;
  }

  .bubble {
    padding: 8px 12px;
    border-radius: 14px 14px 4px 14px;
    background: var(--accent);
    color: var(--fg-on-accent);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .answer {
    padding: 8px 12px;
    border-radius: 14px 14px 14px 4px;
    background: var(--fill-soft);
  }

  .step {
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .step summary {
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 2px 0;
    cursor: default;
    list-style: none;
  }

  .step summary::-webkit-details-marker {
    display: none;
  }

  .step summary::before {
    content: '›';
    width: 8px;
    color: var(--fg-subtle);
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .step[open] summary::before {
    transform: rotate(90deg);
  }

  .dot {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }

  .dot.busy {
    background: var(--warn);
  }

  .step.failed .dot {
    background: var(--danger);
  }

  .what {
    color: var(--fg);
  }

  .args {
    overflow: hidden;
    color: var(--fg-subtle);
    font-family: var(--font-mono);
    font-size: 0.92em;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .state {
    margin-inline-start: auto;
    color: var(--fg-subtle);
  }

  .result {
    max-height: 220px;
    margin: 4px 0 2px 15px;
    padding: 8px 10px;
    overflow: auto;
    border-radius: 8px;
    background: var(--chart-surface);
    box-shadow: inset 0 0 0 1px var(--divider-soft);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
  }

  .code {
    margin: 0 0 8px;
    border-radius: 8px;
    background: var(--chart-surface);
    box-shadow: inset 0 0 0 1px var(--divider-soft);
  }

  .code pre {
    margin: 0;
    padding: 8px 10px 4px;
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .code-tools {
    display: flex;
    justify-content: flex-end;
    gap: 6px;
    padding: 2px 6px 6px;
  }

  .code-tools .btn {
    display: flex;
    align-items: center;
    gap: 5px;
  }

  .plain {
    align-self: flex-start;
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: var(--text-xs);
    cursor: pointer;
  }

  .muted {
    margin: 0;
    color: var(--fg-subtle);
    font-size: var(--text-sm);
  }

  .ended {
    align-self: center;
  }

  .error {
    margin: 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .composer {
    display: flex;
    align-items: flex-end;
    gap: 8px;
    padding: 10px 14px 4px;
    border-top: 1px solid var(--divider-soft);
  }

  .composer .btn {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .composer textarea {
    flex: 1;
    resize: none;
    min-height: 44px;
    max-height: 160px;
    font: inherit;
  }

  .using {
    margin: 0;
    padding: 0 14px 8px;
    color: var(--fg-subtle);
    font-size: var(--text-xxs);
  }
</style>
