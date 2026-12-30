<script lang="ts">
  import type { DiskUse } from '../../lib/api/docker'
  import { toUserError } from '../../lib/api/errors'
  import { monitorSystemInfo, type SystemInfo } from '../../lib/api/monitor'
  import { hasRuntime } from '../../lib/api/runtime'
  import { formatBytes, formatDuration, formatPct } from '../../lib/format'
  import { locale, t } from '../../lib/i18n'
  import type { Sample } from '../../lib/stores/metrics.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { openDisk } from '../../lib/wm/intents.svelte'
  import { backend as dockerBackend } from '../docker/backend'
  import Card from './Card.svelte'
  import ReadmeDialog from './ReadmeDialog.svelte'
  import { useByMount } from './dockerDisks'
  import { mockInfo } from './mock'

  interface Props {
    serverID: string
    /** Live figures (cores, memory, uptime) the info script does not read. */
    latest: Sample
  }

  let { serverID, latest }: Props = $props()

  const m = t.monitor
  const si = t.monitor.sysinfo

  let info = $state.raw<SystemInfo | null>(null)
  let error = $state('')
  /** Docker's data and the containers' mounts; null without docker or access. */
  let docker = $state.raw<DiskUse | null>(null)
  let showBridges = $state(false)
  /** The README dialog is open. */
  let readme = $state(false)

  $effect(() => {
    const id = serverID
    let stopped = false
    info = null
    error = ''
    docker = null
    const load = hasRuntime ? monitorSystemInfo(id) : Promise.resolve(mockInfo)
    load.then(
      (i) => {
        if (!stopped) info = i
      },
      (e: unknown) => {
        if (!stopped) error = toUserError(e).message
      },
    )
    // Optional: no docker, no access or a sudo password to ask just leaves it out.
    dockerBackend.diskUse(id).then(
      (u) => {
        if (!stopped) docker = u
      },
      () => {},
    )
    return () => {
      stopped = true
    }
  })

  const or = (v: string | undefined) => v || m.unknown

  const booted = $derived(
    info?.bootTime
      ? new Date(info.bootTime * 1000).toLocaleString(locale, {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
          hour: '2-digit',
          minute: '2-digit',
        })
      : '',
  )

  type Row = [string, string]
  const systemRows = $derived.by((): Row[] => {
    if (!info) return []
    const up = formatDuration(latest.uptime, t.units)
    const out: Row[] = [
      [m.hostname, or(info.hostname)],
      [si.osKernel, or(info.os)],
      [m.kernel, or(info.kernel)],
      [si.booted, booted ? `${booted} · ${up}` : up],
    ]
    if (info.timezone) out.push([si.timezone, info.timezone])
    if (info.systemd) out.push(['systemd', info.systemd])
    out.push([si.users, info.users?.length ? info.users.join(', ') : si.noUsers])
    return out
  })
  const hardwareRows = $derived.by((): Row[] => {
    if (!info) return []
    const threads = info.threads || latest.cores.length
    // Swap in use is live, from the same readings as the charts above.
    const swap = latest.swapTotal || info.swapTotal || 0
    const out: Row[] = [
      [si.cpu, or(info.cpuModel)],
      [si.coresLabel, si.layout(info.cores ?? 0, threads, info.sockets ?? 0)],
      [m.memory, formatBytes(info.memTotal || latest.memTotal)],
      [m.swap, swap > 0 ? `${formatBytes(latest.swapUsed)} / ${formatBytes(swap)}` : si.noSwap],
    ]
    // A GPU only when there is one: nvidia-smi, the kernel or Windows reported it.
    for (const g of latest.gpus)
      out.push([
        latest.gpus.length > 1 ? `${m.gpu} ${g.index}` : m.gpu,
        g.util >= 0 ? `${g.name} · ${formatPct(g.util)}` : g.name,
      ])
    out.push([m.arch, or(info.arch)], [m.virt, info.virt || m.bareMetal])
    return out
  })

  const mountPoints = $derived(
    (info?.disks ?? []).flatMap((d) => (d.parts ?? []).flatMap((p) => (p.mount ? [p.mount] : []))),
  )
  const byMount = $derived(docker ? useByMount(docker, mountPoints) : new Map())
  /** Live use of each mounted folder, for the phone's tiles. */
  const live = $derived(new Map(latest.mounts.map((x) => [x.path, x])))
  /** "39,6 GB" as its number and its unit, the unit set smaller. */
  function split(text: string): [string, string] {
    const i = text.lastIndexOf(' ')
    return i < 0 ? [text, ''] : [text.slice(0, i), text.slice(i + 1)]
  }

  // Docker bridges add a row per network; they fold into one.
  const hosts = $derived((info?.interfaces ?? []).filter((n) => n.kind !== 'docker'))
  const bridges = $derived((info?.interfaces ?? []).filter((n) => n.kind === 'docker'))
