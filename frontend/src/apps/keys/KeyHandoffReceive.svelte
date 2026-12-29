<script lang="ts">
  // Takes a key from the computer that shows a code in SSH keys → Send to
  // phone (ADR 0053): scan, show the six digits for the person to type
  // there, and import the key once it arrives, sealed for this phone. Only
  // the phone build loads this.
  import { toUserError } from '../../lib/api/errors'
  import { onKeyx } from '../../lib/api/events'
  import type { LocalKey } from '../../lib/api/keys'
  import { KEYX_PREFIX, keyxCancel, keyxReceive } from '../../lib/api/keyx'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'

  let {
    onreceived,
    text = false,
  }: {
    onreceived: (k: LocalKey) => void
    /** A button with its words (the server form), not the toolbar's icon. */
    text?: boolean
  } = $props()

  const m = t.mobile
  type Step = 'closed' | 'scan' | 'digits' | 'done' | 'ended'
  let step = $state<Step>('closed')
  let id = ''
  let digits = $state('')
  let computer = $state('')
  let received = $state<LocalKey | null>(null)
  let message = $state('')

  $effect(() => {
    const offs = [
      onKeyx('keyx:received', (e) => {
        if (e.id !== id || !e.key) return
        received = e.key
        step = 'done'
        onreceived(e.key)
      }),
      onKeyx('keyx:ended', (e) => {
        if (e.id !== id || step === 'done') return
        message = e.reason === 'expired' ? m.keyxExpired : m.keyxEnded
        step = 'ended'
      }),
    ]
    return () => offs.forEach((off) => off())
  })

  async function scanned(base64: string) {
    let text: string
    try {
      text = atob(base64)
    } catch {
      text = ''
    }
    if (!text.startsWith(KEYX_PREFIX)) {
      message = m.keyxNotKeyCode
      step = 'ended'
      return
    }
    try {
      const r = await keyxReceive(text)
      id = r.id
      digits = r.digits
      computer = r.computer
      step = 'digits'
    } catch (e) {
      message = toUserError(e).message
      step = 'ended'
    }
  }

  function close() {
    if (step === 'digits' && id) void keyxCancel(id)
    step = 'closed'
    id = ''
  }
</script>

{#if text}
  <button
    type="button"
    class="btn"
    onclick={() => ((message = ''), (received = null), (step = 'scan'))}>{m.keyxReceive}</button
  >
{:else}
  <button
    class="tool"
    aria-label={m.keyxReceive}
    title={m.keyxReceive}
    onclick={() => ((message = ''), (received = null), (step = 'scan'))}
  >
    <Icon name="camera" size={15} strokeWidth={2.2} />
  </button>
{/if}

{#if step === 'scan'}
  {#await import('../../mobile/Scanner.svelte') then s}
    <s.default
      onresult={(b) => void scanned(b)}
      onclose={close}
      title={m.keyxReceiveTitle}
      hint={m.keyxScanHint}
    />
  {/await}
{:else if step !== 'closed'}
  <Dialog open title={m.keyxReceiveTitle} width={380} onclose={close}>
    {#if step === 'digits'}
      <p>{m.keyxShowDigits(computer)}</p>
      <p class="digits mono" aria-live="polite">{digits.slice(0, 3)} {digits.slice(3)}</p>
      <p class="muted">{m.keyxWaiting}</p>
      <p class="muted">{m.keyxRelay}</p>
    {:else if step === 'done' && received}
      <p class="ok" role="status">{m.keyxReceived(received.name)}</p>
    {:else}
      <p role="status">{message}</p>
    {/if}
    {#snippet footer()}
      <span class="spacer"></span>
      <button type="button" class="btn" class:btn-primary={step !== 'digits'} onclick={close}
        >{step === 'digits' ? t.common.cancel : m.done}</button
      >
    {/snippet}
  </Dialog>
{/if}

<style>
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

  .ok {
    color: var(--ok);
  }

  .spacer {
    flex: 1;
  }
</style>
