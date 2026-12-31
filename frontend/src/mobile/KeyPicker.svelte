<script lang="ts">
  // The server form's key on a phone (#668): there is no SSH agent and no
  // ~/.ssh to point at, so the key is one of this phone's (SSH keys → On
  // this phone), a file picked through the system chooser, or a key pasted
  // in (from a password manager), or one sent from the computer by a code. Picked or pasted keys are saved in the
  // app's own storage, as SSH keys does. Only the phone build loads this.
  import { onMount } from 'svelte'

  import { toUserError } from '../lib/api/errors'
  import { keysImportLocal, keysLocal, type LocalKey } from '../lib/api/keys'
  import { importName } from '../apps/keys/importName'
  import { t } from '../lib/i18n'

  let { value, onpick }: { value: string; onpick: (path: string) => void } = $props()

  let keys = $state.raw<LocalKey[]>([])
  let error = $state('')
  let busy = $state(false)
  let pasting = $state(false)
  let pasted = $state('')
  let picker = $state<HTMLInputElement>()

  async function load(select = '') {
    keys = await keysLocal().catch(() => [])
    const pick = select || (keys.some((k) => k.path === value) ? '' : (keys[0]?.path ?? ''))
    if (pick) onpick(pick)
  }
  onMount(() => void load())

  async function save(name: string, text: string) {
    busy = true
    error = ''
    try {
      const k = await keysImportLocal(
        importName(
          name,
          keys.map((x) => x.name),
        ),
        text,
      )
      pasting = false
      pasted = ''
      await load(k.path)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  async function picked(input: HTMLInputElement) {
    const file = input.files?.[0]
    input.value = ''
    if (file) await save(file.name, await file.text())
  }
</script>

<div class="field">
  <span>{t.mobile.keyOnPhone}</span>
  {#if keys.length}
    <select class="input" {value} onchange={(e) => onpick(e.currentTarget.value)}>
      {#each keys as k (k.path)}
        <option value={k.path}>{k.name} · {k.type}</option>
      {/each}
    </select>
  {:else}
    <small>{t.mobile.noKeyOnPhone}</small>
  {/if}
  <div class="keybtns">
    <button type="button" class="btn" disabled={busy} onclick={() => picker?.click()}
      >{t.mobile.importKey}</button
    >
    <button type="button" class="btn" disabled={busy} onclick={() => (pasting = !pasting)}
      >{t.mobile.pasteKey}</button
    >
    <!-- A key sent from the computer's SSH keys (ADR 0053), picked for this
         server once it arrives (#706). -->
    {#await import('../apps/keys/KeyHandoffReceive.svelte') then m}
      <m.default text onreceived={(k) => void load(k.path)} />
    {/await}
  </div>
  {#if pasting}
    <textarea
      class="input mono"
      rows="5"
      spellcheck="false"
      autocomplete="off"
      placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
      bind:value={pasted}></textarea>
    <small>{t.mobile.pasteKeyHint}</small>
    <button
      type="button"
      class="btn btn-primary"
      disabled={busy || !pasted.trim()}
      onclick={() => void save('pasted_key', pasted.trim() + '\n')}>{t.mobile.saveKey}</button
    >
  {/if}
  {#if error}<small class="err">{error}</small>{/if}
  <input bind:this={picker} type="file" hidden onchange={(e) => void picked(e.currentTarget)} />
</div>

<style>
  .keybtns {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 8px;
  }

  textarea {
    margin-top: 8px;
    min-height: 110px;
  }

  .err {
    color: var(--danger);
  }
</style>
