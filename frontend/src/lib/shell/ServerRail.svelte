<script lang="ts">
  import { t } from '../i18n'
  import { activeRow, railItems } from '../servers/rail'
  import { servers } from '../stores/servers.svelte'
  import { displayOrder } from './groups'

  // The rail is the server menu, sideways: same order, same dots, a click
  // switches the desktop and nothing else. Folded it is a column of dots with
  // the numerals ⌘1…⌘9 use; hovering or focusing it widens over the desktop,
  // so no window moves when the pointer crosses it.
  const rows = $derived(railItems(displayOrder(servers.list)))
  const current = $derived(activeRow(rows, servers.activeId))
</script>

<nav class="rail glass" aria-label={t.settings.serverRail}>
  {#each rows as row (row.id)}
    <button
      class="row"
      class:active={row.id === servers.activeId}
      aria-current={row.id === servers.activeId ? 'true' : undefined}
      title={row.numbered ? `${row.index}. ${row.name}` : row.name}
      onclick={() => servers.select(row.id)}
    >
      <span class="dot" class:on={row.state === 'connected'} class:bad={row.state === 'failed'}
      ></span>
      {#if row.numbered}<span class="index">{row.index}</span>{/if}
      <span class="text">
        <span class="name">{row.name}</span>
        <span class="host">{row.user}@{row.host}</span>
      </span>
    </button>
  {:else}
    <p class="empty">{t.servers.none}</p>
  {/each}
</nav>

{#if current}
  <span class="visually-hidden">{t.dock.servers}: {current.name}</span>
{/if}

<style>
  .rail {
    position: fixed;
    top: calc(var(--menubar-h) + 10px);
    left: 10px;
    bottom: 84px;
    z-index: 850;
    display: flex;
    flex-direction: column;
    gap: 2px;
    width: 46px;
    padding: 6px 5px;
    border-radius: var(--dock-radius);
    overflow-x: hidden;
    overflow-y: auto;
    transition: width var(--dur) var(--ease-out);
    /* Folded it must not take the pointer when it is not wanted. */
    pointer-events: auto;
  }

  .rail:hover,
  .rail:focus-within {
    width: 240px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 30px;
    padding: 4px 6px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--fg);
    font: inherit;
    text-align: left;
    white-space: nowrap;
    cursor: default;
  }

  .row.active {
    background: var(--selection);
  }

  .row:hover {
    background: var(--hover, var(--selection));
  }

  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--fg-faint);
  }

  .dot.on {
    background: var(--ok);
  }

  .dot.bad {
    background: var(--danger);
  }

  .index {
    flex: none;
    width: 12px;
    color: var(--fg-muted);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
    text-align: right;
  }

  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
    opacity: 0;
    transition: opacity var(--dur) var(--ease-out);
  }

  .rail:hover .text,
  .rail:focus-within .text {
    opacity: 1;
  }

  .name,
  .host {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .name {
    font-size: 13px;
    font-weight: 550;
  }

  .host {
    color: var(--fg-muted);
    font-size: 11px;
  }

  .empty {
    margin: 0;
    padding: 6px;
    color: var(--fg-muted);
    font-size: 11px;
  }

  .visually-hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
</style>
