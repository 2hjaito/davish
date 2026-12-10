<script lang="ts">
  // Export the setup to one encrypted .davish file, or import one: pick the
  // file, type its passphrase, see exactly what would change, then confirm
  // (ADR 0041). The passphrase lives only in these fields and in the call to
  // Go; it is cleared when the dialog closes.
  import { toUserError } from '../api/errors'
  import {
    applyImport,
    exportEncrypted,
    pickExportFile,
    previewImport,
    type ImportMode,
    type ImportPlan,
    type PlanItem,
  } from '../api/portable'
  import { t } from '../i18n'
  import { servers } from '../stores/servers.svelte'
  import { settings } from '../stores/settings.svelte'
  import { ui } from '../stores/ui.svelte'
  import Dialog from '../ui/Dialog.svelte'

  const d = t.portableDialog
  const MIN = 8

  const kind = $derived(ui.portableDialog)
  const open = $derived(kind !== null)

  let passphrase = $state('')
  let again = $state('')
  let path = $state('')
  let mode = $state<ImportMode>('merge')
  let plan = $state.raw<ImportPlan | null>(null)
  let error = $state('')
  let info = $state('')
  let busy = $state(false)

  const tooShort = $derived(passphrase.length > 0 && passphrase.length < MIN)
  const differs = $derived(again.length > 0 && again !== passphrase)
  const canExport = $derived(passphrase.length >= MIN && again === passphrase && !busy)
  const changes = $derived(
    plan ? plan.add.length + plan.update.length + plan.remove.length + plan.settings.length : 0,
  )

  // A fresh dialog starts clean; nothing typed before is kept.
  $effect(() => {
    if (open) return
    reset()
  })

  function reset() {
    passphrase = ''
    again = ''
    path = ''
    plan = null
    error = ''
    info = ''
    mode = 'merge'
    busy = false
  }

  function close() {
    reset()
    ui.portableDialog = null
  }

  async function doExport() {
    busy = true
    error = ''
    info = ''
    try {
      const saved = await exportEncrypted(d.exportTitle, passphrase)
      if (saved) {
        info = d.saved(saved)
        passphrase = ''
        again = ''
      }
    } catch (err) {
      error = toUserError(err).message
    } finally {
      busy = false
    }
  }

  async function choose() {
    const p = await pickExportFile(d.chooseTitle).catch(() => '')
    if (!p) return
    path = p
    plan = null
    error = ''
    info = ''
  }

  async function show(next: ImportMode = mode) {
    busy = true
    error = ''
    info = ''
    try {
      mode = next
      plan = await previewImport(path, passphrase, next)
    } catch (err) {
      plan = null
      error = toUserError(err).message
    } finally {
      busy = false
    }
  }

  async function submit() {
    if (!plan) return
    busy = true
    error = ''
    try {
      const done = await applyImport(path, passphrase, mode, plan.fingerprint)
      await servers.reload()
      if (done.settings.length > 0) await settings.reload()
      const msg = d.done(done.add.length, done.update.length, done.remove.length)
      // Stay open to show the result; the passphrase and the file go now.
      reset()
      info = msg
    } catch (err) {
      error = toUserError(err).message
      // The state moved since the preview: show the new one instead.
      if (toUserError(err).code === 'FS_STALE') await show()
    } finally {
      busy = false
    }
  }

  const reason = (it: PlanItem): string => {
    const r = d.reasons
    switch (it.reason) {
      case 'local-newer':
        return r.localNewer
      case 'no-stamp':
        return r.noStamp
      case 'invalid':
        return r.invalid
      case 'duplicate':
        return r.duplicate
      case 'deleted':
        return r.deleted
      case 'jump-loop':
        return r.jumpLoop
      case 'jump-missing':
        return r.jumpMissing
      case 'proxy-confirm':
        return r.proxyConfirm
      default:
        return ''
    }
  }
</script>

