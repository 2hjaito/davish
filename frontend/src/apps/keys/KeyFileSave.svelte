<script lang="ts">
  // Seals one key into a .davishkey file to carry by cable (ADR 0058). The
  // six-word code that opens it shows here once and is in no file: the
  // person types it on the other device. The phone offers the file to its
  // share sheet (Files, a USB drive, Nearby Share); the desktop asks where.
  import { toUserError } from '../../lib/api/errors'
  import { keyfileForget, keyfileSave, type KeyfileSaved } from '../../lib/api/keyfile'
  import type { LocalKey } from '../../lib/api/keys'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'

  let { key, onclose }: { key: LocalKey; onclose: () => void } = $props()

  const f = t.keys.sealed
  let saved = $state<KeyfileSaved | null>(null)
  let error = $state('')
  let busy = $state(false)

  async function share(path: string) {
    // Written out, so the desktop build drops the import.
    if (import.meta.env.MODE === 'mobile') {
      const { shareFile } = await import('../../lib/api/mobile/system')
      await shareFile(path).catch(() => {})
    }
  }

  // The phone's copy is in Davish's own folder, out of the person's reach:
  // it goes once they are done with the share sheet. The desktop keeps the
  // file where the person saved it.
  function close() {
    if (import.meta.env.MODE === 'mobile' && saved) void keyfileForget(saved.path).catch(() => {})
    onclose()
  }

  const shown = (path: string) =>
    import.meta.env.MODE === 'mobile' ? path.slice(path.lastIndexOf('/') + 1) : path

  async function save() {
    busy = true
    error = ''
    try {
      const s = await keyfileSave(key.name, f.dialogTitle)
      if (!s.path) return
      saved = s
      void share(s.path)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }
</script>

<Dialog open title={f.saveTitle(key.name)} width={440} onclose={close}>
  {#if saved}
    <p>{f.codeLabel}</p>
    <ol class="code mono" aria-label={f.codeLabel}>
      {#each saved.code as w, i (i)}
        <li>{w}</li>
      {/each}
    </ol>
    <p>{f.codeHint}</p>
    <p class="muted path">{f.savedTo(shown(saved.path))}</p>
    <p class="muted">{import.meta.env.MODE === 'mobile' ? f.deleteHintPhone : f.deleteHint}</p>
  {:else}
    <p class="key mono">{key.name} · {key.fingerprint}</p>
    <p>{f.saveIntro}</p>
    {#if error}<p class="warn" role="alert">{error}</p>{/if}
  {/if}
  {#snippet footer()}
    {#if saved && import.meta.env.MODE === 'mobile'}
      <button type="button" class="btn" onclick={() => void share(saved!.path)}
        >{f.shareAgain}</button
      >
    {/if}
    <span class="spacer"></span>
    {#if saved}
      <button type="button" class="btn btn-primary" onclick={close}>{t.keys.handoff.done}</button>
    {:else}
      <button type="button" class="btn" onclick={close}>{t.common.cancel}</button>
      <button type="button" class="btn btn-primary" disabled={busy} onclick={() => void save()}
        >{f.saveButton}</button
      >
    {/if}
  {/snippet}
</Dialog>

<style>
  p {
    margin: 0 0 8px;
    line-height: 1.45;
  }

  .key,
  .path {
    font-size: var(--text-xs);
    color: var(--fg-muted);
    overflow-wrap: anywhere;
  }

  /* Numbered inside each cell so a long word (nine letters at most in the
     list) never runs into the next column's number. */
  .code {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(13ch, 1fr));
    gap: 6px 12px;
    margin: 4px 0 12px;
    padding: 12px;
    border-radius: 10px;
    background: var(--fill-soft);
    font-size: var(--text-lg);
    font-weight: 600;
    list-style-position: inside;
  }

  .code li::marker {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    font-weight: 400;
  }

  .muted {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .warn {
    color: var(--danger);
  }

  .spacer {
    flex: 1;
  }
</style>
