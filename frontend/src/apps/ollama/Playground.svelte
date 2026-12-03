<script lang="ts">
  import { onDestroy, tick } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import type { OllamaChatEvent } from '../../lib/api/events'
  import type { ChatMessage, OllamaModel } from '../../lib/api/ollama'
  import { locale, t } from '../../lib/i18n'
  import { brandIcons } from '../../lib/ui/brandIcons'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { backend } from './backend'
  import { fences, instanceKey, splitThinking, tokensPerSecond, type ShownInstance } from './ollama'
  import { onInstanceChange, onShown } from './watch.svelte'

  interface Props {
    serverID: string
    instance: ShownInstance
    /** The pane is in front; the model list is read again each time it comes back. */
    visible: boolean
  }

  let { serverID, instance, visible }: Props = $props()
  const o = t.ollama
  const mark = brandIcons.ollama

  interface Turn {
    role: 'user' | 'assistant'
    content: string
    /** Reasoning the model sent apart from its reply. */
    thinking: string
    streaming: boolean
    stopped: boolean
    error: string
    tps: number | null
  }

  let models = $state.raw<OllamaModel[] | null>(null)
  let loadError = $state('')
  let model = $state('')
  let turns = $state<Turn[]>([])
  let input = $state('')
  let streamID = $state<string | null>(null)
  /** Events that came before the stream's ID did. */
  let early: OllamaChatEvent[] = []
  let waiting = false
  let list = $state<HTMLElement>()

  const busy = $derived(streamID !== null || turns.some((x) => x.streaming))

  async function loadModels() {
    const key = instanceKey(instance)
    const at = instance
    try {
      const all = await backend.models(serverID, at.host, at.port)
      if (key !== instanceKey(instance)) return
      models = all
      loadError = ''
      if (!all.some((m) => m.name === model)) {
        model = (all.find((m) => m.loaded) ?? all[0])?.name ?? ''
      }
    } catch (e) {
      if (key === instanceKey(instance)) loadError = toUserError(e).message
    }
  }

  // Another instance starts a new chat; the same one found again keeps it.
  onInstanceChange(
    () => instance,
    () => {
      newChat()
      models = null
      model = ''
      void loadModels()
    },
  )

  // A model pulled or deleted in Models shows here when the pane comes back.
  onShown(
    () => visible,
    () => void loadModels(),
  )

  function apply(e: OllamaChatEvent) {
    const last = turns.at(-1)
    if (!last || last.role !== 'assistant') return
    last.content += e.delta
    if (e.thinking) last.thinking += e.thinking
    if (!e.done) return
    last.streaming = false
    last.stopped = !!e.canceled
    if (e.error) {
      const known = t.errors[e.error.code as keyof typeof t.errors]
      last.error = known ? `${known} ${e.error.message}` : e.error.message
    }
    last.tps = tokensPerSecond(e.evalCount ?? 0, e.evalDurationNs ?? 0)
    streamID = null
  }

  $effect(() =>
    backend.onChat((e) => {
      if (waiting && streamID === null) {
        early.push(e)
        return
      }
      if (e.streamID === streamID) apply(e)
    }),
  )

  // Follow the reply as it grows.
  $effect(() => {
    const last = turns.at(-1)
    void last?.content
    void last?.thinking
    void turns.length
    void tick().then(() => list?.scrollTo({ top: list.scrollHeight }))
  })

  async function send() {
    const text = input.trim()
    if (!text || busy || !model) return
    const history: ChatMessage[] = turns
      .filter((x) => !x.error && x.content)
      .map((x) => ({
        role: x.role,
        content: x.role === 'assistant' ? splitThinking(x.content).answer : x.content,
      }))
    history.push({ role: 'user', content: text })
    turns.push(
      {
        role: 'user',
        content: text,
        thinking: '',
        streaming: false,
        stopped: false,
        error: '',
        tps: null,
      },
      {
        role: 'assistant',
        content: '',
        thinking: '',
        streaming: true,
        stopped: false,
        error: '',
        tps: null,
      },
    )
    input = ''
    waiting = true
    early = []
    try {
      const id = await backend.chat(serverID, instance.host, instance.port, model, history)
      streamID = id
      for (const e of early) if (e.streamID === id) apply(e)
    } catch (e) {
      const last = turns.at(-1)
      if (last) {
        last.streaming = false
        last.error = toUserError(e).message
      }
    } finally {
      waiting = false
      early = []
    }
  }

  function stop() {
    if (streamID) void backend.stopChat(streamID)
  }

  function newChat() {
    stop()
    streamID = null
    turns = []
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault()
      void send()
    }
  }

  onDestroy(stop)

  const tpsText = (n: number) => o.tokensPerSecond(n.toLocaleString(locale))
