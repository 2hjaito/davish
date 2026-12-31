<script lang="ts">
  import { t } from '../i18n'
  import { railDot, railItems } from '../servers/rail'
  import { servers } from '../stores/servers.svelte'
  import { ui } from '../stores/ui.svelte'
  import ServerMark from '../ui/ServerMark.svelte'
  import { LOOK } from './look'
  import type { WidgetProps } from './registry'
  import WidgetBadge from './WidgetBadge.svelte'
  import WidgetCard from './WidgetCard.svelte'

  let { serverID, size }: WidgetProps = $props()

  const w = t.widgets.servers

  // The servers in the menu's order, so the widget, the rail and ⌘1…⌘9 agree.
  const rows = $derived(railItems(servers.list))
  const connected = $derived(rows.filter((r) => r.state === 'connected').length)
  /**
   * As many as the size holds: four named rows, or one row of four system logos,
   * the last place going to "+n" when there are more.
   */
  const room = $derived(size === 'M' ? 4 : rows.length > 4 ? 3 : 4)
  const shown = $derived(rows.slice(0, room))
  const more = $derived(rows.length - shown.length)

  // While widgets are being moved, a press is for moving, not switching.
  const editing = $derived(ui.widgetEdit)

  function go(id: string) {
    if (!editing && id !== servers.activeId) servers.select(id)
  }
</script>

<WidgetCard accent={LOOK.servers.accent}>
  <div class="servers">
    <div class="head">
      <span class="title"
        ><WidgetBadge kind="servers" /><span class="label">{t.dock.servers}</span></span
      >
      {#if rows.length > 0}
        <span class="state" title={w.connected(connected, rows.length)}
          ><span class="on"></span>{connected}/{rows.length}</span
        >
      {/if}
    </div>
    {#if rows.length === 0}
      <p class="message">{t.servers.none}</p>
    {:else if size === 'M'}
      <ul>
        {#each shown as row (row.id)}
          {@const dot = railDot(row, serverID, new Set())}
          <li>
            <button
              class="row"
              class:current={row.id === serverID}
              aria-current={row.id === serverID ? 'true' : undefined}
              disabled={editing}
              title={`${row.user}@${row.host}`}
              onclick={() => go(row.id)}
            >
              <ServerMark server={row} size={22} />
              <span class="name">{row.name}</span>
              <span class="dot" data-tone={dot.tone}></span>
            </button>
          </li>
        {/each}
      </ul>
      {#if more > 0}
        <button class="more" disabled={editing} onclick={() => (ui.serverSwitch = true)}
          >{w.more(more)}</button
        >
      {/if}
    {:else}
      <div class="marks">
        {#each shown as row (row.id)}
          {@const dot = railDot(row, serverID, new Set())}
          <button
            class="mark"
            class:current={row.id === serverID}
            aria-current={row.id === serverID ? 'true' : undefined}
            aria-label={row.name}
            title={row.name}
            disabled={editing}
            onclick={() => go(row.id)}
          >
            <ServerMark server={row} size={30} />
            <span class="dot" data-tone={dot.tone}></span>
          </button>
        {/each}
        {#if more > 0}
          <button
            class="mark plus"
            aria-label={w.more(more)}
            title={w.more(more)}
            disabled={editing}
            onclick={() => (ui.serverSwitch = true)}>+{more}</button
          >
        {/if}
      </div>
    {/if}
  </div>
</WidgetCard>

<style>
  .servers {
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
    min-width: 0;
  }

  .title {
    display: flex;
    flex: none;
    align-items: center;
    gap: 6px;
  }

  .label {
    flex: none;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xxs);
    font-weight: 600;
    letter-spacing: 0.05em;
    text-transform: uppercase;
  }

  .state .on {
    display: inline-block;
    width: 6px;
    height: 6px;
    margin-right: 5px;
    border-radius: 50%;
    background: var(--ok-on-dark);
    vertical-align: 1px;
  }

  .state {
    font-variant-numeric: tabular-nums;
    overflow: hidden;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  button {
    margin: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }

  button:disabled {
    cursor: inherit;
  }

  /* The small size: the servers as their system logos, the one in front ringed. */
  .marks {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: auto 0;
  }

  .mark {
    position: relative;
    display: flex;
    flex: none;
    padding: 0;
    border-radius: 9px;
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .mark :global(svg) {
    display: block;
    border-radius: 9px;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.35);
  }

  .mark:not(:disabled):hover {
    transform: translateY(-1px);
  }

  .mark.current {
    box-shadow:
      0 0 0 2px var(--widget-base),
      0 0 0 3.5px var(--fg-on-dark);
  }

  .mark .dot {
    position: absolute;
    right: -2px;
    bottom: -2px;
    border: 2px solid var(--widget-base);
  }

  .mark.plus {
    align-items: center;
    justify-content: center;
    width: 30px;
    height: 30px;
    background: var(--widget-track);
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
    font-weight: 600;
  }

  /* The medium size: named rows. */
  ul {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-height: 0;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 3px 6px 3px 3px;
    border-radius: 8px;
    text-align: left;
  }

  .row :global(svg) {
    flex: none;
    border-radius: 6px;
  }

  .row:not(:disabled):hover {
    background: rgba(255, 255, 255, 0.07);
  }

  .row.current {
    background: rgba(255, 255, 255, 0.11);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    color: var(--fg-on-dark);
    font-size: var(--text-sm);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .row.current .name {
    font-weight: 600;
  }

  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--widget-stopped);
  }

  .dot[data-tone='ok'] {
    background: var(--ok-on-dark);
  }

  .dot[data-tone='bad'] {
    background: var(--danger-on-dark);
  }

  .dot[data-tone='busy'] {
    background: var(--warn-on-dark);
  }

  .more {
    align-self: flex-start;
    margin-top: auto;
    padding: 2px 6px;
    border-radius: 6px;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
  }

  .more:not(:disabled):hover {
    color: var(--fg-on-dark);
  }

  .message {
    margin: auto 0;
    color: var(--fg-on-dark-muted);
    font-size: var(--text-xs);
  }
</style>
