<script lang="ts">
  // The invited person's side (ADR 0057 §3): read the invitation, compare
  // the safety number, join (Davish makes a key here and sends only its
  // public half), and, without a mailbox, send the request and paste the
  // reply by hand.
  import { copyText } from '../../lib/api/clipboard'
  import { untrack } from 'svelte'
  import { toUserError } from '../../lib/api/errors'
  import type { AccountInviteView, Joined } from '../../lib/api/users'
  import { t } from '../../lib/i18n'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { backend } from './backend'

  interface Props {
    open: boolean
    /** An invitation from a link, read at once. */
    initial: string
    onclose: () => void
    /** The server was added; the app may show it. */
    onjoined: (serverID: string) => void
  }

  let { open, initial, onclose, onjoined }: Props = $props()
  const v = t.users.invite

  let text = $state('')
  let view = $state.raw<AccountInviteView | null>(null)
  let name = $state(load('accessOwner', { name: '' }).name)
  let joined = $state.raw<Joined | null>(null)
  let reply = $state('')
  let error = $state('')
  let busy = $state(false)
  let done = $state('')
  let copied = $state(false)

  // Opening, or a new link, resets the dialog; what is typed later must
  // not (the body reads text, so it runs untracked).
  $effect(() => {
    if (!open) return
    const from = initial
    untrack(() => {
      text = from
      view = null
      joined = null
      reply = ''
      error = ''
      done = ''
      copied = false
      if (text) void read()
    })
  })

  async function read() {
    error = ''
    view = null
    try {
      view = await backend.usersPreviewInvite(text.trim())
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function join() {
    busy = true
    error = ''
    try {
      save('accessOwner', { name })
      joined = await backend.usersAcceptInvite(text.trim(), name.trim())
      await servers.reload()
      onjoined(joined.server.id)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  async function finish() {
    if (!joined) return
    busy = true
    error = ''
    try {
      await backend.usersAnswer(joined.server.id, reply.trim())
      done = v.joinedDone(joined.server.name)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }
</script>

<Dialog {open} title={v.joinTitle} width={500} {onclose}>
  {#if !joined}
    <label class="field">
      <span>{v.pasteInvite}</span>
      <textarea class="input mono" rows="3" bind:value={text} spellcheck="false"></textarea>
    </label>
    {#if view}
      <dl class="facts">
        <dt>{v.server}</dt>
        <dd>
          {view.invite.name} <span class="mono muted">{view.invite.host}:{view.invite.port}</span>
        </dd>
        <dt>{v.account}</dt>
        <dd class="mono">{view.invite.user}</dd>
        <dt>{v.who}</dt>
        <dd>{view.invite.ownerName || '—'}</dd>
      </dl>
      <p class="label">{v.safety}</p>
      <p class="safety">{view.safety}</p>
      <p class="muted">{v.joinBody}</p>
      <label class="field">
        <span>{v.yourName}</span>
        <input class="input" bind:value={name} maxlength="64" />
      </label>
    {/if}
  {:else if done}
    <p role="status">{done}</p>
  {:else if joined.asked.sent}
    <p role="status">{v.joinSent}</p>
  {:else}
    <p>{v.joinCopy}</p>
    <textarea class="input mono" rows="3" readonly value={joined.asked.request}></textarea>
    <button
      class="btn btn-sm"
      onclick={async () => {
        if (joined) await copyText(joined.asked.request)
        copied = true
      }}>{copied ? v.copied : v.copyText}</button
    >
    <label class="field">
      <span>{v.pasteReply}</span>
      <textarea class="input mono" rows="2" bind:value={reply} spellcheck="false"></textarea>
    </label>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet footer()}
    {#if !joined}
      <button type="button" class="btn" disabled={!text.trim() || busy} onclick={() => void read()}
        >{v.read}</button
      >
      <span class="spacer"></span>
      <button
        type="button"
        class="btn btn-primary"
        disabled={!view || !name.trim() || busy}
        onclick={() => void join()}>{v.joinAction}</button
      >
    {:else if !done && !joined.asked.sent}
      <span class="spacer"></span>
      <button
        type="button"
        class="btn btn-primary"
        disabled={!reply.trim() || busy}
        onclick={() => void finish()}>{v.finish}</button
      >
    {:else}
      <span class="spacer"></span>
      <button type="button" class="btn btn-primary" onclick={onclose}>{v.finish}</button>
    {/if}
  {/snippet}
</Dialog>

<style>
  textarea {
    width: 100%;
    box-sizing: border-box;
  }
  .facts {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 4px 12px;
    margin: 10px 0;
    font-size: var(--text-sm);
  }
  .facts dt {
    color: var(--fg-muted);
  }
  .facts dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .label {
    margin: 8px 0 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }
  .safety {
    margin: 2px 0 6px;
    font-family: var(--font-mono);
    font-size: var(--text-lg);
    letter-spacing: 0.08em;
  }
  .muted {
    color: var(--fg-muted);
    font-size: var(--text-xs);
    margin: 0 0 8px;
  }
  .error {
    color: var(--danger);
    font-size: var(--text-sm);
  }
  .spacer {
    flex: 1;
  }
</style>
