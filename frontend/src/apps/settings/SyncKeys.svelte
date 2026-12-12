<script lang="ts">
  // Turning sync on and unlocking it on this computer (spec 6.1, 6.2, 6.5).
  // Part of the lazily loaded davish.app card: nothing here loads without the
  // sync beta. The Emergency Kit is shown once and kept nowhere readable.
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import {
    syncKeysStatus,
    syncSaveKit,
    syncSetUp,
    syncUnlock,
    syncUnlockRecovery,
    type EmergencyKit,
    type KeysResult,
    type KeysState,
  } from '../../lib/api/sync'
  import { locale, t } from '../../lib/i18n'
  import SyncLink from './SyncLink.svelte'

  let { email = '' }: { email?: string } = $props()

  const k = t.sync.keys
  let keysState = $state<KeysState | ''>('')
  let kit = $state.raw<EmergencyKit | null>(null)
  let kept = $state(false)
  let setting = $state(false)
  let recovery = $state(false)
  let pass = $state('')
  let pass2 = $state('')
  let secret = $state('')
  let recoveryKey = $state('')
  let busy = $state(false)
  let error = $state('')
  let note = $state('')
  let copied = $state(false)

  $effect(() => {
    void run(syncKeysStatus)
  })

  function message(code: string): string {
    if (code in k.errors) return k.errors[code as keyof typeof k.errors]
    if (code in t.sync.errors) return t.sync.errors[code as keyof typeof t.sync.errors]
    return t.sync.errors.network
  }

  function apply(r: KeysResult) {
    if (r.error) {
      error = message(r.error)
      return
    }
    if (r.state) keysState = r.state
    if (r.kit) kit = r.kit
  }

  async function run(f: () => Promise<KeysResult>): Promise<boolean> {
    busy = true
    error = ''
    try {
      const r = await f()
      apply(r)
      return !r.error
    } catch (e) {
      error = toUserError(e).message
      return false
    } finally {
      busy = false
    }
  }

  async function setUp() {
    if (pass !== pass2) {
      error = k.mismatch
      return
    }
    if (await run(() => syncSetUp(pass))) {
      pass = pass2 = ''
      setting = false
    }
  }

  async function unlock() {
    const ok = await run(() =>
      recovery ? syncUnlockRecovery(recoveryKey) : syncUnlock(pass, secret),
    )
    if (ok) pass = secret = recoveryKey = ''
  }

  function kitText(kit: EmergencyKit): string {
    return [
      k.fileHead,
      k.fileMade(new Date().toLocaleString(locale), email),
      '',
      `${k.secretKey}: ${kit.secretKey}`,
      `${k.recoveryKey}: ${kit.recoveryKey}`,
      '',
      k.warning,
      k.fileKeep,
      '',
    ].join('\n')
  }

  async function copy() {
    if (kit)
      copied = await copyText(
        `${k.secretKey}: ${kit.secretKey}\n${k.recoveryKey}: ${kit.recoveryKey}`,
      )
  }

  async function save() {
    if (!kit) return
    try {
      const path = await syncSaveKit(k.saveTitle, kitText(kit))
      if (path) note = k.saved(path)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  function done() {
    kit = null
    kept = copied = false
    note = ''
  }
</script>

<h3>{k.title}</h3>
<div class="card">
  {#if kit}
    <div class="row column">
      <strong>{k.kitTitle}</strong>
      <small>{k.kitIntro}</small>
      <div class="key">
        <span>{k.secretKey}</span>
        <code class="selectable">{kit.secretKey}</code>
        <small>{k.secretKeyHint}</small>
      </div>
      <div class="key">
        <span>{k.recoveryKey}</span>
        <code class="selectable">{kit.recoveryKey}</code>
        <small>{k.recoveryKeyHint}</small>
      </div>
      <small class="warn">{k.warning}</small>
      <div class="actions">
        <button class="btn" onclick={() => void copy()}>{copied ? k.copied : k.copy}</button>
        <button class="btn" onclick={() => void save()}>{k.save}</button>
      </div>
      {#if note}<small>{note}</small>{/if}
      <label class="check">
        <input type="checkbox" bind:checked={kept} />
        <span>{k.confirm}</span>
      </label>
      <div class="actions">
        <button class="btn btn-primary" disabled={!kept} onclick={done}>{k.done}</button>
      </div>
    </div>
  {:else if keysState === 'none'}
    {#if setting}
      <form
        class="row column"
        onsubmit={(e) => {
          e.preventDefault()
          void setUp()
        }}
      >
        <label class="field">
          <span>{k.passphrase}</span>
          <input type="password" autocomplete="new-password" bind:value={pass} />
        </label>
        <label class="field">
          <span>{k.repeat}</span>
          <input type="password" autocomplete="new-password" bind:value={pass2} />
        </label>
        <small>{k.passphraseHint}</small>
        <small class="warn">{k.warning}</small>
        <div class="actions">
          <button type="button" class="btn" disabled={busy} onclick={() => (setting = false)}>
            {t.common.cancel}
          </button>
          <button type="submit" class="btn btn-primary" disabled={busy || !pass}>
            {busy ? k.working : k.create}
          </button>
        </div>
      </form>
    {:else}
      <div class="row column">
        <small>{k.noneIntro}</small>
        <div class="actions">
          <button class="btn btn-primary" onclick={() => (setting = true)}>{k.turnOn}</button>
        </div>
      </div>
    {/if}
  {:else if keysState === 'locked'}
    <form
      class="row column"
      onsubmit={(e) => {
        e.preventDefault()
        void unlock()
      }}
    >
      <small>{k.lockedIntro}</small>
      {#if recovery}
        <label class="field">
          <span>{k.recoveryKey}</span>
          <input
            class="mono"
            type="text"
            spellcheck="false"
            autocomplete="off"
            bind:value={recoveryKey}
          />
        </label>
      {:else}
        <label class="field">
          <span>{k.passphrase}</span>
          <input type="password" autocomplete="current-password" bind:value={pass} />
        </label>
        <label class="field">
          <span>{k.secretKey}</span>
          <input
            class="mono"
            type="text"
            spellcheck="false"
            autocomplete="off"
            placeholder="DK1-"
            bind:value={secret}
          />
        </label>
      {/if}
      <div class="actions">
        <button type="button" class="btn link" onclick={() => (recovery = !recovery)}>
          {recovery ? k.usePassphrase : k.useRecovery}
        </button>
        <span class="spacer"></span>
        <button type="submit" class="btn btn-primary" disabled={busy}>
          {busy ? k.working : k.unlock}
        </button>
      </div>
    </form>
  {:else if keysState === 'unlocked'}
    <div class="row column">
      <strong>{k.unlocked}</strong>
      <small>{k.unlockedHint}</small>
    </div>
  {/if}
  {#if error}
    <div class="row"><small class="warn" role="alert">{error}</small></div>
  {/if}
</div>

{#if keysState === 'unlocked' && !kit}
  <SyncLink />
{/if}

<style>
  h3 {
    margin: 6px 0 -4px 12px;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--fg-muted);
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

  small {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .warn {
    color: var(--warn);
  }

  .key {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .key span {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-muted);
  }

  code,
  .mono {
    font-family: var(--font-mono);
  }

  code {
    padding: 6px 10px;
    border-radius: var(--control-radius);
    background: var(--content-bg);
    font-size: var(--text-sm);
    overflow-wrap: anywhere;
  }

  .selectable {
    -webkit-user-select: all;
    user-select: all;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-sm);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 8px;
  }

  .link {
    background: none;
    color: var(--accent);
    padding-inline: 0;
  }

  .spacer {
    flex: 1;
  }
</style>
