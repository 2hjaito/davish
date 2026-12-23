<script lang="ts">
  import { t } from '../i18n'
  import { activeRow, railDot, railItems } from '../servers/rail'
  import { notifications } from '../stores/notifications.svelte'
  import { servers, type Server } from '../stores/servers.svelte'
  import { ui } from '../stores/ui.svelte'
  import { displayOrder, sections } from './groups'

  // The rail is the server menu, sideways: same order, same dots, same folder
  // headings and the same actions on a right click. Folded it is a column of
  // dots with the numerals ⌘1…⌘9 use; hovering or focusing it widens over the
  // desktop, so no window moves when the pointer crosses it.
  const rows = $derived(railItems(displayOrder(servers.list)))
  const current = $derived(activeRow(rows, servers.activeId))
  // The menu draws folders as headings; the rail does the same, so a folder
  // reads as a folder and the numbering still follows the menu.
  const groups = $derived(sections(servers.list))
  const rowOf = $derived(new Map(rows.map((r) => [r.id, r])))

  /** The context menu, at the pointer, on the server it belongs to. */
  let menu = $state<{ id: string; x: number; y: number } | null>(null)
  let dragging = $state<string | null>(null)

  function openMenu(e: MouseEvent, id: string) {
    e.preventDefault()
    e.stopPropagation()
    menu = { id, x: e.clientX, y: e.clientY }
  }

  function act(run: () => void) {
    menu = null
    run()
  }

  // Reordering is the server list's own: a row moves inside its folder only,
  // folders keep their order, and the result is saved on drop (as in the
  // server list itself).
  function dragOver(e: DragEvent, overId: string) {
    if (!dragging || dragging === overId) return
    const dragged = servers.list.find((s) => s.id === dragging)
    const over = servers.list.find((s) => s.id === overId)
    const folder = (s?: Server) => (s?.group ?? '').trim().toLowerCase()
    if (folder(dragged) !== folder(over)) return
    e.preventDefault()
    const ids = servers.list.map((s) => s.id)
    const from = ids.indexOf(dragging)
    const to = ids.indexOf(overId)
    ids.splice(to, 0, ...ids.splice(from, 1))
    servers.list = ids.flatMap((id) => servers.list.find((s) => s.id === id) ?? [])
  }

  function drop() {
    if (!dragging) return
    dragging = null
    void servers.reorder(servers.list.map((s) => s.id))
  }
  // An unread warning or error from a server: a warm halo, so it reads as
  // "something happened there" rather than as a state of the connection.
  const alerts = $derived(
    new Set(notifications.list.filter((n) => n.level !== 'info').map((n) => n.serverID)),
  )
</script>

