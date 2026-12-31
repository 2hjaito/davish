<script lang="ts">
  import { t } from '../i18n'
  import { activeRow, railDot, railItems } from '../servers/rail'
  import { notifications } from '../stores/notifications.svelte'
  import { servers, type Server } from '../stores/servers.svelte'
  import { settings } from '../stores/settings.svelte'
  import { ui } from '../stores/ui.svelte'
  import Icon from '../ui/Icon.svelte'
  import TagChip from '../ui/TagChip.svelte'
  import { displayOrder, sections } from './groups'

  // The rail is the server menu, sideways: same order, same dots, same folder
  // headings and the same actions on a right click. It stays out of the way
  // as a small tab at the left edge; the pointer on the tab or the edge, or
  // focus, slides the list out over the desktop, so no window moves.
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

  // Where the tab sits: on the left or right edge, at a fraction of the room
  // between the menu bar and the Dock. Dragging the tab moves it, and
  // dragging it past the middle of the screen moves it to the other edge.
  const TAB_H = 54
  const TOP = 10 // below the menu bar
  const BOTTOM = 84 // above the Dock
  let innerWidth = $state(1280)
  let innerHeight = $state(800)
  let panelH = $state(0)
  const menubar = $derived(
    typeof document === 'undefined'
      ? 34
      : parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--menubar-h')) ||
          34,
  )
  const room = $derived(Math.max(0, innerHeight - menubar - TOP - BOTTOM - TAB_H))

  /** The list is out. */
  let open = $state(false)

  /** A drag in progress: where the tab is drawn until it is dropped. */
  let drag = $state<{
    startX: number
    startY: number
    top: number
    side: 'left' | 'right'
    moved: boolean
  } | null>(null)
  const side = $derived(drag?.side ?? settings.serverRailSide)
  const tabTop = $derived(drag ? drag.top : menubar + TOP + room * settings.serverRailY)
  /** The drawer, handle and list together, moved up as far as it must for the list to fit above the Dock. */
  const drawerTop = $derived(
    open && !drag
      ? Math.max(menubar + TOP, Math.min(tabTop, innerHeight - BOTTOM - panelH))
      : tabTop,
  )
  let drawerEl = $state<HTMLElement>()
  let swallowClick = false

  function onTabDown(e: PointerEvent) {
    if (e.button !== 0) return
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    drag = {
      startX: e.clientX,
      startY: e.clientY,
      top: tabTop,
      side: settings.serverRailSide,
      moved: false,
    }
  }

  function onTabMove(e: PointerEvent) {
    if (!drag) return
    const moved = drag.moved || Math.hypot(e.clientX - drag.startX, e.clientY - drag.startY) > 4
    if (!moved) return
    if (!drag.moved) open = false
    const top = Math.min(Math.max(e.clientY - TAB_H / 2, menubar + TOP), menubar + TOP + room)
    drag = { ...drag, moved: true, top, side: e.clientX > innerWidth / 2 ? 'right' : 'left' }
  }

  function onTabUp() {
    if (!drag) return
    if (drag.moved) {
      settings.set('serverRailSide', drag.side)
      settings.set('serverRailY', room > 0 ? (drag.top - menubar - TOP) / room : 0)
      swallowClick = true
    }
    drag = null
  }

  function show() {
    if (!drag) open = true
  }

  // A click anywhere outside the drawer, as on a phone's side panel, puts it away.
  function onWindowDown(e: PointerEvent) {
    if (open && !menu && drawerEl && !drawerEl.contains(e.target as Node)) open = false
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

<svelte:window bind:innerWidth bind:innerHeight onpointerdown={onWindowDown} />

<!-- A drawer at the screen's edge: a handle that stays out, and the list,
     which slides out with it on a click and back on another. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="drawer"
  class:open
  class:right={side === 'right'}
  class:dragging={drag?.moved}
  style:top="{drawerTop}px"
  bind:this={drawerEl}
  onkeydown={(e) => {
    if (e.key === 'Escape' && open) {
      open = false
      drawerEl?.querySelector<HTMLElement>('.tab')?.focus()
    }
  }}
>
  <nav
    class="rail glass"
    bind:clientHeight={panelH}
    aria-label={t.settings.serverRail}
    inert={!open}
  >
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
              <!-- The tag and the server's colour sit here as they do in the
                   menu: the rail is the same list, sideways. -->
              <span class="line">
                <span class="name">{row.name}</span>
                {#if server.tag}<TagChip tag={server.tag} color={server.color} />{/if}
              </span>
              <span class="host">{row.user}@{row.host}</span>
            </span>
            {#if server.color && !server.tag}
              <span class="bar" style:background={server.color}></span>
            {/if}
          </button>
        {/if}
      {/each}
    {:else}
      <p class="empty">{t.servers.none}</p>
    {/each}
  </nav>
  <button
    class="tab glass"
    aria-label={t.settings.serverRail}
    aria-expanded={open}
    onpointerdown={onTabDown}
    onpointermove={onTabMove}
    onpointerup={onTabUp}
    onpointercancel={() => (drag = null)}
    onclick={() => {
      if (swallowClick) {
        swallowClick = false
        return
      }
      if (open) open = false
      else show()
    }}
  >
    <Icon name="server" size={15} strokeWidth={2.2} />
    {#if alerts.size > 0 && !open}<span class="badge"></span>{/if}
  </button>
</div>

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
  /* The drawer: the list and its handle, at the screen's edge. Closed,
     the list is pushed off screen and only the handle shows. */
  .drawer {
    --w: 240px;
    position: fixed;
    left: 0;
    z-index: 850;
    display: flex;
    align-items: flex-start;
    transform: translateX(calc(-1 * var(--w)));
    transition:
      transform var(--dur) var(--ease-out),
      top var(--dur) var(--ease-out);
  }

  .drawer.open {
    transform: none;
  }

  .drawer.dragging {
    transition: none;
  }

  .drawer.right {
    right: 0;
    left: auto;
    flex-direction: row-reverse;
    transform: translateX(var(--w));
  }

  .drawer.right.open {
    transform: none;
  }

  .rail {
    display: flex;
    flex-direction: column;
    gap: 2px;
    box-sizing: border-box;
    width: var(--w);
    /* As tall as its servers, scrolling only when they do not fit above the Dock. */
    max-height: calc(100vh - var(--menubar-h) - 94px);
    padding: 6px 5px;
    border: 1px solid var(--divider);
    border-left: 0;
    border-radius: 0 0 14px 0;
    overflow-x: hidden;
    overflow-y: auto;
    opacity: 0;
    transition: opacity var(--dur) var(--ease-out);
  }

  .open .rail {
    opacity: 1;
  }

  .right .rail {
    border: 1px solid var(--divider);
    border-right: 0;
    border-radius: 0 0 0 14px;
  }

  /* The handle, on the drawer's outer edge, flush with the list's top. */
  .tab {
    position: relative;
    display: flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 54px;
    margin-left: -1px;
    padding: 0 0 0 2px;
    border: 1px solid var(--divider);
    border-left: 0;
    border-radius: 0 12px 12px 0;
    box-shadow: 4px 2px 10px rgba(0, 0, 0, 0.14);
    color: var(--fg-muted);
    cursor: default;
    touch-action: none;
  }

  .tab:hover,
  .tab:focus-visible,
  .open .tab {
    color: var(--fg);
  }

  .dragging .tab {
    cursor: grabbing;
  }

  .right .tab {
    margin: 0 -1px 0 0;
    padding: 0 2px 0 0;
    border: 1px solid var(--divider);
    border-right: 0;
    border-radius: 12px 0 0 12px;
    box-shadow: -4px 2px 10px rgba(0, 0, 0, 0.14);
  }

  /* An unread warning or error on some server: seen without opening the list. */
  .badge {
    position: absolute;
    top: 7px;
    right: 5px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }

  .right .badge {
    right: auto;
    left: 5px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 30px;
    padding: 4px 6px;
    border: 0;
    border-radius: var(--item-radius);
    background: transparent;
    color: var(--fg);
    font: inherit;
    text-align: left;
    white-space: nowrap;
    cursor: default;
  }

  /* The server in front, unfolded: its row, tinted enough to read over glass. */
  .row.active,
  .row.active:hover {
    background: color-mix(in srgb, var(--accent) 28%, transparent);
  }

  .row.active .name {
    font-weight: 650;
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
    border-radius: var(--item-radius);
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
    background: color-mix(in srgb, var(--fg) 8%, transparent);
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

  /* An unread warning or error: a soft warm halo around the dot. */
  .dot.alert {
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--warn) 40%, transparent);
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
  }

  .line {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .line :global(.tag) {
    max-width: 72px;
  }

  .name,
  .host {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The same cue the menu uses when a server has a colour but no tag. */
  .bar {
    flex: none;
    inline-size: 3px;
    block-size: 22px;
    margin-inline-start: 2px;
    border-radius: 2px;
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
