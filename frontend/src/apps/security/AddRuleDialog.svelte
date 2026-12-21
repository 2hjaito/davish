<script lang="ts">
  // The form of a ufw rule to add (#325). It only gathers the fields: the
  // backend builds the command from them and checks each, and the confirm
  // dialog then shows that command before anything runs.
  import { toUserError } from '../../lib/api/errors'
  import type { RuleSpec } from '../../lib/api/security'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'

  interface Props {
    open: boolean
    onclose: () => void
    /** Plans the rule; throws with what is wrong with it. */
    onnext: (spec: RuleSpec) => Promise<void>
    /** Fields to start from, such as the SSH port before turning ufw on. */
    initial?: Partial<RuleSpec>
  }

  let { open, onclose, onnext, initial }: Props = $props()
  const s = $derived(t.security.rule)

  const actions = ['allow', 'deny', 'reject', 'limit'] as const
  let action = $state<RuleSpec['action']>('allow')
  let port = $state('')
  let proto = $state<'' | 'tcp' | 'udp'>('tcp')
  let from = $state('')
  let error = $state('')
  let busy = $state(false)

  $effect(() => {
    if (!open) return
    error = ''
    if (initial) {
      action = initial.action ?? 'allow'
      port = initial.port ?? ''
      proto = (initial.proto ?? 'tcp') as '' | 'tcp' | 'udp'
      from = initial.from ?? ''
    }
  })

  async function next() {
    busy = true
    error = ''
    try {
      await onnext({ action, port: port.trim(), proto, from: from.trim() })
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }
</script>

<Dialog {open} title={s.addTitle} width={460} {onclose}>
  <div class="actions" role="radiogroup" aria-label={s.fieldAction}>
    {#each actions as a (a)}
      <label class="type" class:on={action === a}>
        <input type="radio" name="ufw-action" value={a} bind:group={action} />
        <strong>{s.actions[a]}</strong>
      </label>
    {/each}
  </div>
  <p class="hint">{s.actionHints[action]}</p>
  <div class="row">
    <label class="field grow">
      <span>{s.fieldPort}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        class="input mono"
        type="text"
        bind:value={port}
        placeholder="80"
        autofocus
        autocomplete="off"
        spellcheck="false"
      />
    </label>
    <label class="field">
      <span>{s.fieldProto}</span>
      <select class="input" bind:value={proto}>
        <option value="tcp">TCP</option>
        <option value="udp">UDP</option>
        <option value="">{s.protoBoth}</option>
      </select>
    </label>
  </div>
  <small class="hint">{s.portHint}</small>
  <label class="field">
    <span>{s.fieldFrom}</span>
    <input
      class="input mono"
      type="text"
      bind:value={from}
      placeholder={s.fromAny}
      autocomplete="off"
      spellcheck="false"
    />
    <small class="hint">{s.fromHint}</small>
  </label>
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={onclose}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-primary"
      disabled={busy || (!port.trim() && !from.trim())}
      onclick={() => void next()}>{s.next}</button
    >
  {/snippet}
</Dialog>

<style>
  .actions {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 6px;
  }

  .type {
    display: flex;
    justify-content: center;
    padding: 7px 8px;
    border: 1px solid var(--divider);
    border-radius: var(--control-radius);
    font-size: var(--text-sm);
    cursor: default;
  }

  .type.on {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 12%, transparent);
  }

  .type input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }

  .type strong {
    font-weight: 500;
  }

  .row {
    display: flex;
    gap: 10px;
    margin-top: 12px;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: var(--text-sm);
  }

  .field + .field,
  .hint + .field {
    margin-top: 12px;
  }

  .row > .field + .field {
    margin-top: 0;
  }

  .grow {
    flex: 1;
  }

  .hint {
    display: block;
    margin: 6px 0 0;
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .mono {
    font-family: var(--font-mono);
  }

  .error {
    margin: 12px 0 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .spacer {
    flex: 1;
  }
</style>
