<script lang="ts">
  // The physical disks and what each says about its health (#704): one row
  // per disk, its verdict as one dot, its temperature on the right.
  import type { Smart, SmartDisk } from '../../lib/api/disk'
  import { t } from '../../lib/i18n'
  import NotInstalled from '../../lib/ui/NotInstalled.svelte'

  interface Props {
    serverID: string
    smart: Smart | null
    query: string
    selected: string | null
    onselect: (device: string) => void
    /** Read again as root, through the sudo prompt. */
    onroot: () => void
    /** Reads again, after smartmontools was installed. */
    onretry: () => void
  }

  let { serverID, smart, query, selected, onselect, onroot, onretry }: Props = $props()
  const s = $derived(t.disk.smart)

  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return (smart?.disks ?? []).filter(
      (d) => !q || d.device.toLowerCase().includes(q) || (d.model ?? '').toLowerCase().includes(q),
    )
  })

  /** ok, bad or off: the one colour of the dot. */
  const tone = (d: SmartDisk) => (d.passed === true ? 'ok' : d.passed === false ? 'bad' : 'off')
</script>

<div class="rows">
  {#if smart === null}
    <p class="muted pad">{s.loading}</p>
  {:else if !smart.installed}
    <p class="muted pad">{s.missing}</p>
    <div class="pad">
      <NotInstalled compact {serverID} tool="smartmontools" name="smartmontools" {onretry} />
    </div>
  {:else if smart.needsRoot}
    <p class="muted pad">{s.needsRoot}</p>
    {#if smart.askSudo}
      <div class="pad"><button class="btn small" onclick={onroot}>{s.readAsRoot}</button></div>
    {/if}
  {:else if smart.disks.length === 0}
    <p class="muted pad">{s.none}</p>
  {/if}
  {#if smart && !smart.needsRoot}
    {#each shown as d (d.device)}
      <button class="row" class:sel={selected === d.device} onclick={() => onselect(d.device)}>
        <span class="dot {tone(d)}"></span>
        <span class="name"
          ><span class="mono">{d.device}</span>
          {#if d.model}<span class="dim">{d.model}</span>{/if}</span
        >
        <span class="temp">{d.temp !== undefined ? `${d.temp} °C` : ''}</span>
      </button>
    {/each}
  {/if}
</div>

<style>
  .rows {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    padding: 4px 6px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
    cursor: default;
    height: 30px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--item-radius);
    background: none;
    text-align: left;
    font-size: var(--text-sm);
  }

  .row.sel {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .dim {
    margin-left: 6px;
    color: var(--fg-subtle);
    font-size: var(--text-xs);
  }

  .row.sel .dim {
    color: inherit;
    opacity: 0.75;
  }

  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--offline);
  }

  .dot.ok {
    background: var(--ok);
  }

  .dot.bad {
    background: var(--danger);
  }

  .temp {
    width: 56px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .pad {
    padding: 4px 10px;
  }

  .muted {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .small {
    padding: 2px 10px;
    font-size: var(--text-sm);
  }
</style>
