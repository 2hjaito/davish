<script lang="ts">
  import { t } from '../../lib/i18n'
  import { DEFAULT, HOURS, KINDS, MINUTES, type Pick, toggle } from './pick'

  interface Props {
    /** null: the schedule is one the pickers cannot draw. */
    pick: Pick | null
    /** What a kind chosen then starts from. */
    last: Pick
    zone: string
    onpick: (p: Pick) => void
  }

  let { pick, last = DEFAULT, zone, onpick }: Props = $props()

  const WEEK = [1, 2, 3, 4, 5, 6, 0]
  const pad = (n: number) => String(n).padStart(2, '0')
  const upTo = (n: number) => Array.from({ length: n }, (_, i) => i)
  const set = (p: Partial<Pick>) => onpick({ ...(pick ?? last), ...p })
  const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
</script>

{#snippet number(
  label: string,
  value: number,
  values: number[],
  name: (n: number) => string,
  on: (n: number) => void,
)}
  <select
    class="input"
    aria-label={label}
    {value}
    onchange={(e) => on(Number(e.currentTarget.value))}
  >
    {#each values as v (v)}<option value={v}>{name(v)}</option>{/each}
  </select>
{/snippet}

<div class="chips" role="group" aria-label={t.cron.repeat}>
  {#each KINDS as k (k)}
    <button
      type="button"
      class="chip"
      aria-pressed={pick?.kind === k}
      onclick={() => set({ kind: k })}>{t.cron.kinds[k]}</button
    >
  {/each}
</div>

{#if pick === null}
  <p class="note">{t.cron.notDrawn}</p>
{:else if pick.kind === 'minutes'}
  <div class="row">
    {@render number(
      t.cron.repeat,
      pick.minutes,
      MINUTES,
      (n) => upper(n === 1 ? t.cron.everyMinute : t.cron.everyNMinutes(n)),
      (minutes) => set({ minutes }),
    )}
  </div>
{:else if pick.kind === 'hours'}
  <div class="row">
    {@render number(t.cron.repeat, pick.hours, HOURS, t.cron.everyHours, (hours) => set({ hours }))}
    <span>{t.cron.minute}</span>
    {@render number(t.cron.minute, pick.minute, upTo(60), pad, (minute) => set({ minute }))}
  </div>
{:else if pick.kind !== 'boot'}
  {#if pick.kind === 'weekly'}
    <div class="days" role="group" aria-label={t.cron.kinds.weekly}>
      {#each WEEK as d (d)}
        <button
          type="button"
          class="day"
          aria-pressed={pick.days.includes(d)}
          aria-label={t.cron.dayNames[d]}
          onclick={() => pick && set({ days: toggle(pick.days, d) })}
          >{t.cron.weekdayShort[d]}</button
        >
      {/each}
    </div>
  {:else if pick.kind === 'monthly'}
    <div class="days" role="group" aria-label={t.cron.kinds.monthly}>
      {#each upTo(31) as i (i)}
        <button
          type="button"
          class="day"
          aria-pressed={pick.dates.includes(i + 1)}
          onclick={() => pick && set({ dates: toggle(pick.dates, i + 1) })}>{i + 1}</button
        >
      {/each}
    </div>
    {#if pick.dates.some((d) => d > 28)}<p class="note">{t.cron.shortMonths}</p>{/if}
  {/if}
  <div class="row">
    <span>{t.cron.time}</span>
    <!-- A time reads hour first in every language. -->
    <span class="clock">
      {@render number(t.cron.hour, pick.hour, upTo(24), pad, (hour) => set({ hour }))}
      <span aria-hidden="true">:</span>
      {@render number(t.cron.minute, pick.minute, upTo(60), pad, (minute) => set({ minute }))}
    </span>
    <span class="zone">{t.cron.serverTime(zone)}</span>
  </div>
{/if}

<style>
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  .chip {
    padding: 3px 8px;
    border: 0;
    border-radius: 12px;
    background: var(--fill-soft);
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .chip[aria-pressed='true'] {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }

  .days {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 4px;
  }

  .day {
    min-width: 0;
    height: 28px;
    padding: 0;
    border: 0;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    color: var(--fg);
  }

  .day[aria-pressed='true'] {
    background: var(--accent);
    color: var(--fg-on-accent);
    font-weight: 600;
  }

  :global(:root[data-phone]) .day {
    height: 40px;
  }

  :global(:root[data-phone]) .chip {
    padding: 8px 14px;
    border-radius: 18px;
  }

  .row,
  .clock {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .row {
    flex-wrap: wrap;
    font-size: var(--text-sm);
  }

  .clock {
    gap: 5px;
  }

  :global(:root[dir='rtl']) .clock {
    flex-direction: row-reverse;
  }

  .input {
    width: auto;
    font-variant-numeric: tabular-nums;
  }

  .zone,
  .note {
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .note {
    margin: 0;
    line-height: 1.4;
  }
</style>