<nav class="rail glass" aria-label={t.settings.serverRail}>
  {#each groups as group (group.name)}
    {#if group.name}<p class="folder" title={group.name}>{group.name}</p>{/if}
    {#each group.servers as server (server.id)}
      {@const row = rowOf.get(server.id)}
      {#if row}
        {@const dot = railDot(row, servers.activeId, alerts)}
        <button
          class="row"
          class:active={row.id === servers.activeId}
          class:dragging={dragging === row.id}
          aria-current={row.id === servers.activeId ? 'true' : undefined}
          title={row.numbered ? `${row.index}. ${row.name}` : row.name}
          draggable="true"
          ondragstart={(e) => {
            dragging = row.id
            e.dataTransfer?.setData('text/plain', row.id)
          }}
          ondragover={(e) => dragOver(e, row.id)}
          ondrop={drop}
          ondragend={drop}
          onclick={() => servers.select(row.id)}
          oncontextmenu={(e) => openMenu(e, row.id)}
        >
          <span class="dot" data-tone={dot.tone} class:active={dot.active} class:alert={dot.alert}
          ></span>
          {#if row.numbered}<span class="index">{row.index}</span>{/if}
          <span class="text">
            <span class="name">{row.name}</span>
            <span class="host">{row.user}@{row.host}</span>
          </span>
        </button>
      {/if}
    {/each}
  {:else}
    <p class="empty">{t.servers.none}</p>
  {/each}
</nav>

{#if menu}
  {@const server = servers.list.find((s) => s.id === menu?.id)}
  {#if server}
    <!-- A click anywhere else closes it; every item does its own thing. -->
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div
      class="scrim"
      onclick={() => (menu = null)}
      oncontextmenu={(e) => e.preventDefault()}
    ></div>
    <div
      class="menu glass glass-strong"
      role="menu"
      aria-label={server.name}
      style:left="{menu.x}px"
      style:top="{menu.y}px"
    >
      <button role="menuitem" onclick={() => act(() => ui.editServer(server.id))}>
        {t.servers.edit}
      </button>
      <button role="menuitem" onclick={() => act(() => ui.duplicateServer(server.id))}>
        {t.servers.duplicate}
      </button>
      {#if server.state === 'connected' || server.state === 'connecting'}
        <button role="menuitem" onclick={() => act(() => void servers.disconnect(server.id))}>
          {t.menu.disconnect(server.name)}
        </button>
      {:else}
        <button role="menuitem" onclick={() => act(() => void servers.reconnect(server.id))}>
          {t.servers.reconnect}
        </button>
      {/if}
    </div>
  {/if}
{/if}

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

  .row.dragging {
    opacity: 0.45;
  }

  /* A folder, as the server menu prints it: a heading, not a click target. */
  .folder {
    margin: 4px 0 0;
    padding: 0 6px;
    overflow: hidden;
    color: var(--fg-muted);
    font-size: 10px;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .scrim {
    position: fixed;
    inset: 0;
    z-index: 860;
  }

  .menu {
    position: fixed;
    z-index: 861;
    display: flex;
    flex-direction: column;
    min-width: 180px;
    padding: 4px;
    border-radius: var(--menu-radius);
    animation: pop var(--dur) var(--ease-out);
  }

  .menu button {
    padding: 6px 10px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--fg);
    font: inherit;
    font-size: 13px;
    text-align: left;
    white-space: nowrap;
    cursor: default;
  }

  .menu button:hover {
    background: var(--selection);
  }

  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.97);
    }
  }

  .row:hover {
    background: var(--hover, var(--selection));
  }

  /*
   * Every server has a filled dot, so wherever the pointer is, it is clear
   * what to aim at: grey with no connection, green when connected, red after
   * a failure, amber while connecting. A ring marks the server whose desktop
   * is on screen, and a warm halo marks one with something unread.
   */
  .dot {
    box-sizing: border-box;
    flex: none;
    width: 9px;
    height: 9px;
    border-radius: 50%;
    /* The grey a server with no connection has everywhere else in the app. */
    background: var(--offline);
    transition:
      box-shadow var(--dur) var(--ease-out),
      background var(--dur) var(--ease-out);
  }

  .dot[data-tone='ok'] {
    background: var(--ok);
    box-shadow: none;
  }

  .dot[data-tone='bad'] {
    background: var(--danger);
    box-shadow: none;
  }

  .dot[data-tone='busy'] {
    background: var(--warn);
    box-shadow: none;
    animation: pulse 1.4s var(--ease-out) infinite;
  }

  /* The server in front: a ring drawn outside the dot, over the rail's glass. */
  .dot.active {
    box-shadow:
      0 0 0 2px var(--rail-gap, var(--panel, #1c1c1e)),
      0 0 0 3.5px var(--fg-muted);
  }

  /* An unread warning or error: a warm halo, kept outside the ring as well. */
  .dot.alert {
    box-shadow:
      0 0 0 2px var(--rail-gap, var(--panel, #1c1c1e)),
      0 0 0 6px color-mix(in srgb, var(--warn) 45%, transparent);
  }

  .dot.active.alert {
    box-shadow:
      0 0 0 2px var(--rail-gap, var(--panel, #1c1c1e)),
      0 0 0 3.5px var(--fg-muted),
      0 0 0 7px color-mix(in srgb, var(--warn) 45%, transparent);
  }

  @keyframes pulse {
    50% {
      opacity: 0.45;
    }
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
