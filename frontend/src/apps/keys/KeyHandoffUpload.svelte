<script lang="ts">
  // Sends one key on this phone to a computer that shows a code in SSH keys
  // → Receive from phone (ADR 0058): scan, type the six digits the computer
  // shows, and only then is the key sealed for that computer and sent.
  // Only the phone build loads this; the computer has KeyHandoffAwait.
  import { toUserError } from '../../lib/api/errors'
  import { onKeyx } from '../../lib/api/events'
  import type { LocalKey } from '../../lib/api/keys'
  import { KEYX_UP_PREFIX, keyxCancel, keyxSendConfirm, keyxSendTo } from '../../lib/api/keyx'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'

  let { key, onclose }: { key: LocalKey; onclose: () => void } = $props()

  const m = t.mobile
  type Step = 'scan' | 'digits' | 'sent' | 'ended'
  let step = $state<Step>('scan')
  let id = ''
  let computer = $state('')
  let digits = $state('')
  let error = $state('')
  let message = $state('')
  let busy = $state(false)

  $effect(() => {
    const offs = [
      onKeyx('keyx:sent', (e) => {
        if (e.id === id) step = 'sent'
      }),
      onKeyx('keyx:ended', (e) => {
        if (e.id !== id || step === 'sent') return
        message =
          e.reason === 'expired'
            ? m.keyxSendExpired
            : e.reason === 'too-many-tries'
              ? m.keyxSendTooMany
              : m.keyxSendEnded
        step = 'ended'
      }),
    ]
    return () => {
      offs.forEach((off) => off())
      if (id && step === 'digits') void keyxCancel(id)
    }
  })

  async function scanned(base64: string) {
    let text: string
    try {
      text = atob(base64)
    } catch {
      text = ''
    }
    if (!text.startsWith(KEYX_UP_PREFIX)) {
      message = m.keyxNotSendCode
      step = 'ended'
      return
    }
    try {
      const r = await keyxSendTo(text, key.name)
      id = r.id
      computer = r.computer
      step = 'digits'
    } catch (e) {
      message = toUserError(e).message
      step = 'ended'
    }
  }

  async function send(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      await keyxSendConfirm(id, digits)
    } catch (err) {
      const u = toUserError(err)
      // The tries are spent when the transfer ends; until then a wrong
      // code is INVALID_INPUT and the person can try again.
      error = u.code === 'INVALID_INPUT' ? m.keyxWrongDigits : u.message
      digits = ''
    } finally {
      busy = false
    }
  }
</script>

{#if step === 'scan'}
  {#await import('../../mobile/Scanner.svelte') then s}
    <s.default
      onresult={(b) => void scanned(b)}
      {onclose}
      title={m.keyxSendTitle(key.name)}
      hint={m.keyxSendScanHint}
    />
  {/await}
{:else}
  <Dialog open title={m.keyxSendTitle(key.name)} width={380} {onclose}>
    {#if step === 'digits'}
      <p>{m.keyxTypeDigits(computer)}</p>
      <form id="keyx-up" onsubmit={(e) => void send(e)}>
        <!-- svelte-ignore a11y_autofocus -->
        <input
          class="input digits mono"
          aria-label={m.keyxDigitsLabel}
          inputmode="numeric"
          autocomplete="off"
          maxlength="7"
          autofocus
          bind:value={digits}
        />
      </form>
      {#if error}<p class="warn" role="alert">{error}</p>{/if}
      <p class="muted">{m.keyxSendRelay}</p>
    {:else if step === 'sent'}
      <p class="ok" role="status">{m.keyxSent(computer)}</p>
    {:else}
      <p role="status">{message}</p>
    {/if}
    {#snippet footer()}
      <span class="spacer"></span>
      {#if step === 'digits'}
        <button type="button" class="btn" onclick={onclose}>{t.common.cancel}</button>
        <button
          type="submit"
          form="keyx-up"
          class="btn btn-primary"
          disabled={busy || digits.replace(/\D/g, '').length !== 6}>{m.keyxSendKey}</button
        >
      {:else}
        <button type="button" class="btn btn-primary" onclick={onclose}>{m.done}</button>
      {/if}
    {/snippet}
  </Dialog>
{/if}

<style>
  p {
    margin: 0 0 8px;
    line-height: 1.45;
  }

  .digits {
    display: block;
    width: 100%;
    margin: 4px 0 10px;
    font-size: 22px;
    letter-spacing: 0.3em;
    text-align: center;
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
