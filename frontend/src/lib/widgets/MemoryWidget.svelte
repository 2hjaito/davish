<script lang="ts">
  import { formatBytes, formatBytesShort, formatPct } from '../format'
  import { t } from '../i18n'
  import { metrics } from '../stores/metrics.svelte'
  import { settings } from '../stores/settings.svelte'
  import Bar from './Bar.svelte'
  import { splitUnit } from './gauge'
  import { LOOK } from './look'
  import { type MemLevel, memLevel, splitMemory } from './memoryUsage'
  import type { WidgetProps } from './registry'
  import Ring from './Ring.svelte'
  import Spark from './Spark.svelte'
  import Unit from './Unit.svelte'
  import WidgetBadge from './WidgetBadge.svelte'
  import WidgetCard, { type Tone } from './WidgetCard.svelte'
  import { waitingText } from './waiting'
  import { servers } from '../stores/servers.svelte'

  let { serverID, size }: WidgetProps = $props()

  const w = t.widgets.memory
  const mon = t.monitor

  // Shares the collector with the menu bar and Monitor: one watch more, no command more.
  $effect(() => metrics.watch(serverID))

  const latest = $derived(metrics.latest(serverID))
  const history = $derived(metrics.history(serverID))
  const m = $derived(latest ? splitMemory(latest) : null)
  const level = $derived<MemLevel>(m ? memLevel(m.pct, settings.alertMem) : '')

  const TONE: Record<MemLevel, Tone> = { '': 'neutral', warn: 'warn', danger: 'danger' }
  const COLOR: Record<MemLevel, string> = {
    '': 'var(--widget-memory)',
    warn: 'var(--warn-on-dark)',
    danger: 'var(--danger-on-dark)',
  }

  const color = $derived(COLOR[level])
  /** Cache is the used color, faded: memory the system can take back. */
  const cacheColor = $derived(`color-mix(in srgb, ${color} 38%, transparent)`)
  const state = $derived(level === 'danger' ? w.almostFull : level === 'warn' ? w.filling : '')

  /**
   * The used size, its number large and its unit small, in at most three
   * digits so "812 MB" or "126 GB" still clears the ring; the exact size is
   * in the title.
   */
  const used = $derived(m ? splitUnit(formatBytesShort(m.used)) : { value: '', unit: '' })
  const usedExact = $derived(m ? formatBytes(m.used) : '')
  const pct = $derived(m ? splitUnit(formatPct(m.pct)) : { value: '', unit: '' })
  const ofTotal = $derived(m ? mon.ofTotal(formatBytes(m.total)) : '')
  const share = (part: number, whole: number) => (whole > 0 ? (part / whole) * 100 : 0)

  /** The legend's figure, its number and its unit apart, so only the number is heavy. */
  const short = (bytes: number) => splitUnit(formatBytesShort(bytes))

  const parts = $derived(
    m
      ? [
          { key: 'used', label: mon.used, value: m.used, color, short: short(m.used) },
          {
            key: 'cache',
            label: mon.cache,
            value: m.cache,
            color: cacheColor,
            short: short(m.cache),
          },
          {
            key: 'free',
            label: mon.free,
            value: m.free,
            color: 'var(--widget-track)',
            short: short(m.free),
          },
        ]
      : [],
  )
  const split = $derived(parts.map((p) => `${p.label} ${formatBytes(p.value)}`).join(' · '))
  const swap = $derived(m ? w.of(formatBytes(m.swapUsed), formatBytes(m.swapTotal)) : '')
</script>