</script>

<div class="playground">
  <div class="bar">
    <label class="pick">
      <span>{o.model}</span>
      <select
        class="input"
        bind:value={model}
        disabled={!models?.length}
        onchange={() => newChat()}
      >
        {#each models ?? [] as m (m.name)}
          <option value={m.name}>{m.name}</option>
        {/each}
      </select>
    </label>
    <button class="btn" disabled={turns.length === 0} onclick={newChat}>
      <Icon name="plus" size={13} strokeWidth={2.2} />
      {o.newChat}
    </button>
  </div>

  {#if models === null}
    <Empty icon={loadError ? 'warning' : mark} title={loadError || o.loading} />
  {:else if models.length === 0}
    <Empty icon={mark} title={o.noModelsChat} />
  {:else}
    <div class="list" bind:this={list} aria-live="polite">
      {#if turns.length === 0}
        <Empty icon={mark} title={o.chatEmpty} />
      {/if}
      {#each turns as turn, i (i)}
        {#if turn.role === 'user'}
          <div class="turn user">
            <div class="bubble" aria-label={o.you}>{turn.content}</div>
          </div>
        {:else}
          {@const split = splitThinking(turn.content)}
          {@const thinking = turn.thinking || split.thinking}
          <div class="turn assistant">
            {#if thinking}
              <details class="thinking">
                <summary>{o.thinking}</summary>
                <p>{thinking}</p>
              </details>
            {/if}
            {#if turn.streaming && !split.answer && !thinking}
              <p class="muted">{o.loadingModel}</p>
            {/if}
            {#if split.answer}
              <div class="answer">
                {#each fences(split.answer) as part, j (j)}
                  {#if part.code}
                    <pre class="code">{part.text}</pre>
                  {:else}
                    <span class="prose">{part.text}</span>
                  {/if}
                {/each}
              </div>
            {/if}
            {#if turn.error}
              <p class="error" role="alert">{turn.error}</p>
            {:else if turn.stopped}
              <p class="muted">{o.stopped}</p>
            {:else if turn.tps !== null}
              <p class="muted">{tpsText(turn.tps)}</p>
            {/if}
          </div>
        {/if}
      {/each}
    </div>

    <div class="composer">
      <textarea
        class="input"
        rows="2"
        placeholder={o.placeholder}
        aria-label={o.placeholder}
        bind:value={input}
        {onkeydown}
        disabled={!model}></textarea>
      {#if busy}
        <button class="btn" onclick={stop}>
          <Icon name="stop" size={13} />
          {o.stop}
        </button>
      {:else}
        <button
          class="btn btn-primary"
          disabled={!input.trim() || !model}
          onclick={() => void send()}
        >
          {o.send}
        </button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .playground {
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

  .pick {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .pick select {
    max-width: 320px;
  }

  .bar .btn,
  .composer .btn {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 8px 16px 12px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .turn {
    display: flex;
    flex-direction: column;
    max-width: 85%;
  }

  .turn.user {
    align-self: flex-end;
  }

  .turn.assistant {
    align-self: flex-start;
    gap: 6px;
  }

  .bubble {
    padding: 8px 12px;
    border-radius: 14px 14px 4px 14px;
    background: var(--accent);
    color: var(--fg-on-accent);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
  }

  .answer {
    padding: 8px 12px;
    border-radius: 14px 14px 14px 4px;
    background: var(--fill-soft);
    user-select: text;
  }

  .prose {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .code {
    margin: 6px 0;
    padding: 8px 10px;
    border-radius: 8px;
    background: var(--chart-surface);
    box-shadow: inset 0 0 0 1px var(--divider-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre;
    overflow-x: auto;
    user-select: text;
  }

  .thinking {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .thinking summary {
    cursor: default;
  }

  .thinking p {
    margin: 4px 0 0;
    padding-inline-start: 10px;
    border-inline-start: 2px solid var(--divider);
    white-space: pre-wrap;
    user-select: text;
  }

  .muted {
    margin: 0;
    color: var(--fg-subtle);
    font-size: var(--text-sm);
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
    padding: 10px 14px 12px;
    border-top: 1px solid var(--divider-soft);
  }

  .composer textarea {
    flex: 1;
    resize: none;
    min-height: 44px;
    max-height: 160px;
    font: inherit;
  }
</style>
