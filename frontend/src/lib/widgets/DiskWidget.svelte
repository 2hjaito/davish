<script lang="ts">
  import { CELL_H } from '../shell/iconGrid'
  import { formatBytes, formatPct } from '../format'
  import { t } from '../i18n'
  import { metrics } from '../stores/metrics.svelte'
  import { settings } from '../stores/settings.svelte'
  import Bar from './Bar.svelte'
  import { type DiskLevel, summarizeMounts } from './diskUsage'
  import { LOOK } from './look'
  import { splitUnit } from './gauge'
  import type { WidgetProps } from './registry'
  import Ring from './Ring.svelte'
  import Unit from './Unit.svelte'
  import WidgetBadge from './WidgetBadge.svelte'
  import WidgetCard, { type Tone } from './WidgetCard.svelte'
  import { waitingText } from './waiting'
  import { servers } from '../stores/servers.svelte'

  let { serverID, size, rows: drawn }: WidgetProps = $props()

  const d = t.widgets.disk

  // Shares the collector with the menu bar and Monitor: one watch more, no command more.
  $effect(() => metrics.watch(serverID))

  const latest = $derived(metrics.latest(serverID))
  const s = $derived(latest ? summarizeMounts(latest.mounts, settings.alertDisk) : null)

  const TONE: Record<DiskLevel, Tone> = { '': 'neutral', warn: 'warn', danger: 'danger' }
  const COLOR: Record<DiskLevel, string> = {
    '': 'var(--widget-disk)',
    warn: 'var(--warn-on-dark)',
    danger: 'var(--danger-on-dark)',
  }

  const tone = $derived<Tone>(s ? TONE[s.level] : 'neutral')
  const state = $derived(
    s?.level === 'danger' ? d.almostFull : s?.level === 'warn' ? d.filling : '',
  )

  // How many mounts fit: four in the two-row card, six in the three-row one,
  // which is what the tall size is for. Five were attempted before, and a
  // server with four mounts had the last one cut in half.
  // How many mounts fit comes from the height drawn, not from the size's
  // name: a widget nudged half a row taller shows one more (#677). A mount
  // row is 40px, the card's head and padding take the first 40.
  const NAMED = $derived(
    drawn === undefined
      ? size === 'L'
        ? 6
        : 4
      : Math.max(1, Math.floor((drawn * CELL_H - 40) / 40)),
  )
  const shown = $derived(s ? s.rows.slice(0, NAMED) : [])
  const more = $derived(s ? s.rows.length - shown.length : 0)
  const top = $derived(s?.fullest ?? null)
  /** The used size, its number large and its unit small. */
  const used = $derived(top ? splitUnit(formatBytes(top.used)) : { value: '', unit: '' })
  /** The share of the fullest mount, its per cent sign quiet beside the number. */
  const pct = $derived(top ? splitUnit(formatPct(top.pct)) : { value: '', unit: '' })
</script>

<WidgetCard {tone} accent={LOOK.disk.accent}>
  {#if !s || !top}
    <p class="wait">{s ? d.none : waitingText(servers.list.find((x) => x.id === serverID))}</p>
  {:else if size === 'S'}
    <div class="s">
      <div class="text">
        <span class="title">
          <WidgetBadge kind="disk" />
          <span class="label">{t.apps.disk} <span class="path">{top.path}</span></span>
        </span>
        <span class="hero">{used.value}<Unit text={used.unit} /></span>
        <span class="sub" title={d.of(formatBytes(top.used), formatBytes(top.size))}>
          {d.ofTotal(formatBytes(top.size))}
        </span>
      </div>
      <Ring value={top.pct / 100} size={60} stroke={7} color={COLOR[top.level]}>
        <span class="inner">{pct.value}<Unit text={pct.unit} size="same" glued /></span>
      </Ring>
    </div>
  {:else}
    <div class="m">
      <div class="head">
        <span class="title"
          ><WidgetBadge kind="disk" /><span class="label">{t.apps.disk}</span></span
        >
        {#if state}<span class="state {tone}">{state}</span>{/if}
      </div>
      <ul class={size.toLowerCase()}>
        {#each shown as r (r.path)}
          {@const share = splitUnit(formatPct(r.pct))}
          <li title={d.of(formatBytes(r.used), formatBytes(r.size))}>
            <div class="line">
              <span class="name">{r.path}</span>
              <span class="pct {r.level}"
                >{share.value}<Unit text={share.unit} size="xs" glued /></span
              >
            </div>
            <Bar
              parts={[
                { kind: 'used', count: r.pct },
                { kind: 'free', count: Math.max(0, 100 - r.pct) },
              ]}
              colors={{ used: COLOR[r.level], free: 'var(--widget-track)' }}
              height={5}
            />
            <span class="sub">{d.of(formatBytes(r.used), formatBytes(r.size))}</span>
          </li>
        {/each}
        {#if more > 0}<li class="more">{d.more(more)}</li>{/if}
      </ul>
    </div>
  {/if}
</WidgetCard>

<style>
  .s {
    container-type: inline-size;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    height: 100%;
  }

  /* A small card on a phone is about 120px wide: "431 GB" beside a 60px
     ring ran under it. There the number and the ring both get smaller. */
  @container (max-width: 150px) {
    .text .hero {
      font-size: 22px;
    }

    .s > :global(.ring) {
      width: 44px !important;
      height: 44px !important;
    }

    .s .inner {
      font-size: var(--text-xxs);
    }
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

  .path {
    margin-left: 2px;
    letter-spacing: 0;
    text-transform: none;
  }

  .hero {
    color: var(--fg-on-dark);
    font-size: 30px;
    font-variant-numeric: tabular-nums;
    font-weight: 650;
    line-height: 1.1;
    white-space: nowrap;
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

  .m {
    display: flex;
    flex-direction: column;
    gap: 6px;
    height: 100%;
    min-height: 0;
  }

  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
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

  ul {
    display: flex;
    flex-direction: column;
    gap: 7px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }

  li .sub {
    font-size: var(--text-xxs);
  }

  .line {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    min-width: 0;
    font-size: var(--text-sm);
  }

  .name {
    overflow: hidden;
    color: var(--fg-on-dark);
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .pct {
    color: var(--fg-on-dark);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
  }

  .pct.warn {
    color: var(--warn-on-dark);
  }

  .pct.danger {
    color: var(--danger-on-dark);
  }

  li.more {
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
  }

  .wait {
    margin: auto 0;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
  }
</style>
