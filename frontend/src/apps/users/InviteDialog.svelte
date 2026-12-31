<script lang="ts">
  // The owner's invitation to an account (ADR 0057 §3): a link, its QR
  // code and an email. Nothing secret is in it; the person's Davish makes
  // its own key and sends back the public half.
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import { openURL } from '../../lib/api/runtime'
  import type { AccountInvited } from '../../lib/api/users'
  import { t } from '../../lib/i18n'
  import { load } from '../../lib/stores/persist'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { backend } from './backend'

  interface Props {
    serverID: string
    serverName: string
    /** The account to invite to; null keeps the dialog closed. */
    user: string | null
    onclose: () => void
  }

  let { serverID, serverName, user, onclose }: Props = $props()
  const v = t.users.invite

  let invited = $state.raw<AccountInvited | null>(null)
  let qr = $state('')
  let error = $state('')
  let copied = $state(false)

  $effect(() => {
    const u = user
    invited = null
    qr = ''
    error = ''
    copied = false
    if (!u) return
    const owner = load('accessOwner', { name: '' }).name
    backend
      .usersInvite(serverID, u, owner)
      .then(async (inv) => {
        if (user !== u) return
        invited = inv
        qr = await backend.usersQR(inv.link).catch(() => '')
      })
      .catch((e: unknown) => (error = toUserError(e).message))
  })

  async function copy() {
    if (!invited) return
    await copyText(invited.link)
    copied = true
  }

  function email() {
    if (!invited || !user) return
    const subject = v.emailSubject(serverName)
    const body = v.emailBody(user, serverName, invited.link)
    openURL(`mailto:?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`)
  }
</script>

<Dialog open={user !== null} title={user ? v.title(user) : ''} width={480} {onclose}>
  <p class="muted">{v.body}</p>
  {#if error}
    <p class="error" role="alert">{error}</p>
  {:else if !invited}
    <p class="muted">{v.loading}</p>
  {:else}
    {#if qr}
      <img class="qr" src={qr} alt={v.qrHint} />
      <p class="muted small center">{v.qrHint}</p>
    {/if}
    <input class="input mono" readonly value={invited.link} aria-label={v.copy} />
  {/if}
  {#snippet footer()}
    <button type="button" class="btn" disabled={!invited} onclick={email}>{v.email}</button>
    <span class="spacer"></span>
    <button type="button" class="btn btn-primary" disabled={!invited} onclick={() => void copy()}
      >{copied ? v.copied : v.copy}</button
    >
  {/snippet}
</Dialog>

<style>
  .muted {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    margin: 0 0 10px;
  }
  .small {
    font-size: var(--text-xs);
  }
  .center {
    text-align: center;
  }
  .error {
    color: var(--danger);
    font-size: var(--text-sm);
  }
  .qr {
    display: block;
    width: 240px;
    max-width: 100%;
    margin: 0 auto 6px;
    image-rendering: pixelated;
  }
  .input {
    width: 100%;
    box-sizing: border-box;
  }
  .spacer {
    flex: 1;
  }
</style>
