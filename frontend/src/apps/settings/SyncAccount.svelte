<script lang="ts">
  // The davish.app card of Settings → Account (docs/sync-spec.md 3.2, 4.3).
  // Loaded only when sync is available, so the first screen and everyone
  // without the beta carry none of it.
  import { untrack } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import { openURL } from '../../lib/api/runtime'
  import {
    onSyncStatus,
    syncCancelSignIn,
    syncRefresh,
    syncSignIn,
    syncSignOut,
    type SyncStatus,
  } from '../../lib/api/sync'
  import { t } from '../../lib/i18n'
  import SyncKeys from './SyncKeys.svelte'

  let { initial }: { initial: SyncStatus } = $props()

  // The card follows the backend from here on; initial is only the start.
  let status = $state<SyncStatus>(untrack(() => initial))
  let busy = $state(false)
  let failure = $state('')

  // Follow the backend, and read the account again when the card opens.
  $effect(() => {
    const off = onSyncStatus((s) => (status = s))
    if (untrack(() => initial.state) === 'signed-in') {
      void syncRefresh()
        .then((s) => (status = s))
        .catch(() => {})
    }
    return off
  })

  async function run(action: () => Promise<void>) {
    busy = true
    failure = ''
    try {
      await action()
    } catch (e) {
      failure = toUserError(e).message
    } finally {
      busy = false
    }
  }

  // Create and Sign in both go through the device flow; the website offers
  // both on its page, the hint only picks which form opens first.
  const signIn = (create: boolean) =>
    run(async () => {
      const s = await syncSignIn()
      status = s
      if (s.state === 'signing-in' && s.verifyUrl)
        openURL(create ? withSignup(s.verifyUrl) : s.verifyUrl)
    })

  function withSignup(url: string): string {
    const u = new URL(url)
    u.searchParams.set('signup', '1')
    return u.toString()
  }

  const errorText = $derived(
    status.error && status.error !== 'no_keychain' ? t.sync.errors[status.error] : '',
  )
</script>

<h3>{t.sync.title} <span class="badge">{t.sync.beta}</span></h3>
<div class="card">
  {#if status.state === 'signed-in'}
    <div class="row">
      <div class="who">
        <strong>{status.name || status.email}</strong>
        {#if status.email}<small>{t.sync.signedInAs(status.email)}</small>{/if}
        {#if status.devices}<small>{t.sync.devices(status.devices)}</small>{/if}
      </div>
      <button class="btn" disabled={busy} onclick={() => run(syncSignOut)}>{t.sync.signOut}</button>
    </div>
    {#if status.noKeychain}
      <div class="row"><small class="warn">{t.sync.noKeychain}</small></div>
    {/if}
  {:else if status.state === 'signing-in'}
    <div class="row column">
      <small>{t.sync.waiting}</small>
      <output class="code" aria-live="polite">{status.userCode}</output>
      <small>{t.sync.codeHint}</small>
      <div class="actions">
        <button class="btn" onclick={() => run(syncCancelSignIn)}>{t.common.cancel}</button>
        {#if status.verifyUrl}
          <button
            class="btn btn-primary"
            onclick={() => status.verifyUrl && openURL(status.verifyUrl)}
          >
            {t.sync.openAgain}
          </button>
        {/if}
      </div>
    </div>
  {:else}
    <div class="row column">
      <small>{t.sync.intro}</small>
      <div class="actions">
        <button class="btn" disabled={busy} onclick={() => signIn(true)}>{t.sync.create}</button>
        <button class="btn btn-primary" disabled={busy} onclick={() => signIn(false)}>
          {t.sync.signIn}
        </button>
      </div>
    </div>
  {/if}
  {#if errorText || failure}
    <div class="row"><small class="warn" role="alert">{failure || errorText}</small></div>
  {/if}
</div>
{#if status.state === 'signed-in'}
  <p class="intro">{t.sync.signOutHint}</p>
  <SyncKeys email={status.email} />
{/if}

<style>
  h3 {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 6px 0 -4px 12px;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--fg-muted);
  }

  .badge {
    padding: 0 6px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: var(--text-xxs);
  }

  .intro {
    margin: 0 12px;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .card {
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    padding: 0 14px;
    border-radius: 10px;
    background: var(--fill-soft);
  }

  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: 40px;
    padding: 9px 0;
  }

  .row + .row {
    border-top: 1px solid var(--divider-soft);
  }

  .row.column {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
  }

  .who {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .who strong {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .warn {
    color: var(--warn);
  }

  .code {
    align-self: center;
    padding: 6px 14px;
    border-radius: var(--control-radius);
    background: var(--content-bg);
    font-family: var(--font-mono);
    font-size: 22px;
    letter-spacing: 0.12em;
    user-select: all;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
