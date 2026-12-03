<script lang="ts">
  import { toUserError } from '../../lib/api/errors'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { backend } from './backend'
  import type { ManualInstance } from './ollama'

  interface Props {
    open: boolean
    serverID: string
    onclose: () => void
    /** It answered: keep it. */
    onadded: (i: ManualInstance, version: string) => void
  }

  let { open, serverID, onclose, onadded }: Props = $props()
  const o = t.ollama

  let host = $state('127.0.0.1')
  let port = $state('')
  let testing = $state(false)
  let error = $state('')

  const portNum = $derived(Number(port.trim()))
  const valid = $derived(
    host.trim() !== '' && Number.isInteger(portNum) && portNum >= 1 && portNum <= 65535,
  )

  $effect(() => {
    if (!open) return
    host = '127.0.0.1'
    port = ''
    error = ''
  })

  // Added only once it answers, so the list never holds a typo.
  async function add() {
    if (!valid || testing) return
    testing = true
    error = ''
    const i = { host: host.trim(), port: portNum }
    try {
      const version = await backend.version(serverID, i.host, i.port)
      onadded(i, version)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      testing = false
    }
  }
</script>

<Dialog {open} title={o.addTitle} width={460} {onclose}>
  <form
    class="form"
    onsubmit={(e) => {
      e.preventDefault()
      void add()
    }}
  >
    <div class="row">
      <label class="field host">
        <span>{o.host}</span>
        <input class="input mono" bind:value={host} spellcheck="false" autocomplete="off" />
      </label>
      <label class="field port">
        <span>{o.port}</span>
        <!-- svelte-ignore a11y_autofocus -->
        <input
          class="input mono"
          bind:value={port}
          inputmode="numeric"
          placeholder="11434"
          spellcheck="false"
          autocomplete="off"
          autofocus
        />
      </label>
    </div>
    <small>{o.addHint}</small>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button type="submit" hidden aria-hidden="true" tabindex="-1"></button>
  </form>
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={onclose}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-primary"
      disabled={!valid || testing}
      onclick={() => void add()}>{testing ? o.testing : o.addButton}</button
    >
  {/snippet}
</Dialog>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .row {
    display: flex;
    gap: 10px;
  }

  .host {
    flex: 1;
  }

  .port {
    width: 110px;
  }

  small {
    color: var(--fg-subtle);
  }

  .error {
    margin: 0;
    color: var(--danger);
  }

  .spacer {
    flex: 1;
  }
</style>
