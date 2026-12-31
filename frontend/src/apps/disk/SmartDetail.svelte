<script lang="ts">
  // One disk's S.M.A.R.T. in full (#704): the facts, then the attribute
  // table as smartctl -A prints it, or an NVMe drive's health log. Rows at
  // or below their threshold, or that once failed, are marked.
  import type { SmartAttr, SmartDisk } from '../../lib/api/disk'
  import { formatBytes } from '../../lib/format'
  import { t } from '../../lib/i18n'

  interface Props {
    disk: SmartDisk
  }

  let { disk }: Props = $props()
  const s = $derived(t.disk.smart)

  const verdict = $derived(
    disk.asleep
      ? s.asleep
      : disk.passed === true
        ? s.passed
        : disk.passed === false
          ? s.failed
          : s.unknown,
  )
  const low = (a: SmartAttr) => (a.thresh > 0 && a.value <= a.thresh) || a.whenFailed !== '-'

  // smartctl -A's own column names, as a person would look them up.
  const COLS = [
    'ID#',
    'ATTRIBUTE_NAME',
    'VALUE',
    'WORST',
    'THRESH',
    'TYPE',
    'UPDATED',
    'WHEN_FAILED',
    'RAW_VALUE',
  ]
</script>

<h3>{disk.model ?? disk.device}</h3>
<dl class="facts">
  <dt>{t.disk.smart.health}</dt>
  <dd class:bad={disk.passed === false}>{verdict}</dd>
  {#if disk.model}<dt>{s.device}</dt>
    <dd class="mono">{disk.device}</dd>{/if}
  {#if disk.kind}<dt>{s.type}</dt>
    <dd>{s.kinds[disk.kind]}</dd>{/if}
  {#if disk.capacity}<dt>{s.capacity}</dt>
    <dd>{formatBytes(disk.capacity)}</dd>{/if}
  {#if disk.temp !== undefined}<dt>{s.temperature}</dt>
    <dd>{disk.temp} °C</dd>{/if}
</dl>

{#if disk.error}
  <p class="muted mono">{disk.error}</p>
{/if}

{#if disk.attrs?.length}
  <h4>{s.attrs}</h4>
  <div class="scroll">
    <table>
      <thead>
        <tr
          >{#each COLS as c (c)}<th>{c}</th>{/each}</tr
        >
      </thead>
      <tbody>
        {#each disk.attrs as a (a.id)}
          <tr class:low={low(a)} title={low(a) ? s.low : undefined}>
            <td>{a.id}</td>
            <td class="attr">{a.name}</td>
            <td>{String(a.value).padStart(3, '0')}</td>
            <td>{String(a.worst).padStart(3, '0')}</td>
            <td>{String(a.thresh).padStart(3, '0')}</td>
            <td>{a.type}</td>
            <td>{a.updated}</td>
            <td>{a.whenFailed}</td>
            <td>{a.raw}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{:else if disk.nvme?.length}
  <h4>{s.nvmeLog}</h4>
  <dl class="facts nvme">
    {#each disk.nvme as f (f.name)}<dt>{f.name}</dt>
      <dd class="num">{f.value}</dd>{/each}
  </dl>
{/if}

<p class="hint">{s.readOnly}</p>

<style>
  h3 {
    margin: 0 0 8px;
    font-size: var(--text-lg);
    overflow-wrap: anywhere;
  }

  h4 {
    margin: 16px 0 6px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .facts {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 4px 14px;
    margin: 0;
    font-size: var(--text-sm);
  }

  dt {
    color: var(--fg-muted);
  }

  dd {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  dd.bad {
    color: var(--danger);
    font-weight: 600;
  }

  .num {
    font-variant-numeric: tabular-nums;
  }

  .scroll {
    overflow-x: auto;
  }

  table {
    border-collapse: collapse;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  th {
    padding: 3px 8px 3px 0;
    color: var(--fg-muted);
    font-weight: 600;
    text-align: left;
  }

  td {
    padding: 3px 8px 3px 0;
    border-top: 1px solid var(--divider-soft);
  }

  .attr {
    font-weight: 600;
  }

  tr.low td {
    color: var(--danger);
  }

  .muted {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .hint {
    margin-top: 14px;
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }
</style>