{#snippet list(title: string, items: PlanItem[], warn = false)}
  {#if items.length > 0}
    <section class:warn>
      <h3>{title} <span class="count">{items.length}</span></h3>
      <ul>
        {#each items as it, i (it.id + ':' + i)}
          <li>
            <span class="name">{it.name || it.id}</span>
            {#if it.host}<span class="addr mono">{it.host}</span>{/if}
            {#if reason(it)}<span class="why">{reason(it)}</span>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
{/snippet}

<Dialog
  {open}
  title={kind === 'export' ? d.exportTitle : d.importTitle}
  onclose={close}
  width={kind === 'import' && plan ? 520 : 440}
>
  {#if kind === 'export'}
    <p class="lead">{d.exportLead}</p>
    <p class="lead">{d.contents}</p>
    <form
      onsubmit={(e) => {
        e.preventDefault()
        if (canExport) void doExport()
      }}
    >
      <label class="field">
        <span>{d.passphrase}</span>
        <input
          class="input"
          type="password"
          autocomplete="new-password"
          bind:value={passphrase}
          aria-invalid={tooShort ? 'true' : undefined}
        />
      </label>
      <label class="field">
        <span>{d.passphraseConfirm}</span>
        <input
          class="input"
          type="password"
          autocomplete="new-password"
          bind:value={again}
          aria-invalid={differs ? 'true' : undefined}
        />
      </label>
      <p class="lead" class:error={tooShort || differs}>
        {differs ? d.mismatch : d.passphraseHint}
      </p>
      <p class="lead strong">{d.lostWarning}</p>
    </form>
  {:else if kind === 'import'}
    <p class="lead">{d.importLead}</p>
    <div class="rows">
      <div class="file">
        <span class="path" title={path}>{path || d.noFile}</span>
        <button type="button" class="btn" onclick={choose}>{d.chooseFile}</button>
      </div>
      {#if path}
        <form
          class="open"
          onsubmit={(e) => {
            e.preventDefault()
            if (passphrase && !busy) void show()
          }}
        >
          <input
            class="input"
            type="password"
            autocomplete="off"
            placeholder={d.passphrase}
            aria-label={d.passphrase}
            bind:value={passphrase}
            oninput={() => (plan = null)}
          />
          <button type="submit" class="btn" disabled={!passphrase || busy}>{d.preview}</button>
        </form>
      {/if}
    </div>
    {#if plan}
      <div class="modes" role="radiogroup" aria-label={d.modeLabel}>
        <button
          type="button"
          role="radio"
          aria-checked={mode === 'merge'}
          disabled={busy}
          onclick={() => void show('merge')}>{d.merge}</button
        >
        <button
          type="button"
          role="radio"
          aria-checked={mode === 'overwrite'}
          disabled={busy}
          onclick={() => void show('overwrite')}>{d.overwrite}</button
        >
      </div>
      <p class="lead">{mode === 'merge' ? d.mergeHelp : d.overwriteHelp}</p>
      <div class="plan">
        {#if plan.remove.length > 0}<p class="lead strong">{d.removeWarn}</p>{/if}
        {@render list(d.sections.remove, plan.remove, true)}
        {@render list(d.sections.add, plan.add)}
        {@render list(d.sections.update, plan.update)}
        {#if plan.settings.length > 0}<p class="lead settings">
            {d.settings(plan.settings.length)}
          </p>{/if}
        {@render list(d.sections.notes, plan.notes)}
        {@render list(d.sections.keep, plan.keep)}
        {@render list(d.sections.skip, plan.skip)}
        {@render list(d.sections.same, plan.same)}
        {#if changes === 0}<p class="lead">{d.nothing}</p>{/if}
      </div>
    {/if}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if info}<p class="lead" role="status">{info}</p>{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={close}>{info ? d.close : d.cancel}</button>
    {#if kind === 'export'}
      <button type="button" class="btn btn-primary" disabled={!canExport} onclick={doExport}
        >{d.export}</button
      >
    {:else if plan}
      <button
        type="button"
        class="btn {mode === 'overwrite' ? 'btn-danger' : 'btn-primary'}"
        disabled={busy || changes === 0}
        onclick={submit}>{mode === 'overwrite' ? d.applyOverwrite : d.applyMerge}</button
      >
    {/if}
  {/snippet}
</Dialog>

<style>
  .lead {
    margin: 0 0 10px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .strong {
    color: var(--fg);
    font-weight: 600;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 10px;
    font-size: var(--text-sm);
  }

  /* One grid for both rows: the button column is as wide as the longer
     label, so the two buttons match and neither wraps. The rows themselves
     only group; their children sit in the grid. */
  .rows {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px 8px;
    margin-bottom: 10px;
  }

  .file,
  .open {
    display: contents;
  }

  .rows .btn {
    white-space: nowrap;
  }

  .path {
    min-width: 0;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .modes {
    display: flex;
    margin-bottom: 8px;
    padding: 2px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .modes button {
    flex: 1;
    border: 0;
    border-radius: 5px;
    padding: 5px 8px;
    background: none;
    font-size: var(--text-sm);
  }

  .modes button[aria-checked='true'] {
    background: var(--content-bg);
    box-shadow: var(--switch-knob-shadow);
    font-weight: 600;
  }

  .plan {
    max-height: min(420px, 45vh);
    overflow-y: auto;
  }

  .settings {
    margin-top: 10px;
  }

  h3 {
    margin: 8px 0 4px;
    font-size: var(--text-sm);
    font-weight: 600;
  }

  .count {
    color: var(--fg-muted);
    font-weight: 400;
  }

  section.warn h3 {
    color: var(--danger, var(--fg));
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 8px;
    padding: 2px 0;
    font-size: var(--text-sm);
  }

  .addr,
  .why {
    color: var(--fg-muted);
    font-size: var(--text-xs, var(--text-sm));
  }

  .error {
    margin: 6px 0 0;
    font-size: var(--text-sm);
    color: var(--danger, var(--fg));
  }

  .lead.error {
    margin: 0 0 10px;
  }
</style>
