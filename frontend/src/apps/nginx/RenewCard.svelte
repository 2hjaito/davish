<script lang="ts">
  import type { Renew } from '../../lib/api/renew'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { openTerminalAt } from '../../lib/wm/intents.svelte'
  import { backend } from './backend'

  interface Props {
    serverID: string
    /** Bumped by the app to read the state again, as on refresh. */
    reload: number
  }

  let { serverID, reload }: Props = $props()

  const r = t.nginx.renew

  let renew = $state.raw<Renew | null>(null)
  let open = $state(false)

  $effect(() => {
    void reload
    const id = serverID
    backend.renewStatus(id).then(
      (v) => {
        if (serverID === id) renew = v
      },
      () => {
        if (serverID === id) renew = null
      },
    )
  })

  const on = $derived(renew?.state === 'timer' || renew?.state === 'cron')
  const label = $derived(!renew ? '' : on ? r.on : renew.state === 'off' ? r.off : r.unknown)

  function run(command: string | undefined) {
    if (!command) return
    openTerminalAt(serverID, undefined, command)
    open = false
  }
</script>

<!-- Only where there is something to renew: certbot on the server. -->
{#if renew?.certbot}
  <button type="button" class="card" onclick={() => (open = true)}>
    <span class="dot" class:on aria-hidden="true"></span>
    <span class="text">
      <span class="title">{r.title}</span>
      <span class="state">{label}</span>
    </span>
  </button>

  <Dialog {open} title={r.title} width={480} onclose={() => (open = false)}>
    {#if renew.state === 'timer'}
      <p>{r.timer(renew.timer ?? '')}</p>
      {#if renew.next}<p class="muted">{r.next(renew.next)}</p>{/if}
    {:else if renew.state === 'cron'}
      <p>{r.cron(renew.cron ?? '')}</p>
    {:else if renew.state === 'off'}
      <p>{r.offBody}</p>
      <p class="muted small">{r.rootCrontab}</p>
    {:else}
      <p>{r.unknownBody}</p>
    {/if}
    {#if renew.enable}
      <p class="muted small">{renew.timer ? r.enableTimer : r.enableCron}</p>
      <pre class="command">{renew.enable}</pre>
    {/if}
    <p class="muted small">{r.dryRunHint}</p>

    {#snippet footer()}
      <button type="button" class="btn" onclick={() => run(renew?.dryRun)}>{r.dryRun}</button>
      <span class="spacer"></span>
      <button type="button" class="btn" onclick={() => (open = false)}>{r.close}</button>
      {#if renew?.enable}
        <button type="button" class="btn btn-primary" onclick={() => run(renew?.enable)}
          >{r.enable}</button
        >
      {/if}
    {/snippet}
  </Dialog>
{/if}

<style>
  .card {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    margin: 0 0 8px;
    padding: 6px 8px;
    border: 0;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    text-align: left;
  }

  .card:hover {
    background: var(--row-hover);
  }

  /* One color only: on is green, anything else stays neutral. */
  .dot {
    flex-shrink: 0;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--fg-muted);
  }

  .dot.on {
    background: var(--ok);
  }

  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .title {
    font-size: var(--text-xs);
    font-weight: 600;
  }

  .state {
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  p {
    margin: 0 0 10px;
    line-height: 1.45;
  }

  .muted {
    color: var(--fg-muted);
  }

  .small {
    font-size: var(--text-sm);
  }

  .command {
    margin: 0 0 10px;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    word-break: break-all;
    -webkit-user-select: text;
    user-select: text;
  }

  .spacer {
    flex: 1;
  }
</style>
