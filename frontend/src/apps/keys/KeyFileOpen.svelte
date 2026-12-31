<script lang="ts">
  // Opens a .davishkey file (ADR 0058) with the six words the other device
  // showed, and adds the key to the keys. A word not in the list is caught
  // before any try is spent; five wrong codes end it for this file until
  // the app restarts. Davish does not delete the file: the person is told
  // to.
  import { toUserError } from '../../lib/api/errors'
  import { keyfileOpen, type KeyfileInfo, type KeyfileProblem } from '../../lib/api/keyfile'
  import type { LocalKey } from '../../lib/api/keys'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'

  let {
    info,
    onclose,
    onimported,
  }: { info: KeyfileInfo; onclose: () => void; onimported: (k: LocalKey) => void } = $props()

  const f = t.keys.sealed
  let code = $state('')
  let busy = $state(false)
  let message = $state('')
  let spent = $state(false)
  let opened = $state<LocalKey | null>(null)

  function say(p: KeyfileProblem, left = 0, word = ''): string {
    switch (p) {
      case 'wrong-code':
        return f.wrongCode(left)
      case 'unknown-word':
        return f.unknownWord(word)
      case 'length':
        return f.length
      case 'too-many':
        return f.tooMany
      case 'weak':
        return f.weak
      default:
        return f.notSealed
    }
  }

  async function open(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    message = ''
    try {
      const r = await keyfileOpen(info.data, code)
      if (r.key) {
        opened = r.key
        onimported(r.key)
      } else {
        message = say(r.problem, r.left, r.word)
        spent = r.problem === 'too-many'
      }
    } catch (err) {
      message = toUserError(err).message
    } finally {
      busy = false
    }
  }

  const words = $derived(
    code
      .trim()
      .split(/[\s,;.]+/)
      .filter(Boolean).length,
  )
</script>

<Dialog open title={f.openTitle} width={440} {onclose}>
  {#if info.problem}
    <p class="name mono">{info.file}</p>
    <p class="warn" role="alert">{say(info.problem)}</p>
  {:else if opened}
    <p class="ok" role="status">{f.opened(opened.name)}</p>
    <p class="name mono">{opened.fingerprint}</p>
    <p class="muted">{f.openedHint}</p>
  {:else}
    {#if info.file}<p class="name mono">{info.file}</p>{/if}
    <p>{f.openIntro}</p>
    <p class="name mono">{info.fingerprint}</p>
    <form id="keyfile-open" onsubmit={(e) => void open(e)}>
      <!-- svelte-ignore a11y_autofocus -->
      <textarea
        class="input code mono"
        aria-label={f.codeLabel}
        placeholder={f.codePlaceholder}
        rows="2"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        autofocus
        disabled={spent}
        bind:value={code}
        onkeydown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey) {
            e.preventDefault()
            e.currentTarget.form?.requestSubmit()
          }
        }}></textarea>
    </form>
    {#if message}<p class="warn" role="alert">{message}</p>{/if}
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    {#if info.problem || opened || spent}
      <button type="button" class="btn btn-primary" onclick={onclose}>{t.keys.handoff.done}</button>
    {:else}
      <button type="button" class="btn" onclick={onclose}>{t.common.cancel}</button>
      <button
        type="submit"
        form="keyfile-open"
        class="btn btn-primary"
        disabled={busy || words !== 6}>{busy ? f.opening : f.openButton}</button
      >
    {/if}
  {/snippet}
</Dialog>

<style>
  p {
    margin: 0 0 8px;
    line-height: 1.45;
  }

  .name {
    font-size: var(--text-xs);
    color: var(--fg-muted);
    overflow-wrap: anywhere;
  }

  .code {
    display: block;
    width: 100%;
    margin: 4px 0 10px;
    resize: none;
    font-size: var(--text-md);
  }

  .muted {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .warn {
    color: var(--danger);
  }

  .ok {
    color: var(--ok);
  }

  .spacer {
    flex: 1;
  }
</style>
