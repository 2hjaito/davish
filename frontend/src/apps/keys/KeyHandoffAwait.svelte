<script lang="ts">
  // Takes a key from a phone (ADR 0058): this computer shows a code, the
  // phone scans it and picks the key, this computer shows six digits for the
  // person to type on the phone, and the key arrives sealed for this
  // computer. A second device on the same code ends it. Desktop build only;
  // the phone has the sending side (KeyHandoffUpload).
  import { toUserError } from '../../lib/api/errors'
  import { onKeyx } from '../../lib/api/events'
  import type { LocalKey } from '../../lib/api/keys'
  import { keyxAwait, keyxCancel, keyxQR } from '../../lib/api/keyx'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'

  let {
    onclose,
    onreceived,
    onfile,
  }: {
    onclose: () => void
    onreceived: (k: LocalKey) => void
    /** Open a .davishkey file instead (no network needed). */
    onfile: () => void
  } = $props()

  const l = t.keys.handoff
  const r = t.keys.receive
  type Step = 'starting' | 'qr' | 'digits' | 'second' | 'received' | 'ended'
  let step = $state<Step>('starting')
  let id = ''
  let qr = $state('')
  let expires = $state(0)
  let now = $state(Date.now())
  let device = $state('')
  let digits = $state('')
  let received = $state<LocalKey | null>(null)
  let error = $state('')
  let reason = $state('')

  const left = $derived(Math.max(0, Math.round((expires - now) / 1000)))

  $effect(() => {
    let live = true
    const offs = [
      onKeyx('keyx:claimed', (e) => {
        if (e.id !== id) return
        device = e.device ?? ''
        digits = e.digits ?? ''
        step = 'digits'
      }),
      onKeyx('keyx:second', (e) => {
        if (e.id === id) step = 'second'
      }),
      onKeyx('keyx:received', (e) => {
        if (e.id !== id || !e.key) return
        received = e.key
        step = 'received'
        onreceived(e.key)
      }),
      onKeyx('keyx:ended', (e) => {
        if (e.id !== id || step === 'received' || step === 'second') return
        reason = e.reason ?? ''
        step = 'ended'
      }),
    ]
    const tick = setInterval(() => (now = Date.now()), 1000)
    void (async () => {
      try {
        const started = await keyxAwait()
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
      if (id && (step === 'qr' || step === 'digits' || step === 'starting')) void keyxCancel(id)
    }
  })

  function endedText(why: string): string {
    if (why === 'expired') return l.ended.expired
    if (why === 'cancelled') return l.ended.cancelled
    if (why === 'ended') return r.phoneEnded
    return r.failed
  }
</script>

<Dialog open title={r.title} width={420} {onclose}>
  {#if step === 'starting'}
    <p class="muted">{l.starting}</p>
  {:else if step === 'qr'}
    <img class="qr" src={qr} alt={l.qrAlt} width="240" height="240" />
    <p>{r.scanHint}</p>
    <p class="muted">{l.expires(left)}</p>
  {:else if step === 'digits'}
    <p>{r.claimed(device)}</p>
    <p class="digits mono" aria-live="polite">{digits.slice(0, 3)} {digits.slice(3)}</p>
    <p class="muted">{r.waiting}</p>
    <p class="muted">{r.relay}</p>
    <p class="muted">{l.expires(left)}</p>
  {:else if step === 'second'}
    <p class="warn" role="alert"><Icon name="warning" size={15} /> {r.second}</p>
  {:else if step === 'received' && received}
    <p class="ok" role="status">{r.received(received.name)}</p>
    <p class="key mono">{received.fingerprint}</p>
  {:else}
    <p role="status">{error || endedText(reason)}</p>
  {/if}
  {#snippet footer()}
    {#if step === 'qr' || step === 'starting' || step === 'ended'}
      <button type="button" class="btn" onclick={onfile}>{t.keys.sealed.orFile}</button>
    {/if}
    <span class="spacer"></span>
    {#if step === 'qr' || step === 'starting' || step === 'digits'}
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

  .digits {
    margin: 6px 0 12px;
    font-size: 34px;
    font-weight: 600;
    letter-spacing: 0.12em;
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
