<script lang="ts">
  // One reading of the phone's top bar: its number and name, and the
  // mascot picked for it in Settings, whose mood follows the last few
  // seconds' load as on the desktop's menu bar (lib/shell/MenuStat).
  import { untrack } from 'svelte'

  import { t } from '../lib/i18n'
  import Mascot from '../lib/mascot/Mascot.svelte'
  import { type MascotId, type Mood, nextMood, windowAverage } from '../lib/mascot/mood'
  import { statPct, type StatView } from '../lib/shell/menuStats'
  import type { Sample } from '../lib/stores/metrics.svelte'

  interface Props {
    view: StatView
    history: Sample[]
    mascot: MascotId | null
  }

  let { view, history, mascot }: Props = $props()

  const avg = $derived(mascot ? windowAverage(history, (s) => statPct(view.id, s)) : null)
  const shown = $derived(mascot !== null && avg !== null ? mascot : null)
  let mood = $state<Mood>(untrack(() => nextMood(null, avg ?? 0)))
  $effect(() => {
    const a = avg
    if (a !== null)
      mood = nextMood(
        untrack(() => mood),
        a,
      )
  })
</script>

<span
  class="stat {view.level}"
  role="img"
  aria-label={shown
    ? t.menubar.mascot.aria(view.label, t.menubar.mascot.states[mood], view.text)
    : `${view.label}: ${view.text}`}
>
  <!-- As on the desktop's bar: a mascot stands for its number, which its
       label still says; with no mascot, the number shows. -->
  <span class="text">
    {#if shown}<Mascot mascot={shown} {mood} />{:else}<b>{view.text}</b>{/if}
    {view.label}
  </span>
</span>

<style>
  .stat {
    flex: none;
    display: flex;
  }

  .text {
    display: flex;
    flex-direction: column;
    align-items: center;
    font-size: 10px;
    line-height: 1.15;
    color: var(--fg-muted);
  }

  .text b {
    white-space: nowrap;
    font-size: var(--text-sm);
    color: var(--fg);
  }

  .stat.warn b {
    color: var(--warn);
  }

  .stat.danger b {
    color: var(--danger);
  }
</style>
