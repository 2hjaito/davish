<script lang="ts">
  // Sends one key in ~/.ssh to the phone that scans the code (ADR 0053).
  // Nothing leaves this computer until the person types the six digits the
  // phone shows; a second device on the same code ends it. The desktop build
  // loads this; the phone has the receiving side (KeyHandoffReceive).
  import { toUserError } from '../../lib/api/errors'
  import { onKeyx } from '../../lib/api/events'
  import type { LocalKey } from '../../lib/api/keys'
  import { keyxCancel, keyxConfirm, keyxOffer, keyxQR } from '../../lib/api/keyx'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'

  let { key, onclose }: { key: LocalKey; onclose: () => void } = $props()

  const l = t.keys.handoff
  type Step = 'starting' | 'qr' | 'confirm' | 'second' | 'sent' | 'ended'
  let step = $state<Step>('starting')
  let id = ''
  let qr = $state('')
  let expires = $state(0)
  let now = $state(Date.now())
  let device = $state('')
  let digits = $state('')
  let error = $state('')
  let reason = $state('')
  let busy = $state(false)

  const left = $derived(Math.max(0, Math.round((expires - now) / 1000)))

  $effect(() => {
    let live = true
    const offs = [
      onKeyx('keyx:claimed', (e) => {
        if (e.id !== id) return
        device = e.device ?? ''
        step = 'confirm'
      }),
      onKeyx('keyx:second', (e) => {
        if (e.id === id) step = 'second'
      }),
      onKeyx('keyx:sent', (e) => {
        if (e.id === id) step = 'sent'
      }),
      onKeyx('keyx:ended', (e) => {
        if (e.id !== id || step === 'sent' || step === 'second') return
        reason = e.reason ?? ''
        step = 'ended'
      }),
    ]
    const tick = setInterval(() => (now = Date.now()), 1000)
    void (async () => {
      try {
        const started = await keyxOffer(key.name)
        if (!live) return void keyxCancel(started.id)
        id = started.id
        expires = started.expires
        qr = await keyxQR(started.code)
        step = 'qr'
      } catch (e) {
        error = toUserError(e).message
        step = 'ended'
      }
    })()
    return () => {
      live = false
      clearInterval(tick)
      offs.forEach((off) => off())
      if (id && (step === 'qr' || step === 'confirm' || step === 'starting')) void keyxCancel(id)
    }
  })

  async function send(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      await keyxConfirm(id, digits)
    } catch (err) {
      const u = toUserError(err)
      // The tries are spent when the transfer ends; until then a wrong
      // code is INVALID_INPUT and the person can try again.
      error = u.code === 'INVALID_INPUT' ? l.wrongDigits : u.message
      digits = ''
    } finally {
      busy = false
    }
  }

  function endedText(r: string): string {
    if (r === 'expired') return l.ended.expired
    if (r === 'cancelled') return l.ended.cancelled
    if (r === 'too-many-tries') return l.ended.tooMany
    return l.ended.other
  }
</script>

<Dialog open title={l.title(key.name)} width={420} {onclose}>
  <p class="key mono">{key.name} · {key.fingerprint}</p>
  {#if step === 'starting'}
    <p class="muted">{l.starting}</p>
  {:else if step === 'qr'}
    <img class="qr" src={qr} alt={l.qrAlt} width="240" height="240" />
    <p>{l.scanHint}</p>
    <p class="muted">{l.expires(left)}</p>
  {:else if step === 'confirm'}
    <p>{l.claimed(device)}</p>
    <form id="keyx-send" onsubmit={(e) => void send(e)}>
      <label class="field">
        <span>{l.digits}</span>
        <!-- svelte-ignore a11y_autofocus -->
        <input
          class="input digits mono"
          inputmode="numeric"
          autocomplete="off"
          maxlength="7"
          autofocus
          bind:value={digits}
        />
      </label>
    </form>
    <p class="muted">{l.relay}</p>
    <p class="muted">{l.expires(left)}</p>
  {:else if step === 'second'}
    <p class="warn" role="alert"><Icon name="warning" size={15} /> {l.second}</p>
  {:else if step === 'sent'}
    <p class="ok" role="status">{l.sent(device)}</p>
  {:else}
    <p role="status">{error || endedText(reason)}</p>
  {/if}
  {#if error && step === 'confirm'}<p class="warn" role="alert">{error}</p>{/if}
  {#snippet footer()}
    <span class="spacer"></span>
    {#if step === 'confirm'}
      <button type="button" class="btn" onclick={onclose}>{t.common.cancel}</button>
      <button
        type="submit"
        form="keyx-send"
        class="btn btn-primary"
        disabled={busy || digits.replace(/\D/g, '').length !== 6}>{l.sendKey}</button
      >
    {:else if step === 'qr' || step === 'starting'}
      <button type="button" class="btn" onclick={onclose}>{t.common.cancel}</button>
    {:else}
      <button type="button" class="btn btn-primary" onclick={onclose}>{l.done}</button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .key {
    margin: 0 0 8px;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    overflow-wrap: anywhere;
  }

  .qr {
    display: block;
    margin: 4px auto 10px;
    border-radius: 10px;
    background: #fff;
    padding: 8px;
  }

  p {
    margin: 0 0 8px;
    line-height: 1.45;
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

  .digits {
    font-size: 22px;
    letter-spacing: 0.3em;
    text-align: center;
  }

  .spacer {
    flex: 1;
  }
</style>
