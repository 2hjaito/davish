<script lang="ts">
  import { t } from '../i18n'
  import { servers } from '../stores/servers.svelte'
  import Dialog from '../ui/Dialog.svelte'

  // A question a server asks during login: a one-time code, a Duo choice
  // (keyboard-interactive, ADR 0059). The server's words are shown apart
  // from Davish's, under its name, since a server could word a question to
  // look like Davish asking for something else.
  const prompt = $derived(servers.loginPrompts[0] ?? null)
  const name = $derived(
    servers.list.find((s) => s.id === prompt?.serverID)?.name ?? prompt?.host ?? '',
  )
  let answers = $state<string[]>([])
  let sending = $state(false)

  // Fresh, empty fields for every question; answers are not kept.
  $effect(() => {
    answers = (prompt?.questions ?? []).map(() => '')
    sending = false
  })

  const codeLike = /code|otp|token|passcode|pin\b/i

  async function send(e: SubmitEvent) {
    e.preventDefault()
    if (!prompt || sending) return
    sending = true
    const a = answers
    answers = []
    await servers.answerLoginPrompt(a)
  }
</script>

<Dialog
  open={prompt !== null}
  title={t.loginPrompt.title}
  onclose={() => void servers.cancelLoginPrompt()}
  width={440}
>
  {#if prompt}
    <p class="body">{t.loginPrompt.body(name, prompt.host)}</p>
    <form id="login-prompt" onsubmit={send}>
      <fieldset class="server">
        <legend>{t.loginPrompt.fromServer}</legend>
        {#if prompt.name || prompt.instruction}
          <pre class="said selectable">{[prompt.name, prompt.instruction]
              .filter(Boolean)
              .join('\n')}</pre>
        {/if}
        {#each prompt.questions as q, i (i)}
          <label class="field">
            <span class="q">{q.text}</span>
            <!-- svelte-ignore a11y_autofocus -->
            <input
              class="input"
              class:code={codeLike.test(q.text)}
              type={q.echo ? 'text' : 'password'}
              bind:value={answers[i]}
              autofocus={i === 0}
              autocomplete={codeLike.test(q.text) ? 'one-time-code' : 'off'}
              inputmode={codeLike.test(q.text) ? 'numeric' : undefined}
              autocapitalize="off"
              spellcheck="false"
            />
          </label>
        {/each}
      </fieldset>
    </form>
    <p class="note">{t.loginPrompt.note}</p>
  {/if}

  {#snippet footer()}
    <button class="btn" type="button" onclick={() => void servers.cancelLoginPrompt()}
      >{t.loginPrompt.cancel}</button
    >
    <button class="btn btn-primary" type="submit" form="login-prompt" disabled={sending}
      >{t.loginPrompt.send}</button
    >
  {/snippet}
</Dialog>

<style>
  .body {
    margin: 0 0 12px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
    line-height: 1.5;
  }

  .server {
    margin: 0 0 12px;
    padding: 8px 12px 12px;
    border: 1px solid var(--divider);
    border-radius: var(--control-radius);
    min-width: 0;
  }

  legend {
    padding: 0 4px;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .said {
    margin: 0 0 8px;
    max-height: 120px;
    overflow: auto;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    word-break: break-word;
  }

  .field {
    margin-top: 8px;
  }

  .field > .q {
    font-weight: 400;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    word-break: break-word;
  }

  /* A code field reads like one: large, spaced characters. Any length
     still fits, since the server never says how long the code is. */
  .input.code {
    padding: 8px 12px;
    font-family: var(--font-mono);
    font-size: var(--text-lg);
    letter-spacing: 0.3em;
    text-align: center;
  }

  .note {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }
</style>
