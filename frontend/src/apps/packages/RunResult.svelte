<script lang="ts">
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import type { Stop } from '../../lib/api/packages'
  import { elapsed, type Shown } from './run.svelte'

  interface Props {
    shown: Shown
    /** Stops the change, leaving in the panel what it had printed. */
    onstop: () => void
    onclose: () => void
  }

  let { shown, onstop, onclose }: Props = $props()

  // A change that is under way: its buttons wait, the time ticks, and the
  // panel follows the last line it printed.
  const live = $derived(shown.state === 'running' || shown.state === 'stopping')
  const failed = $derived(shown.state === 'failed' || shown.state === 'stopped')

  // The clock the header shows; it only ticks while the change runs.
  let now = $state(Date.now())
  $effect(() => {
    if (!live) return
    const id = setInterval(() => (now = Date.now()), 500)
    return () => clearInterval(id)
  })
  const since = $derived(elapsed(shown.ms ?? (shown.endedAt ?? now) - shown.startedAt))

  // Autoscroll, as a terminal does: the last line printed is the one shown.
  let out = $state<HTMLPreElement | null>(null)
  $effect(() => {
    const lines = shown.lines.length
    const box = out
    if (box && lines > 0) box.scrollTop = box.scrollHeight
  })

  // While a change runs the header says so; once it has finished the header
  // goes back to naming the panel, and the outcome is said under the output,
  // where the eye looks for the end of a run.
  const heading = $derived(
    shown.state === 'stopping'
      ? t.packages.runStateStopping
      : live
        ? t.packages.runStateRunning(since)
        : t.packages.runResult,
  )

  // How the change ended, as a line below what it printed.
  const outcome = $derived(
    shown.state === 'done'
      ? t.packages.runStateDone(since)
      : shown.state === 'stopped'
        ? t.packages.runStateStopped(since)
        : shown.state === 'failed' && shown.exit !== null
          ? t.packages.runStateFailed(shown.exit, since)
          : '',
  )

  // What a stop left behind, in the user's words rather than as a claim.
  const stopped = $derived(shown.stop ? stopText(shown.stop) : '')

  function stopText(stop: Stop): string {
    if (!stop.killed) return t.packages.runStopStuck(elapsed(stop.waited))
    if (!stop.checked) return t.packages.runStopUnchecked
    if (stop.left.length === 0) return t.packages.runStopClean
    return t.packages.runStopLeft(stop.left.join('\n'))
  }
</script>

<!-- What a change Davish ran printed: the command, its output as it comes, its
     exit code and its error output, so the user judges the result from what
     the host said rather than from a claim about it. -->
<section class="result" class:failed aria-label={t.packages.runResult}>
  <header>
    <!-- A change under way says so by turning, not by a claim in a comment. -->
    <span class="mark" class:spin={live}>
      <Icon
        name={shown.state === 'stopping' || live ? 'refresh' : failed ? 'warning' : 'check'}
        size={14}
      />
    </span>
    <h3>{heading}</h3>
    {#if live}
      <button type="button" class="abort" onclick={onstop} disabled={shown.state === 'stopping'}>
        {t.packages.runStop}
      </button>
    {/if}
    <span class="spacer"></span>
    <button type="button" class="close" aria-label={t.common.close} onclick={onclose}>
      <Icon name="close" size={13} />
    </button>
  </header>

  {#if shown.command}<pre class="command">{shown.command}</pre>{/if}

  {#if shown.error}<p class="bad error">{shown.error}</p>{/if}

  {#if shown.lines.length > 0}
    <pre class="out" bind:this={out}>{shown.lines.join('\n')}</pre>
  {:else if live}
    <p class="muted">{t.packages.runLive}</p>
  {/if}

  {#if stopped}
    <p class="stop">{stopped}</p>
  {/if}

  {#if shown.stderr}
    <h4>{t.packages.runStderr}</h4>
    <pre class="out err">{shown.stderr}</pre>
  {/if}

  {#if shown.notice}
    <h4>{t.packages.runNotice}</h4>
    <pre class="out hint">{shown.notice}</pre>
  {/if}

  {#if shown.exit !== null && !live}
    <p class="muted">{t.packages.runNote}</p>
  {/if}

  {#if outcome}
    <p class="outcome" class:bad={shown.state === 'failed'}>{outcome}</p>
  {/if}
</section>

<style>
  .result {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px 12px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-sm);
  }

  .result.failed {
    box-shadow: inset 3px 0 0 var(--danger);
  }

  header {
    display: flex;
    gap: 6px;
    align-items: center;
  }

  h3 {
    margin: 0;
    font-size: var(--text-sm);
    font-weight: 600;
  }

  header :global(svg) {
    color: var(--fg-muted);
  }

  .failed header :global(svg) {
    color: var(--danger);
  }

  .mark {
    display: flex;
  }

  .mark.spin :global(svg) {
    animation: turn 1.6s linear infinite;
  }

  @keyframes turn {
    to {
      transform: rotate(360deg);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .mark.spin :global(svg) {
      animation: none;
    }
  }

  .abort {
    padding: 2px 9px;
    border: none;
    border-radius: 999px;
    background: var(--fill);
    color: var(--fg);
    font-size: var(--text-xs);
    cursor: pointer;
  }

  .abort:hover:not(:disabled) {
    background: var(--danger);
    color: var(--fg-on-accent);
  }

  .abort:disabled {
    color: var(--fg-muted);
    cursor: default;
  }

  .spacer {
    flex: 1;
  }

  .close {
    display: flex;
    padding: 2px;
    border: none;
    background: none;
    color: var(--fg-muted);
    cursor: pointer;
  }

  .command,
  .out {
    margin: 0;
    padding: 6px 8px;
    border-radius: var(--control-radius);
    background: var(--fill);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-height: 260px;
    overflow-y: auto;
    -webkit-user-select: text;
    user-select: text;
  }

  .err {
    color: var(--danger);
  }

  /* wsl.exe's own words: worth seeing, not the command's failure. */
  .hint {
    color: var(--fg-muted);
  }

  /* What a stop left behind: said plainly, next to the output it stopped. */
  .stop {
    margin: 0;
    padding: 6px 8px;
    border-radius: var(--control-radius);
    background: var(--fill);
    font-size: var(--text-xs);
    white-space: pre-wrap;
  }

  h4 {
    margin: 0;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .muted {
    margin: 0;
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .bad {
    margin: 0;
    color: var(--danger);
  }

  /* How the run ended: the last thing in the panel, under what it printed. */
  .outcome {
    margin: 0;
    padding-top: 2px;
    border-top: 1px solid var(--border);
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg);
  }

  .outcome.bad {
    color: var(--danger);
  }
</style>
