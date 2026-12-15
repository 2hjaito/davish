<script lang="ts">
  // Saved logins (ADR 0045): listed with what they use, and removed one by
  // one. Adding one is in the server form ("Keep this login").
  import { deleteCredential, listCredentials, type Credential } from '../../lib/api/credentials'
  import { toUserError } from '../../lib/api/errors'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'

  const l = t.savedLogins
  let list = $state.raw<Credential[]>([])
  let error = $state('')
  let removing = $state.raw<Credential | null>(null)
  let busy = $state(false)

  $effect(() => {
    void load()
  })

  async function load() {
    try {
      list = await listCredentials()
      error = ''
    } catch (e) {
      error = toUserError(e).message
    }
  }

  function what(c: Credential): string {
    const how = c.auth === 'key' ? (c.keyPath ?? '') : c.auth === 'password' ? l.password : l.agent
    return `${c.user} · ${how}${c.hasSecret ? ` · ${l.secretSaved}` : ''}`
  }

  async function remove() {
    if (!removing) return
    busy = true
    try {
      await deleteCredential(removing.id)
      removing = null
      await load()
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }
</script>

<h3>{l.title}</h3>
<div class="card">
  {#each list as c (c.id)}
    <div class="row">
      <div class="who">
        <strong>{c.name}</strong>
        <small class="mono">{what(c)}</small>
      </div>
      <button class="btn" onclick={() => (removing = c)}>{l.remove}</button>
    </div>
  {:else}
    <div class="row"><small>{l.none}</small></div>
  {/each}
  {#if error}<div class="row"><small class="warn" role="alert">{error}</small></div>{/if}
</div>

<Dialog
  open={removing !== null}
  title={l.removeTitle(removing?.name ?? '')}
  onclose={() => (removing = null)}
>
  <p>{l.removeBody}</p>
  {#snippet footer()}
    <!-- Cancelling is the safe choice, so it has the focus. -->
    <!-- svelte-ignore a11y_autofocus -->
    <button type="button" class="btn" autofocus onclick={() => (removing = null)}
      >{t.common.cancel}</button
    >
    <button type="button" class="btn btn-danger" disabled={busy} onclick={() => void remove()}
      >{l.remove}</button
    >
  {/snippet}
</Dialog>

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

  .who {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    overflow-wrap: anywhere;
  }

  .mono {
    font-family: var(--font-mono);
  }

  .warn {
    color: var(--warn);
  }

  p {
    margin: 0;
    font-size: var(--text-sm);
  }
</style>