</script>

{#snippet rows(list: Row[])}
  <dl>
    {#each list as [label, value] (label)}
      <dt>{label}</dt>
      <dd>{value}</dd>
    {/each}
  </dl>
{/snippet}

{#snippet ifaceRow(n: NonNullable<SystemInfo['interfaces']>[number])}
  <tr class:off={!n.up}>
    <td class="mono">
      <span class="dot" class:up={n.up} title={n.up ? '' : si.down}></span>{n.name}
    </td>
    <td><span class="kind {n.kind}">{si.ifKinds[n.kind]}</span></td>
    <td class="mono addrs">{n.addrs?.join(', ') || '--'}</td>
  </tr>
{/snippet}

{#if error}
  <p class="error"><Icon name="warning" size={13} />{error}</p>
{:else if info}
  <div class="machine">
    <div class="pair">
      <Card title={si.system} icon="server">
        {#snippet aside()}
          <button type="button" class="readme-open" onclick={() => (readme = true)}
            >{t.monitor.readme.open}</button
          >
        {/snippet}
        {@render rows(systemRows)}
      </Card>
      <Card title={si.hardware} icon="cpu">{@render rows(hardwareRows)}</Card>
    </div>

    <Card title={si.disks} icon="disk">
      {#if info.disks?.length && import.meta.env.MODE === 'mobile'}
        <!-- A narrow phone: a tile per partition, its free space first. -->
        <div class="drives">
          {#each info.disks as d (d.name)}
            <div class="drive">
              {#if d.kind}<span class="kind {d.kind}">{si.kinds[d.kind]}</span>{/if}
              <strong>{d.model || d.name}</strong>
              {#if d.model}<span class="muted">{d.name}</span>{/if}
              <span class="size">{formatBytes(d.size)}</span>
            </div>
            <div class="tiles">
              {#each d.parts ?? [] as p (p.name)}
                {@const now = p.mount ? live.get(p.mount) : undefined}
                {@const use = p.mount ? byMount.get(p.mount) : undefined}
                <div class="tile">
                  {#if p.mount}
                    {@const mount = p.mount}
                    <button
                      class="link mono where"
                      title={si.openDisk}
                      onclick={() => openDisk(serverID, mount)}>{mount}</button
                    >
                  {:else}
                    <span class="mono muted where">{p.name}</span>
                  {/if}
                  {#if now}
                    {@const [n, unit] = split(formatBytes(now.avail))}
                    <div class="big">{n}<small>{unit} {m.free.toLowerCase()}</small></div>
                    <div class="bar" class:full={now.pct >= 90}>
                      <span style:width="{Math.min(100, now.pct)}%"></span>
                    </div>
                  {/if}
                  <div class="muted under">
                    {[p.fstype, formatBytes(p.size)].filter(Boolean).join(' · ')}
                  </div>
                  {#if use?.root || use?.owners.length}
                    <div class="chips">
                      {#if use.root}<span class="kind docker">Docker</span>{/if}
                      {#each use.owners as o (o)}<span class="chip">{o}</span>{/each}
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
          {/each}
        </div>
      {/if}
      {#if info.disks?.length}
        <table class="mon-table drives-table">
          <thead>
            <tr>
              <th>{si.colMount}</th>
              <th>{si.colFs}</th>
              <th class="num">{si.colSize}</th>
              {#if docker}<th>{si.colDocker}</th>{/if}
            </tr>
          </thead>
          <tbody>
            {#each info.disks as d (d.name)}
              <tr class="disk">
                <td colspan="2">
                  {#if d.kind}<span class="kind {d.kind}">{si.kinds[d.kind]}</span>{/if}
                  <strong>{d.model || d.name}</strong>
                  {#if d.model}<span class="muted">{d.name}</span>{/if}
                </td>
                <td class="num"><strong>{formatBytes(d.size)}</strong></td>
                {#if docker}<td></td>{/if}
              </tr>
              {#each d.parts ?? [] as p (p.name)}
                {@const use = p.mount ? byMount.get(p.mount) : undefined}
                <tr>
                  <td class="indent">
                    {#if p.mount}
                      {@const mount = p.mount}
                      <button
                        class="link mono"
                        title={si.openDisk}
                        onclick={() => openDisk(serverID, mount)}>{mount}</button
                      >
                    {:else}
                      <span class="mono muted">{p.name}</span>
                    {/if}
                  </td>
                  <td class="muted">{p.fstype || '--'}</td>
                  <td class="num">{formatBytes(p.size)}</td>
                  {#if docker}
                    <td class="owners" title={use?.owners.join(', ')}>
                      {#if use?.root}<span class="kind docker" title={docker.rootDir}>Docker</span
                        >{/if}{use?.owners.join(' · ') ?? ''}
                    </td>
                  {/if}
                </tr>
              {/each}
            {/each}
          </tbody>
        </table>
        {#if docker}
          <p class="foot muted">{si.dockerLine(docker.version, docker.rootDir)}</p>
        {/if}
      {:else}
        <p class="muted">{si.noDisks}</p>
      {/if}
    </Card>

    <Card title={si.network} icon="network">
      {#if hosts.length || bridges.length}
        <table class="mon-table stack ifaces">
          <thead>
            <tr>
              <th>{si.colIface}</th>
              <th>{si.colKind}</th>
              <th>{si.colAddr}</th>
            </tr>
          </thead>
          <tbody>
            {#each hosts as n (n.name)}{@render ifaceRow(n)}{/each}
            {#if bridges.length}
              <tr class="fold">
                <td colspan="3">
                  <button
                    class="link"
                    aria-expanded={showBridges}
                    onclick={() => (showBridges = !showBridges)}
                  >
                    <span class="chev" class:open={showBridges}
                      ><Icon name="chevronRight" size={12} /></span
                    >
                    {si.bridges(bridges.length)}
                    <span class="muted">· {showBridges ? si.hide : si.show}</span>
                  </button>
                </td>
              </tr>
              {#if showBridges}
                {#each bridges as n (n.name)}{@render ifaceRow(n)}{/each}
              {/if}
            {/if}
          </tbody>
        </table>
      {:else}
        <p class="muted">{si.noNet}</p>
      {/if}
      {#if info.gateway || info.dns?.length}
        <p class="foot muted">
          {#if info.gateway}{si.gateway}
            <span class="mono">{info.gateway}</span>{info.gatewayDev
              ? ` (${info.gatewayDev})`
              : ''}{/if}{#if info.gateway && info.dns?.length}&nbsp;·&nbsp;{/if}{#if info.dns?.length}{si.dns}
            <span class="mono">{info.dns.join(', ')}</span>{/if}
        </p>
      {/if}
    </Card>
  </div>
{/if}

<ReadmeDialog {serverID} open={readme} onclose={() => (readme = false)} />

<style>
  /* A quiet text button in the card's corner, like the section links. */
  .readme-open {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font-size: var(--text-xs);
    font-weight: 600;
  }

  .machine {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-top: 14px;
  }

  /* Two cards side by side, as tall as each other. */
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
    gap: 12px;
  }

  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 8px 20px;
    margin: 0;
    font-size: var(--text-md);
  }

  dt {
    color: var(--fg-muted);
  }

  dd {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
    font-weight: 500;
  }

  .error {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 14px 0 0;
    font-size: var(--text-sm);
    color: var(--warn);
  }

  .muted {
    color: var(--fg-muted);
  }

  p.muted {
    margin: 0;
    font-size: var(--text-sm);
  }

  .mono {
    font-family: var(--font-mono);
    font-size: var(--text-sm);
  }

  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  /* A drive heads its partitions: no stripe or hover, a rule above the next one. */
  :global(.mon-table) tbody tr.disk td {
    background: none;
  }

  tr.disk:not(:first-child) td {
    border-top: 1px solid var(--divider-soft);
  }

  tr.disk strong {
    font-weight: 600;
  }

  tr.disk .kind {
    margin-right: 8px;
  }

  tr.disk .muted {
    margin-left: 6px;
    font-size: var(--text-sm);
  }

  td.indent {
    padding-left: 22px;
  }

  td.owners {
    max-width: 320px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  td.owners .kind {
    margin-right: 8px;
  }

  td.addrs {
    white-space: normal;
  }

  tr.off td {
    color: var(--fg-muted);
  }

  .dot {
    display: inline-block;
    width: 7px;
    height: 7px;
    margin-right: 8px;
    border-radius: 50%;
    background: var(--fg-subtle);
    vertical-align: middle;
  }

  .dot.up {
    background: var(--ok);
  }

  .link {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 0;
    padding: 0;
    background: none;
    font: inherit;
    color: var(--accent);
  }

  .link.mono {
    font-family: var(--font-mono);
    font-size: var(--text-sm);
  }

  .link:hover {
    text-decoration: underline;
  }

  tr.fold .link {
    color: var(--fg);
  }

  tr.fold .link:hover {
    text-decoration: none;
  }

  .chev {
    display: flex;
    transition: rotate var(--dur-fast) var(--ease-out);
  }

  .chev.open {
    rotate: 90deg;
  }

  .foot {
    padding-top: 10px;
    border-top: 1px solid var(--divider-soft);
  }

  .kind {
    display: inline-block;
    padding: 0 6px;
    border-radius: 6px;
    font-size: var(--text-xs);
    font-weight: 600;
    line-height: 18px;
    background: var(--fill-soft);
    color: var(--fg-muted);
  }

  .kind.nvme,
  .kind.lan,
  .kind.docker {
    background: var(--accent-soft);
    color: var(--accent);
  }

  .kind.hdd {
    background: color-mix(in srgb, var(--warn) 18%, transparent);
    color: var(--warn);
  }

  .kind.vpn {
    background: color-mix(in srgb, var(--ok) 18%, transparent);
    color: var(--ok);
  }
  /* A narrow phone: each interface stacks, its name and kind on top, its
     addresses under them, so no column pushes the page sideways. */
  :global([data-phone]:not([data-wide])) table.stack,
  :global([data-phone]:not([data-wide])) table.stack tbody {
    display: block;
  }

  :global([data-phone]:not([data-wide])) table.stack thead {
    display: none;
  }

  :global([data-phone]:not([data-wide])) table.stack tr {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    column-gap: 10px;
    row-gap: 2px;
    padding: 7px 8px;
    border-radius: var(--control-radius);
  }

  :global([data-phone]:not([data-wide])) table.stack tbody tr:nth-child(even) {
    background: var(--row-stripe);
  }

  :global([data-phone]:not([data-wide])) table.stack td {
    display: block;
    height: auto;
    padding: 0;
    max-width: none;
    background: none;
    border: 0;
    border-radius: 0;
    order: 4;
    min-width: 0;
    white-space: normal;
    overflow-wrap: anywhere;
  }

  :global([data-phone]:not([data-wide])) table.stack td:first-child {
    order: 1;
    flex: 1 1 0;
  }

  :global([data-phone]:not([data-wide])) table.ifaces td:nth-child(2) {
    order: 2;
    white-space: nowrap;
  }

  :global([data-phone]:not([data-wide])) table.stack tr::after {
    content: '';
    order: 3;
    flex-basis: 100%;
  }

  :global([data-phone]:not([data-wide])) table.ifaces td.addrs {
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  :global([data-phone]:not([data-wide])) table.ifaces td.addrs {
    padding-left: 15px;
  }
  .drives {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .drives {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  :global([data-phone]:not([data-wide])) .drives-table {
    display: none;
  }

  .drive {
    display: flex;
    align-items: baseline;
    gap: 6px;
    min-width: 0;
    margin-top: 4px;
  }

  .drive strong {
    font-weight: 600;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .drive .muted {
    font-size: var(--text-sm);
  }

  .drive .size {
    margin-inline-start: auto;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
    gap: 8px;
  }

  .tile {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
    padding: 10px 12px;
    border-radius: var(--item-radius);
    background: var(--fill-soft);
  }

  .big {
    font-size: var(--text-lg);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    line-height: 1.1;
  }

  .big small {
    margin-inline-start: 4px;
    font-size: var(--text-xs);
    font-weight: 500;
    color: var(--fg-muted);
  }

  .where {
    align-self: flex-start;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .bar {
    height: 4px;
    margin: 2px 0;
    border-radius: 2px;
    background: var(--fill-track);
    overflow: hidden;
  }

  .bar span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--accent);
  }

  .bar.full span {
    background: var(--warn);
  }

  .under {
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 2px;
  }

  .chip {
    padding: 0 6px;
    border-radius: 6px;
    background: var(--fill-soft);
    font-size: var(--text-xs);
    overflow-wrap: anywhere;
  }
</style>
