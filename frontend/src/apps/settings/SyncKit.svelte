<script lang="ts">
  // The Emergency Kit, shown once after turning sync on or changing the
  // account's keys (spec 6.1, 6.4). Davish keeps no readable copy.
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import { syncSaveKit, type EmergencyKit } from '../../lib/api/sync'
  import { locale, t } from '../../lib/i18n'

  let {
    kit,
    email = '',
    intro = '',
    ondone,
  }: { kit: EmergencyKit; email?: string; intro?: string; ondone: () => void } = $props()

  const k = t.sync.keys
  let kept = $state(false)
  let copied = $state(false)
  let note = $state('')
  let error = $state('')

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
    copied = await copyText(
      `${k.secretKey}: ${kit.secretKey}\n${k.recoveryKey}: ${kit.recoveryKey}`,
    )
  }

  async function save() {
    error = ''
    // A phone has no save dialog: the kit goes to the share sheet as text
    // (Notes, a password manager), never into a file Davish keeps.
    if (import.meta.env.MODE === 'mobile') {
      try {
        const m = await import('../../lib/api/mobile/system')
        await m.shareText(kitText(kit), k.saveTitle)
      } catch (e) {
        error = toUserError(e).message
      }
      return
    }
    try {
      const path = await syncSaveKit(k.saveTitle, kitText(kit))
      if (path) note = k.saved(path)
    } catch (e) {
      error = toUserError(e).message
    }
  }
</script>

<div class="row column">
  <strong>{k.kitTitle}</strong>
  <small>{intro || k.kitIntro}</small>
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
  {#if error}<small class="warn" role="alert">{error}</small>{/if}
  <label class="check">
    <input type="checkbox" bind:checked={kept} />
    <span>{k.confirm}</span>
  </label>
  <div class="actions">
    <button class="btn btn-primary" disabled={!kept} onclick={ondone}>{k.done}</button>
  </div>
</div>

<style>
  .row {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
    padding: 9px 0;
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

  code {
    padding: 6px 10px;
    border-radius: var(--control-radius);
    background: var(--content-bg);
    font-family: var(--font-mono);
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
</style>
