<script lang="ts">
  // The owner reads a request (from the mailbox, a link or pasted), compares
  // the safety number with the person, then confirms the command that adds
  // the key (the app's confirmation shows it).
  import { untrack } from 'svelte'
  import { toUserError } from '../../lib/api/errors'
  import type { AccountAskView } from '../../lib/api/users'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { backend } from './backend'

  interface Props {
    open: boolean
    /** Requests that came by mailbox, offered first. */
    pending: string[]
    /** A request from a link, read at once. */
    initial: string
    busy: boolean
    onclose: () => void
    onapprove: (text: string, view: AccountAskView) => void
  }

  let { open, pending, initial, busy, onclose, onapprove }: Props = $props()
  const v = t.users.invite

  let text = $state('')
  let view = $state.raw<AccountAskView | null>(null)
  let error = $state('')
  let matched = $state(false)

  // Opening, or a new link, resets the dialog; what is typed later must
  // not (the body reads text, so it runs untracked).
  $effect(() => {
    if (!open) return
    const from = initial
    untrack(() => {
      text = from || pending[0] || ''
      view = null
      error = ''
      matched = false
      if (text) void read()
    })
  })

  async function read() {
    error = ''
    view = null
    matched = false
    try {
      view = await backend.usersOpenRequest(text.trim())
    } catch (e) {
      error = toUserError(e).message
    }
  }
</script>

<Dialog {open} title={v.approveTitle} width={500} {onclose}>
  {#if pending.length > 1}
    <div class="chips">
      {#each pending as p, i (p)}
        <button
          class="btn btn-sm"
          class:on={p === text}
          onclick={() => {
            text = p
            void read()
          }}>#{i + 1}</button
        >
      {/each}
    </div>
  {/if}
  <label class="field">
    <span>{v.pasteRequest}</span>
    <textarea class="input mono" rows="3" bind:value={text} spellcheck="false"></textarea>
  </label>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if view}
    <dl class="facts">
      <dt>{v.who}</dt>
      <dd>{view.ask.name || '—'}</dd>
      <dt>{v.account}</dt>
      <dd class="mono">{view.ask.user}</dd>
      <dt>{v.server}</dt>
      <dd>{view.serverName || view.ask.server}</dd>
      <dt>{v.key}</dt>
      <dd class="mono small">{view.fingerprint}</dd>
    </dl>
    <p class="label">{v.safety}</p>
    <p class="safety">{view.safety}</p>
    <p class="muted">{v.safetyHint}</p>
    <label class="check">
      <input type="checkbox" bind:checked={matched} />
      {v.safetyOk}
    </label>
  {/if}
  {#snippet footer()}
    <button type="button" class="btn" disabled={!text.trim() || busy} onclick={() => void read()}
      >{v.read}</button
    >
    <span class="spacer"></span>
    <button
      type="button"
      class="btn btn-primary"
      disabled={!view || !matched || busy}
      onclick={() => view && onapprove(text.trim(), view)}>{v.approve}</button
    >
  {/snippet}
</Dialog>

<style>
  .chips {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    margin-bottom: 8px;
  }
  .chips .on {
    font-weight: 600;
  }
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
  .small {
    font-size: var(--text-xs);
  }
  .error {
    color: var(--danger);
    font-size: var(--text-sm);
  }
  .check {
    display: flex;
    gap: 6px;
    align-items: center;
    font-size: var(--text-sm);
  }
  .spacer {
    flex: 1;
  }
</style>
