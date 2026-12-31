<script lang="ts">
  // The computers signed in to the account, signing one out, and changing the
  // account's keys afterwards (spec 6.2–6.4). Part of the lazily loaded
  // davish.app card.
  import { age } from '../../lib/age'
  import { toUserError } from '../../lib/api/errors'
  import {
    syncDevices,
    syncRekey,
    syncRevokeDevice,
    syncShowSystems,
    type Device,
    type EmergencyKit,
    type KeysError,
  } from '../../lib/api/sync'
  import { locale, t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import OsIcon from '../../lib/ui/OsIcon.svelte'
  import { maskName } from './maskName'
  import SyncKit from './SyncKit.svelte'

  let { email = '', canRekey = false }: { email?: string; canRekey?: boolean } = $props()

  const d = t.sync.deviceList
  const k = t.sync.keys
  let devices = $state.raw<Device[]>([])
  let loaded = $state(false)
  let now = $state(Date.now())
  let error = $state('')
  // Server names are masked until asked for: this screen gets shown and shared.
  let names = $state(false)
  const anyServers = $derived(devices.some((dev) => dev.servers?.length))

  // Letting davish.app show the types of system: off until turned on here.
  let systems = $state(false)
  let systemsBusy = $state(false)
  let systemsLater = $state(false)

  // Signing a computer out.
  let revoking = $state.raw<Device | null>(null)
  let revokeBusy = $state(false)
  let revokeError = $state('')

  // Changing the keys; revoked names the computer just signed out, if any.
  let rekeying = $state(false)
  let revoked = $state('')
  let pass = $state('')
  let secret = $state('')
  let needSecret = $state(false)
  let rekeyBusy = $state(false)
  let rekeyError = $state('')
  let kit = $state.raw<EmergencyKit | null>(null)

  $effect(() => {
    void load()
  })

  function message(code: KeysError | string): string {
    if (code in k.errors) return k.errors[code as keyof typeof k.errors]
    if (code in t.sync.errors) return t.sync.errors[code as keyof typeof t.sync.errors]
    return t.sync.errors.network
  }

  async function load() {
    try {
      const r = await syncDevices()
      devices = r.devices ?? []
      systems = r.showsSystems ?? false
      now = Date.now()
      error = r.error ? message(r.error) : ''
    } catch (e) {
      error = toUserError(e).message
    } finally {
      loaded = true
    }
  }

  const osName: Record<string, string> = {
    darwin: 'macOS',
    windows: 'Windows',
    linux: 'Linux',
    ios: 'iOS',
    android: 'Android',
  }

  function seen(at: string): string {
    if (!at) return ''
    const when = new Date(at)
    return Number.isNaN(when.getTime())
      ? ''
      : d.lastSeen(when.toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' }))
  }

  function detail(dev: Device): string {
    return [
      osName[dev.os] ?? dev.os,
      dev.appVersion && `Davish ${dev.appVersion}`,
      seen(dev.lastSeenAt),
    ]
      .filter(Boolean)
      .join(' · ')
  }

  async function showSystems(on: boolean) {
    systems = on
    systemsBusy = true
    systemsLater = false
    try {
      systemsLater = !!(await syncShowSystems(on))
    } catch (e) {
      systems = !on
      error = toUserError(e).message
    } finally {
      systemsBusy = false
    }
  }

  async function revoke() {
    if (!revoking) return
    revokeBusy = true
    revokeError = ''
    try {
      const code = await syncRevokeDevice(revoking.id)
      if (code) {
        revokeError = message(code)
        return
      }
      const name = revoking.name
      revoking = null
      await load()
      if (canRekey) openRekey(name)
    } catch (e) {
      revokeError = toUserError(e).message
    } finally {
      revokeBusy = false
    }
  }

  function openRekey(after = '') {
    revoked = after
    pass = secret = rekeyError = ''
    needSecret = false
    kit = null
    rekeying = true
  }

  function closeRekey() {
    if (rekeyBusy || kit) return // the kit is shown once: closed with Done only
    rekeying = false
  }

  async function rekey() {
    rekeyBusy = true
    rekeyError = ''
    try {
      const r = await syncRekey(pass, needSecret ? secret : '')
      if (r.error) {
        if (r.error === 'secret_key_needed') needSecret = true
        rekeyError = message(r.error)
        return
      }
      pass = secret = ''
      kit = r.kit ?? null
    } catch (e) {
      rekeyError = toUserError(e).message
    } finally {
      rekeyBusy = false
    }
  }
</script>

<div class="head">
  <h3>{d.title}</h3>
  {#if anyServers}
    <button class="link" aria-pressed={names} onclick={() => (names = !names)}
      >{names ? d.hideNames : d.showNames}</button
    >
  {/if}
</div>
<div class="card">
  {#each devices as dev (dev.id)}
    <div class="row" class:gone={dev.revoked}>
      <div class="who">
        <strong>
          {dev.name}
          {#if dev.current}<span class="tag">{d.thisComputer}</span>{/if}
          {#if dev.revoked}<span class="tag">{d.revoked}</span>{/if}
        </strong>
        <small>{detail(dev)}</small>
      </div>
      {#if !dev.revoked && !dev.current}
        <button class="btn" onclick={() => ((revoking = dev), (revokeError = ''))}
          >{d.revoke}</button
        >
      {/if}
    </div>
    {#if dev.servers?.length}
      <ul class="servers" aria-label={d.serversOf(dev.name)}>
        {#each dev.servers as s (s.id)}
          <li>
            <OsIcon distro={s.distro} size={18} />
            <span class="name">{names ? s.name : maskName(s.name)}</span>
            <small title={new Date(s.at).toLocaleString(locale)}>{age(s.at, now, locale)}</small>
          </li>
        {/each}
      </ul>
    {/if}
  {:else}
    {#if loaded && !error}<div class="row"><small>{d.none}</small></div>{/if}
  {/each}
  {#if devices.length}
    <label class="row">
      <span class="who">
        {d.systems}
        <small>{d.systemsHint}</small>
        {#if systemsLater}<small class="warn" role="alert">{d.systemsLater}</small>{/if}
      </span>
      <input
        type="checkbox"
        class="switch"
        role="switch"
        checked={systems}
        disabled={systemsBusy}
        onchange={(e) => void showSystems(e.currentTarget.checked)}
      />
    </label>
  {/if}
  {#if canRekey}
    <div class="row">
      <small>{d.rekeyHint}</small>
      <button class="btn" onclick={() => openRekey()}>{d.rekeyOpen}</button>
    </div>
  {/if}
  {#if error}
    <div class="row"><small class="warn" role="alert">{error}</small></div>
  {/if}
</div>

<Dialog
  open={revoking !== null}
  title={d.confirmTitle(revoking?.name ?? '')}
  onclose={() => (revoking = null)}
>
  <p>{d.confirmEffect(revoking?.name ?? '')}</p>
  <p>{canRekey ? d.confirmRekey : d.confirmRekeyLocked}</p>
  {#if revokeError}<p class="warn" role="alert">{revokeError}</p>{/if}
  {#snippet footer()}
    <!-- Cancelling is the safe choice, so it has the focus. -->
    <!-- svelte-ignore a11y_autofocus -->
    <button type="button" class="btn" autofocus onclick={() => (revoking = null)}
      >{t.common.cancel}</button
    >
    <button
      type="button"
      class="btn btn-danger"
      disabled={revokeBusy}
      onclick={() => void revoke()}
    >
      {revokeBusy ? k.working : d.confirmButton}
    </button>
  {/snippet}
</Dialog>

<Dialog open={rekeying} title={d.rekeyTitle} width={480} onclose={closeRekey}>
  {#if kit}
    <SyncKit
      {kit}
      {email}
      intro={d.rekeyKitIntro}
      ondone={() => ((kit = null), (rekeying = false))}
    />
  {:else}
    <form
      class="form"
      onsubmit={(e) => {
        e.preventDefault()
        void rekey()
      }}
    >
      {#if revoked}<p>{d.rekeyAfterRevoke(revoked)}</p>{/if}
      <p>{d.rekeyEffect}</p>
      <label class="field">
        <span>{k.passphrase}</span>
        <input class="input" type="password" autocomplete="current-password" bind:value={pass} />
      </label>
      {#if needSecret}
        <label class="field">
          <span>{k.secretKey}</span>
          <input
            class="input mono"
            type="text"
            spellcheck="false"
            autocomplete="off"
            placeholder="DK1-"
            bind:value={secret}
          />
        </label>
      {/if}
      {#if rekeyError}<p class="warn" role="alert">{rekeyError}</p>{/if}
      <div class="actions">
        <button type="button" class="btn" disabled={rekeyBusy} onclick={closeRekey}>
          {revoked ? d.rekeyLater : t.common.cancel}
        </button>
        <button type="submit" class="btn btn-primary" disabled={rekeyBusy || !pass}>
          {rekeyBusy ? k.working : d.rekeyButton}
        </button>
      </div>
    </form>
  {/if}
</Dialog>

<style>
  h3 {
    margin: 6px 0 -4px 12px;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--fg-muted);
  }

  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    margin-inline-end: 12px;
  }

  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font-size: var(--text-sm);
  }

  /* The servers belong to the device above them: indented, no divider. */
  .servers {
    display: flex;
    flex-direction: column;
    gap: 7px;
    margin: 0 0 11px;
    padding: 0;
    padding-inline-start: 14px;
    border-inline-start: 2px solid var(--divider-soft);
    list-style: none;
  }

  .servers li {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-sm);
  }

  .servers .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .servers small {
    flex-shrink: 0;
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

  .row > .btn {
    flex-shrink: 0;
  }

  .row + .row,
  .servers + .row {
    border-top: 1px solid var(--divider-soft);
  }

  .who {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .gone strong {
    color: var(--fg-muted);
  }

  .tag {
    margin-left: 6px;
    font-size: var(--text-xs);
    font-weight: 500;
    color: var(--fg-muted);
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  p {
    margin: 0 0 10px;
    font-size: var(--text-sm);
  }

  .warn {
    color: var(--warn);
  }

  .form {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .mono {
    font-family: var(--font-mono);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 8px;
  }
</style>