<WidgetCard tone={TONE[level]} accent={LOOK.memory.accent}>
  {#if !m}
    <p class="wait">{waitingText(servers.list.find((x) => x.id === serverID))}</p>
  {:else if size === 'S'}
    <div class="chart">
      <Spark
        series={[{ values: history.map((s) => s.memUsed), color, area: true }]}
        times={history.map((s) => s.at)}
        max={m.total}
      />
    </div>
    <div class="s">
      <div class="text">
        <span class="title"
          ><WidgetBadge kind="memory" /><span class="label">{t.menubar.ram}</span></span
        >
        <span class="hero big" title={usedExact}>{used.value}<Unit text={used.unit} /></span>
        <span class="sub">{ofTotal}</span>
      </div>
      <Ring value={m.pct / 100} size={60} stroke={7} {color}>
        <span class="inner">{pct.value}<Unit text={pct.unit} size="same" glued /></span>
      </Ring>
    </div>
  {:else}
    <div class="m">
      <div class="head">
        <span class="title"
          ><WidgetBadge kind="memory" /><span class="label">{t.menubar.ram}</span></span
        >
        {#if state}<span class="state {level}">{state}</span>{/if}
      </div>
      <div class="top">
        <div class="text">
          <span class="hero" title={usedExact}>{used.value}<Unit text={used.unit} /></span>
          <span class="sub">{ofTotal}</span>
        </div>
        <Ring value={m.pct / 100} size={46} stroke={6} {color}>
          <span class="inner">{pct.value}<Unit text={pct.unit} size="same" glued /></span>
        </Ring>
      </div>
      <div title={split}>
        <Bar
          parts={parts.map((p) => ({ kind: p.key, count: share(p.value, m.total) }))}
          colors={Object.fromEntries(parts.map((p) => [p.key, p.color]))}
          height={8}
        />
      </div>
      <div class="legend">
        {#each parts as p (p.key)}
          <div class="part" title="{p.label} {formatBytes(p.value)}">
            <span class="key"
              ><i style:background={p.color}></i><span class="name">{p.label}</span></span
            >
            <span class="value">{p.short.value}<Unit text={p.short.unit} size="xs" /></span>
          </div>
        {/each}
      </div>
      {#if m.hasSwap}
        <div class="swap" title="{mon.swap} {swap}">
          <div class="line">
            <span class="label">{mon.swap}</span>
            <span class="figure">{swap}</span>
          </div>
          <Bar
            parts={[
              { kind: 'used', count: share(m.swapUsed, m.swapTotal) },
              { kind: 'free', count: Math.max(0, 100 - share(m.swapUsed, m.swapTotal)) },
            ]}
            colors={{ used: 'var(--widget-stopped)', free: 'var(--widget-track)' }}
            height={4}
          />
        </div>
      {/if}
    </div>
  {/if}
</WidgetCard>

<style>
  .s {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: 100%;
  }

  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .title {
    display: flex;
    min-width: 0;
    align-items: center;
    gap: 6px;
    margin-bottom: 2px;
  }

  .label {
    overflow: hidden;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xxs);
    font-weight: 600;
    letter-spacing: 0.05em;
    text-overflow: ellipsis;
    text-transform: uppercase;
    white-space: nowrap;
  }

  .hero {
    color: var(--fg-on-dark);
    font-size: 24px;
    font-variant-numeric: tabular-nums;
    font-weight: 650;
    line-height: 1.1;
    white-space: nowrap;
  }

  .hero.big {
    font-size: 30px;
  }

  .inner {
    color: var(--fg-on-dark);
    font-size: var(--text-xs);
    font-weight: 650;
  }

  .sub {
    overflow: hidden;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The history, faint, along the bottom of the small widget, below the figure. */
  .chart {
    position: absolute;
    right: 0;
    bottom: 0;
    left: 0;
    height: 22px;
    opacity: 0.55;
    pointer-events: none;
  }

  .m {
    display: flex;
    flex-direction: column;
    gap: 6px;
    height: 100%;
    min-height: 0;
  }

  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .head .title {
    margin-bottom: 0;
  }

  .state {
    font-size: var(--text-xs);
    font-weight: 600;
    white-space: nowrap;
  }

  .state.warn {
    color: var(--warn-on-dark);
  }

  .state.danger {
    color: var(--danger-on-dark);
  }

  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  /* Columns as wide as their words, spread over the row, so a short "Cache"
     leaves room for a long "Đã dùng"; a column only shrinks (and ellipsizes)
     when the three together do not fit. */
  .legend {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, max-content));
    justify-content: space-between;
    gap: 2px;
  }

  .part {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  /* Sentence case, not uppercase: three columns of about 49 px leave no room
     for a word like "ĐÃ DÙNG"; a longer word ends in an ellipsis, whole in the title. */
  .key {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
    color: var(--fg-on-dark-muted);
    font-size: 10px;
    font-weight: 600;
    white-space: nowrap;
  }

  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .key i {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 2px;
  }

  .value {
    overflow: hidden;
    color: var(--fg-on-dark);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .swap {
    display: flex;
    flex-direction: column;
    gap: 3px;
    margin-top: auto;
  }

  .line {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
  }

  .figure {
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xxs);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  .wait {
    margin: auto 0;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
  }
</style>
