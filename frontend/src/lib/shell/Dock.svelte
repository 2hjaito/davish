<script lang="ts">
  import type { AppId } from '../../apps/types'
  import { t } from '../i18n'
  import { dockPins } from '../stores/dock.svelte'
  import { servers } from '../stores/servers.svelte'
  import { DOCK_SIZES, settings } from '../stores/settings.svelte'
  import { ui } from '../stores/ui.svelte'
  import { ms } from '../motion'
  import AppIcon from '../ui/AppIcon.svelte'
  import { moveItem, separatorAt } from './dockItems'
  import { choiceLabel } from './pinLabels'
  import {
    approach,
    magnify,
    MAX_LIFT,
    MAX_SCALE,
    nearestSlot,
    type Separator,
    slotCenters,
  } from './magnify'

  /** An app's tile, or Launchpad's. */
  interface Tile {
    id: AppId | 'launchpad'
    label: string
  }

  interface Props {
    apps: Tile[]
    isOpen: (appId: string) => boolean
    /** Opens the tile's app; false when nothing opened, so it does not bounce. */
    onlaunch: (id: Tile['id']) => boolean
    /** Closes every window of the app in this workspace. */
    onclose: (appId: AppId) => void
    /** Whether the app may have several windows on a server (#557). */
    canNew: (appId: string) => boolean
    /** Opens another window of the app beside the open ones. */
    onnew: (appId: AppId) => void
    /** The open server, whose pins the Dock shows; '' when there is none. */
    serverID: string
    /** Its name, for the menu's "only on" items. */
    serverName: string
    height?: number
    width?: number
  }

  let {
    apps,
    isOpen,
    onlaunch,
    onclose,
    canNew,
    onnew,
    serverID,
    serverName,
    height = $bindable(0),
    width = $bindable(0),
  }: Props = $props()

  /** Which edge the Dock sits on; magnify and the menu follow its axis. */
  const pos = $derived(settings.dockPosition)
  const vertical = $derived(pos === 'left' || pos === 'right')

  /** Closest the right-click menu's center gets to a screen edge: half its width and a margin. */
  const MENU_EDGE = 100

  // The right-click menu, like the macOS Dock's: open, keep in Dock, close.
  // style places it beside the tile, on the screen's side of the Dock.
  // The server tile's artwork loads after the first screen; the tile is
  // empty until then, a moment at launch.
  const serverMark = import('../ui/ServerMark.svelte')

  // app is null on the server tile, whose menu is its own.
  let menu = $state<{ app: (Tile & { id: AppId }) | null; style: string } | null>(null)
  let menuEl = $state<HTMLElement>()

  function openMenu(e: MouseEvent, app: Tile | null) {
    e.preventDefault()
    if (app?.id === 'launchpad') return
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const x = Math.min(Math.max(r.left + r.width / 2, MENU_EDGE), window.innerWidth - MENU_EDGE)
    const y = Math.min(Math.max(r.top + r.height / 2, MENU_EDGE), window.innerHeight - MENU_EDGE)
    const style = {
      bottom: `left: ${x}px; bottom: ${window.innerHeight - r.top + 10}px; translate: -50% 0`,
      top: `left: ${x}px; top: ${r.bottom + 10}px; translate: -50% 0`,
      left: `left: ${r.right + 10}px; top: ${y}px; translate: 0 -50%`,
      right: `right: ${window.innerWidth - r.left + 10}px; top: ${y}px; translate: 0 -50%`,
    }[pos]
    menu = { app: app && { ...app, id: app.id }, style }
    requestAnimationFrame(() =>
      menuEl?.querySelector<HTMLElement>('button:not(:disabled)')?.focus(),
    )
  }

  // The action runs first: the menu's markup, and what it read, goes
  // away with menu.
  function pick(action: () => void) {
    action()
    menu = null
  }

  function onWindowPointer(e: PointerEvent) {
    if (menu && menuEl && !menuEl.contains(e.target as Node)) menu = null
  }

  let bouncing = $state<string | null>(null)
  let dock: HTMLElement
  let scales = $state<number[]>([])
  let targets: number[] = []
  /** How far tiles that just changed places still are from their slots, in px along the Dock. */
  let offsets = $state.raw<Record<string, number>>({})
  let frame = 0
  let last = 0

  /**
   * The slot of the line between the apps kept in the Dock and the open
   * ones that are not, as on macOS; -1 when every app is kept. A drag stays
   * among the kept apps, so it does not move.
   */
  const split = $derived(
    separatorAt(apps, (id) => id === 'launchpad' || dockPins.has(id, serverID)),
  )

  /**
   * Where the Dock's center is on its axis, its tile size, the distance
   * between tiles and the separator's place and room.
   */
  interface Geometry {
    center: number
    tile: number
    step: number
    sep: Separator | null
  }

  function measure(): Geometry {
    // The dock stays centered while it grows, so its center is a stable origin.
    const r = dock.getBoundingClientRect()
    const el = dock.querySelector<HTMLElement>('.tile')
    const tile = (vertical ? el?.offsetHeight : el?.offsetWidth) ?? 0
    const style = getComputedStyle(dock)
    const gap = parseFloat(style.getPropertyValue('--dock-gap')) || 0
    return {
      center: vertical ? r.top + r.height / 2 : r.left + r.width / 2,
      tile,
      step: tile + gap,
      sep:
        split > 0
          ? { before: split, size: parseFloat(style.getPropertyValue('--dock-sep')) || 0 }
          : null,
    }
  }

  /** Aims the tiles at a point along the Dock's axis; null relaxes them all back to 1. */
  function aim(at: number | null, geometry?: Geometry) {
    if (at === null) {
      targets = apps.map(() => 1)
    } else {
      const g = geometry ?? measure()
      targets = magnify(at - g.center, apps.length, g.step, g.sep)
    }
    if (scales.length !== apps.length) scales = apps.map(() => 1)
    if (ms(1) === 0) {
      scales = targets
      return
    }
    run()
  }

  /** Starts the frame loop that eases the scales and offsets, unless it runs. */
  function run() {
    if (frame) return
    last = performance.now()
    frame = requestAnimationFrame(tick)
  }

  function tick(now: number) {
    const dt = Math.min(now - last, 50)
    last = now
    scales = scales.map((s, i) => approach(s, targets[i] ?? 1, dt))
    let easing = false
    if (Object.keys(offsets).length) {
      const next: Record<string, number> = {}
      for (const [id, o] of Object.entries(offsets)) {
        const v = approach(o, 0, dt, 0.5)
        if (v !== 0) next[id] = v
      }
      offsets = next
      easing = Object.keys(next).length > 0
    }
    frame =
      easing || scales.some((s, i) => s !== (targets[i] ?? 1)) ? requestAnimationFrame(tick) : 0
  }

  function aimAtTile(e: FocusEvent) {
    const tile = e.target as HTMLElement
    if (!tile.matches(':focus-visible')) return
    const r = tile.getBoundingClientRect()
    aim(vertical ? r.top + r.height / 2 : r.left + r.width / 2)
  }

  $effect(() => () => cancelAnimationFrame(frame))

  // Reorder, as on macOS: drag a pinned tile along the Dock and the others
  // part to show where it lands; letting go saves the new order. The drag
  // stays among the pinned tiles, after Launchpad and before open apps
  // that are not kept. Escape puts it back.
  //
  // Tiles that change places ease from where they were, in the frame loop
  // above. Not animate:flip: that would measure every tile and restart
  // every slide whenever the order changes. The pointer is followed on the
  // window: Svelte moves the dragged tile's node, and that ends a pointer
  // capture and takes its focus.

  /** A press becomes a drag only after it moves this far, so clicks stay clicks. */
  const DRAG_START = 6

  interface Drag {
    id: AppId
    geometry: Geometry
    /** The first and last pinned slots, which the drag stays between. */
    min: number
    max: number
  }

  /** The pressed tile, where it was pressed, and how far off its center. */
  let press: (Drag & { at: number; grab: number }) | null = null
  /** The dragged tile and the slot it would land in; replaced only when that slot changes. */
  let drag = $state.raw<(Drag & { to: number }) | null>(null)
  /** Where the dragged tile's center follows the pointer to, in px from the Dock's center. */
  let dragAt = $state(0)
  // Letting go of a drag also clicks the tile, even one Escape called off;
  // that click must not launch it.
  let dragged = false

  /** apps with the dragged tile where it would land. */
  function arranged(d: { id: AppId; to: number }): Tile[] {
    const from = apps.findIndex((a) => a.id === d.id)
    return from < 0 ? apps : moveItem(apps, from, d.to)
  }

  const tiles = $derived(drag ? arranged(drag) : apps)

  /** The slot centers as laid out now, magnified, in px from the Dock's center. */
  function centers(g: Geometry): number[] {
    return slotCenters(apps.length, scales, g.step, g.tile, g.sep)
  }

  /** How far the dragged tile is off its slot: under the pointer, however magnify moves the slot. */
  const dragShift = $derived.by(() => {
    if (!drag) return 0
    const c = centers(drag.geometry)
    const at = Math.min(Math.max(dragAt, c[drag.min] ?? 0), c[drag.max] ?? 0)
    return at - (c[drag.to] ?? 0)
  })

  /** Tiles that changed places, but skip, start where they were and ease into their slots. */
  function slide(prev: readonly Tile[], next: readonly Tile[], c: readonly number[], skip: string) {
    if (ms(1) === 0) return
    const moved = { ...offsets }
    next.forEach((t, i) => {
      const j = prev.findIndex((p) => p.id === t.id)
      if (t.id === skip || j < 0 || j === i) return
      moved[t.id] = (moved[t.id] ?? 0) + (c[j] ?? 0) - (c[i] ?? 0)
    })
    offsets = moved
    run()
  }

  /** The dragged tile eases from under the pointer into the slot it ends in. */
  function land(d: Drag & { to: number }, slot: number) {
    if (ms(1) === 0) return
    const c = centers(d.geometry)
    offsets = { ...offsets, [d.id]: (c[d.to] ?? 0) + dragShift - (c[slot] ?? 0) }
    run()
  }

  function along(e: PointerEvent): number {
    return vertical ? e.clientY : e.clientX
  }

  function onPress(e: PointerEvent, app: Tile, i: number) {
    press = null
    dragged = false
    if (e.button !== 0 || app.id === 'launchpad' || !dockPins.has(app.id, serverID)) return
    // Pinned tiles come first, right after Launchpad, in one run that ends
    // at the separator, or at the end when every app is pinned.
    const min = apps.findIndex((a) => dockPins.has(a.id, serverID))
    const max = (split > 0 ? split : apps.length) - 1
    const geometry = measure()
    const at = along(e)
    // A tile still easing into place is grabbed where it is drawn.
    const drawn = (centers(geometry)[i] ?? 0) + (offsets[app.id] ?? 0)
    press = { id: app.id, geometry, min, max, at, grab: at - geometry.center - drawn }
  }

  function onDragMove(e: PointerEvent) {
    const p = press
    if (!p) return
    // The release happened outside the window and never came: call it off.
    if (!(e.buttons & 1)) {
      cancelDrag()
      return
    }
    const at = along(e)
    if (!drag) {
      if (Math.abs(at - p.at) < DRAG_START) return
      dragged = true
      // From here the pointer places the tile, not an ease.
      offsets = Object.fromEntries(Object.entries(offsets).filter(([id]) => id !== p.id))
    }
    // Magnify follows the pointer even off the Dock, which stays where it was.
    aim(at, p.geometry)
    dragAt = at - p.geometry.center - p.grab
    const c = centers(p.geometry)
    const to = nearestSlot(c, dragAt, p.min, p.max)
    if (drag?.to === to) return
    const next = { id: p.id, geometry: p.geometry, min: p.min, max: p.max, to }
    slide(tiles, arranged(next), c, p.id)
    drag = next
  }

  function onRelease(e: PointerEvent) {
    // The click comes right after the release, in the same task.
    if (dragged) setTimeout(() => (dragged = false))
    const d = drag
    press = null
    if (!d) return
    land(d, d.to)
    drag = null
    // Let go off the Dock, which did not see the pointer leave while dragging.
    if (!dock.contains(e.target as Node)) {
      aim(null)
      hideSoon()
    }
    // Dropped where it was, or it left the Dock (another server) on the way.
    if (apps[d.to]?.id === d.id) return
    const order = arranged(d)
    if (order[d.to]?.id !== d.id) return
    // Saved as "before the tile now after it", so pins this server does not
    // show (apps of another system) keep their places.
    const after = order[d.to + 1]
    dockPins.move(d.id, after && dockPins.has(after.id, serverID) ? after.id : null)
  }

  /** Calls a drag off: every tile eases back to where it was. */
  function cancelDrag() {
    const d = drag
    press = null
    if (!d) return
    const home = apps.findIndex((a) => a.id === d.id)
    if (home >= 0) land(d, home)
    slide(tiles, apps, centers(d.geometry), d.id)
    drag = null
  }

  // Autohide: the dock rests below the screen's edge and comes up while the
  // pointer, keyboard focus, its menu or a drag is on it.
  const HIDE_DELAY = 300
  /** How near its screen edge, in px, the pointer brings the hidden dock back. */
  const EDGE = 6
  let shown = $state(false)
  let hideTimer = 0
  let overDock = false
  let lastPointer: { x: number; y: number } | null = null
  const hidden = $derived(settings.dockAutohide && !shown && menu === null && drag === null)

  function reveal() {
    clearTimeout(hideTimer)
    hideTimer = 0
    shown = true
  }

  function hideSoon() {
    clearTimeout(hideTimer)
    hideTimer = window.setTimeout(() => {
      hideTimer = 0
      shown = false
    }, HIDE_DELAY)
  }

  /**
   * Whether the pointer reached the dock's edge with this move. A fast move
   * jumps over a few pixels between two events, so at the top, under the
   * menu bar, crossing the line from below counts as reaching it.
   */
  function atEdge(x: number, y: number): boolean {
    if (pos === 'bottom') return y >= window.innerHeight - EDGE
    if (pos === 'left') return x <= EDGE
    if (pos === 'right') return x >= window.innerWidth - EDGE
    const bar =
      parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--menubar-h')) || 34
    if (y > bar + EDGE) return false
    return y >= bar - EDGE || (lastPointer !== null && lastPointer.y > bar + EDGE)
  }

  // The pointer anywhere in the window: at the edge the dock comes out; away
  // from both the edge and the dock, a dock that is out goes back, also when
  // it came out but the pointer never went onto it.
  function onAutohideMove(e: PointerEvent) {
    if (!settings.dockAutohide || drag) return
    if (atEdge(e.clientX, e.clientY)) reveal()
    else if (shown && !overDock && menu === null && hideTimer === 0) hideSoon()
    lastPointer = { x: e.clientX, y: e.clientY }
  }

  $effect(() => () => clearTimeout(hideTimer))

  function onTileClick(app: Tile) {
    if (!dragged) launch(app)
  }

  function launch(app: Tile) {
    if (!onlaunch(app.id)) return
    bouncing = null
    // Restart the animation on the next frame if the same tile is clicked again.
    requestAnimationFrame(() => (bouncing = app.id))
  }
</script>

<svelte:window
  onpointerdown={onWindowPointer}
  onpointermove={(e) => {
    onDragMove(e)
    onAutohideMove(e)
  }}
  onpointerup={onRelease}
  onpointercancel={cancelDrag}
  onkeydown={(e) => {
    if (e.key !== 'Escape') return
    menu = null
    cancelDrag()
  }}
  onblur={() => {
    menu = null
    cancelDrag()
  }}
/>

<nav
  class="dock glass"
  dir="ltr"
  class:clear={settings.dockTransparent}
  class:menu-open={menu !== null}
  class:dragging={drag !== null}
  class:hidden
  data-pos={pos}
  aria-label={t.dock.label}
  style:--count={apps.length + 1}
  style:--dock-size="{DOCK_SIZES[settings.dockSize]}px"
  bind:this={dock}
  bind:offsetHeight={height}
  bind:offsetWidth={width}
  onpointerenter={() => {
    overDock = true
    reveal()
  }}
  onpointermove={(e) => {
    if (!drag) aim(along(e))
  }}
  onpointerleave={() => {
    overDock = false
    // A drag goes on off the Dock; letting go settles it.
    if (drag) return
    aim(null)
    hideSoon()
  }}
  onfocusin={(e) => {
    reveal()
    aimAtTile(e)
  }}
  onfocusout={() => {
    // Moving the dragged tile's node takes its focus; the drag goes on.
    if (drag) return
    aim(null)
    hideSoon()
  }}
>
  {#each tiles as app, i (app.id)}
    {@const scale = scales[i] ?? 1}
    {@const moving = drag?.id === app.id}
    {@const shift = moving ? dragShift : (offsets[app.id] ?? 0)}
    <div
      class="slot"
      class:moving
      class:after-sep={i === split}
      style:--scale={scale}
      style:--lift="{(MAX_LIFT * (scale - 1)) / (MAX_SCALE - 1)}px"
      style:translate={shift === 0 ? undefined : vertical ? `0 ${shift}px` : `${shift}px 0`}
    >
      <span class="tooltip glass glass-strong" dir="auto" aria-hidden="true">{app.label}</span>
      <button
        class="tile"
        class:bounce={bouncing === app.id}
        data-dock-app={app.id}
        data-own-tooltip
        aria-label={app.label}
        onclick={() => onTileClick(app)}
        oncontextmenu={(e) => openMenu(e, app)}
        onanimationend={() => (bouncing = null)}
        onpointerdown={(e) => onPress(e, app, i)}
      >
        <AppIcon id={app.id} />
      </button>
      <span class="dot" class:on={isOpen(app.id)}></span>
    </div>
  {/each}

  <!-- The server switcher beside the apps: one click instead of the menu. It
       wears the logo of the system the server in front runs with a corner label,
       and the dot says whether that server is connected. Settings or its own menu takes it off the Dock. -->
  {#if settings.dockServerTile}
    {@const label = servers.active ? t.dock.serverTile(servers.active.name) : t.dock.servers}
    <div class="slot server">
      <span class="tooltip glass glass-strong" dir="auto" aria-hidden="true">{label}</span>
      <button
        class="tile"
        data-own-tooltip
        aria-label={label}
        onclick={() => (ui.serverSwitch = true)}
        oncontextmenu={(e) => openMenu(e, null)}
      >
        {#await serverMark then M}<M.default server={servers.active} named />{/await}
      </button>
      <span class="dot" class:on={servers.active?.state === 'connected'}></span>
    </div>
  {/if}
</nav>

{#if menu && !menu.app}
  <div
    bind:this={menuEl}
    class="menu glass glass-strong"
    role="menu"
    aria-label={t.dock.servers}
    style={menu.style}
  >
    <p class="name">{servers.active?.name ?? t.dock.servers}</p>
    <button role="menuitem" onclick={() => pick(() => (ui.serverSwitch = true))}
      >{t.servers.switch.label}</button
    >
    <div class="divider"></div>
    <button role="menuitem" onclick={() => pick(() => settings.set('dockServerTile', false))}
      >{t.dock.remove}</button
    >
  </div>
{:else if menu?.app}
  {@const m = { ...menu, app: menu.app }}
  {@const open = isOpen(m.app.id)}
  <div
    bind:this={menuEl}
    class="menu glass glass-strong"
    role="menu"
    aria-label={m.app.label}
    style={m.style}
  >
    <p class="name">{m.app.label}</p>
    <button role="menuitem" onclick={() => pick(() => launch(m.app))}
      >{open ? t.dock.show : t.dock.open}</button
    >
    {#if open && canNew(m.app.id)}
      <button role="menuitem" onclick={() => pick(() => onnew(m.app.id))}>{t.menu.newWindow}</button
      >
    {/if}
    <div class="divider"></div>
    {#each dockPins.choices(m.app.id, serverID) as c (c)}
      <button role="menuitem" onclick={() => pick(() => dockPins.apply(c, m.app.id, serverID))}
        >{choiceLabel(c, serverName)}</button
      >
    {/each}
    {#if open}
      <div class="divider"></div>
      <button role="menuitem" onclick={() => pick(() => onclose(m.app.id))}>{t.dock.close}</button>
    {/if}
  </div>
{/if}

<style>
  /* The label would show through under the menu, and trail a dragged tile. */
  .dock.menu-open .slot .tooltip,
  .dock.dragging .slot .tooltip {
    visibility: hidden;
  }

  .menu {
    position: fixed;
    z-index: 950;
    min-width: 180px;
    padding: 5px;
    border-radius: var(--menu-radius);
    background: var(--glass-bg-menu);
    font-size: var(--text-md);
  }

  .menu .name {
    margin: 2px 10px 4px;
    font-weight: 600;
  }

  .menu button {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 4px 10px;
    border: 0;
    border-radius: var(--item-radius);
    background: transparent;
    text-align: left;
  }

  .menu button:hover,
  .menu button:focus-visible {
    background: var(--accent);
    color: var(--fg-on-accent);
    outline: none;
  }

  .menu .divider {
    height: 1px;
    margin: 4px 8px;
    background: var(--divider);
  }

  /*
   * Tiles shrink so every one stays on screen, however many are pinned. The
   * 84px holds the dock's padding, a margin and what magnify adds at the edges;
   * --sep-room the separator, when there is one.
   */
  .dock {
    --sep-room: 0px;
    --dot-size: 5px;
    /* The same on both sides of the tiles, as on macOS: the running dot sits
       in the padding on the screen-edge side instead of adding to it. */
    --dock-pad: 10px;
    --dock-tile: min(
      var(--dock-size),
      calc((100vw - 84px - var(--sep-room)) / var(--count) - var(--dock-gap))
    );
    --dock-tile-radius: calc(var(--dock-tile) * 0.27);
    /* Which way a tile lifts and bounces: away from the Dock's edge. */
    --away-x: 0;
    --away-y: -1;
    position: absolute;
    z-index: 900;
    display: flex;
    /* The gap lives in the slots' padding so the hover area has no dead zones. */
    border-radius: var(--dock-radius);
    /* Long enough to see it slide away, under the menu bar at the top too. */
    transition: translate var(--dur-slow) var(--ease-out);
    /* See MenuBar: refreshes the blur behind the Dock after a wallpaper change. */
    opacity: var(--backdrop-nudge, 1);
  }

  .dock[data-pos='bottom'] {
    bottom: var(--dock-bottom);
    left: 50%;
    transform: translateX(-50%);
    align-items: flex-end;
    padding: var(--dock-pad) calc(12px - var(--dock-gap) / 2);
  }

  .dock[data-pos='top'] {
    --away-y: 1;
    top: calc(var(--menubar-h) + 8px);
    left: 50%;
    transform: translateX(-50%);
    align-items: flex-start;
    padding: var(--dock-pad) calc(12px - var(--dock-gap) / 2);
  }

  .dock[data-pos='left'],
  .dock[data-pos='right'] {
    --dock-tile: min(
      var(--dock-size),
      calc((100vh - var(--menubar-h) - 84px - var(--sep-room)) / var(--count) - var(--dock-gap))
    );
    --away-y: 0;
    /* Centered in the space under the menu bar. */
    top: calc(50% + var(--menubar-h) / 2);
    transform: translateY(-50%);
    flex-direction: column;
  }

  .dock[data-pos='left'] {
    --away-x: 1;
    left: var(--dock-bottom);
    align-items: flex-start;
    padding: calc(12px - var(--dock-gap) / 2) var(--dock-pad);
  }

  .dock[data-pos='right'] {
    --away-x: -1;
    right: var(--dock-bottom);
    align-items: flex-end;
    padding: calc(12px - var(--dock-gap) / 2) var(--dock-pad);
  }

  /*
   * The gap between the Dock and its edge still counts as the Dock, as on
   * macOS: a pointer that overshoots the tiles toward the edge keeps the
   * magnify and does not start the autohide timer.
   */
  .dock::before {
    content: '';
    position: absolute;
  }

  .dock[data-pos='bottom']::before {
    left: 0;
    right: 0;
    top: 100%;
    height: calc(var(--dock-bottom) + 2px);
  }

  .dock[data-pos='top']::before {
    left: 0;
    right: 0;
    bottom: 100%;
    /* The 8px under the menu bar, not onto it. */
    height: 8px;
  }

  .dock[data-pos='left']::before {
    top: 0;
    bottom: 0;
    right: 100%;
    width: calc(var(--dock-bottom) + 2px);
  }

  .dock[data-pos='right']::before {
    top: 0;
    bottom: 0;
    left: 100%;
    width: calc(var(--dock-bottom) + 2px);
  }

  /* Past its edge, shadow and all. */
  .dock[data-pos='bottom'].hidden {
    translate: 0 calc(100% + var(--dock-bottom) + 12px);
  }

  .dock[data-pos='top'].hidden {
    translate: 0 calc(-100% - var(--menubar-h) - 20px);
  }

  .dock[data-pos='left'].hidden {
    translate: calc(-100% - var(--dock-bottom) - 12px) 0;
  }

  .dock[data-pos='right'].hidden {
    translate: calc(100% + var(--dock-bottom) + 12px) 0;
  }

  /* No glass: the icons float over the wallpaper, their own shadows kept. */
  .dock.glass.clear {
    background: none;
    border-color: transparent;
    box-shadow: none;
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }

  /*
   * Magnify: --scale/--lift are driven per frame from the pointer position (see
   * magnify.ts). The tile scales up from its bottom edge and the slot's margin
   * reserves the extra width, so neighbours are pushed aside (and the dock
   * widens) instead of being overlapped.
   */
  .slot.server {
    /* Not magnified: it is not an app, and a moving tile would read as one. */
    --scale: 1;
    margin: 0;
  }

  .slot {
    --scale: 1;
    --lift: 0px;
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 0 calc(var(--dock-gap) / 2);
    margin: 0 calc((var(--scale) - 1) * var(--dock-tile) / 2);
  }

  /* The dragged tile passes over its neighbours, not under them. */
  .slot.moving {
    z-index: 1;
  }

  [data-pos='left'] .slot,
  [data-pos='right'] .slot {
    padding: calc(var(--dock-gap) / 2) 0;
    margin: calc((var(--scale) - 1) * var(--dock-tile) / 2) 0;
  }

  .dock:has(> .after-sep) {
    --sep-room: var(--dock-sep);
  }

  /*
   * The line between the apps kept in the Dock and the open ones, as on
   * macOS. The first open app's slot keeps the separator's room in its
   * margin, which magnify reads from --dock-sep, and draws the line in the
   * middle of it, level with the tiles. The pointer passes through to the Dock.
   */
  .slot.after-sep {
    margin-left: calc((var(--scale) - 1) * var(--dock-tile) / 2 + var(--dock-sep));
  }

  .slot.after-sep::before {
    content: '';
    position: absolute;
    right: calc(100% + (var(--scale) - 1) * var(--dock-tile) / 2 + var(--dock-sep) / 2 - 0.5px);
    top: calc(var(--dock-tile) * 0.06);
    width: 1px;
    height: calc(var(--dock-tile) * 0.88);
    background: var(--dock-separator);
    pointer-events: none;
  }

  [data-pos='left'] .slot.after-sep,
  [data-pos='right'] .slot.after-sep {
    margin-left: 0;
    margin-top: calc((var(--scale) - 1) * var(--dock-tile) / 2 + var(--dock-sep));
  }

  [data-pos='left'] .slot.after-sep::before,
  [data-pos='right'] .slot.after-sep::before {
    right: auto;
    top: auto;
    bottom: calc(100% + (var(--scale) - 1) * var(--dock-tile) / 2 + var(--dock-sep) / 2 - 0.5px);
    left: calc(var(--dock-tile) * 0.06);
    width: calc(var(--dock-tile) * 0.88);
    height: 1px;
  }

  /*
   * The artwork (AppIcon) fills the tile; the tile adds what every icon shares:
   * the squircle, a soft top sheen, a hairline bevel and the drop shadow.
   */
  .tile {
    position: relative;
    width: var(--dock-tile);
    height: var(--dock-tile);
    border: 0;
    padding: 0;
    border-radius: var(--dock-tile-radius);
    display: block;
    overflow: hidden;
    background: none;
    box-shadow: var(--tile-shadow);
    transform-origin: bottom center;
    transform: translate(calc(var(--away-x) * var(--lift)), calc(var(--away-y) * var(--lift)))
      scale(var(--scale));
    transition: filter var(--dur-fast) var(--ease-out);
  }

  [data-pos='top'] .tile {
    transform-origin: top center;
  }

  [data-pos='left'] .tile {
    transform-origin: center left;
  }

  [data-pos='right'] .tile {
    transform-origin: center right;
  }

  .tile :global(svg) {
    display: block;
    width: 100%;
    height: 100%;
  }

  .tile::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    background: var(--tile-sheen);
    box-shadow: var(--tile-edge);
    pointer-events: none;
  }

  .tile:active {
    filter: brightness(0.82);
  }

  /* Launch bounce uses `translate` so it composes with the hover transform. */
  .bounce {
    animation: bounce calc(var(--dur-slow) * 2.7) linear;
  }

  /* Decelerate on the way up, accelerate on the way down, like a dropped ball. */
  @keyframes bounce {
    0% {
      translate: 0 0;
      animation-timing-function: cubic-bezier(0.2, 0.7, 0.4, 1);
    }
    30% {
      translate: calc(var(--away-x) * 18px) calc(var(--away-y) * 18px);
      animation-timing-function: cubic-bezier(0.6, 0, 0.8, 0.3);
    }
    55% {
      translate: 0 0;
      animation-timing-function: cubic-bezier(0.2, 0.7, 0.4, 1);
    }
    75% {
      translate: calc(var(--away-x) * 7px) calc(var(--away-y) * 7px);
      animation-timing-function: cubic-bezier(0.6, 0, 0.8, 0.3);
    }
    100% {
      translate: 0 0;
    }
  }

  .tooltip {
    position: absolute;
    /* Clears the hovered tile: lift (8px) + growth (0.2 × 56 ≈ 11px) + breathing room. */
    bottom: calc(100% + 27px);
    padding: 3px 10px;
    border-radius: var(--control-radius);
    font-size: var(--text-sm);
    white-space: nowrap;
    pointer-events: none;
    opacity: 0;
    translate: 0 4px;
    transition:
      opacity var(--dur-fast) var(--ease-out),
      translate var(--dur-fast) var(--ease-out);
  }

  /* The label sits on the side away from the screen edge. */
  [data-pos='top'] .tooltip {
    bottom: auto;
    top: calc(100% + 27px);
    translate: 0 -4px;
  }

  [data-pos='left'] .tooltip,
  [data-pos='right'] .tooltip {
    bottom: auto;
    top: 50%;
    translate: 0 -50%;
  }

  [data-pos='left'] .tooltip {
    left: calc(100% + 27px);
  }

  [data-pos='right'] .tooltip {
    right: calc(100% + 27px);
  }

  [data-pos='left'] .slot:hover .tooltip,
  [data-pos='right'] .slot:hover .tooltip,
  [data-pos='left'] .slot:has(.tile:focus-visible) .tooltip,
  [data-pos='right'] .slot:has(.tile:focus-visible) .tooltip {
    translate: 0 -50%;
  }

  .slot:hover .tooltip,
  .slot:has(.tile:focus-visible) .tooltip {
    opacity: 1;
    translate: 0 0;
    transition-delay: 150ms;
  }

  /* The running dot: in the Dock's padding on the screen-edge side of its tile,
     centered between the tile and the Dock's edge. */
  .dot {
    --dot-off: calc(100% + (var(--dock-pad) - var(--dot-size)) / 2);
    position: absolute;
    width: var(--dot-size);
    height: var(--dot-size);
    border-radius: 50%;
    background: var(--dock-dot);
    opacity: 0;
    transform: scale(0.4);
    transition:
      opacity var(--dur) var(--ease-out),
      transform var(--dur) var(--ease-out);
  }

  .dot.on {
    opacity: 1;
    transform: none;
  }

  [data-pos='bottom'] .dot,
  [data-pos='top'] .dot {
    left: calc(50% - var(--dot-size) / 2);
  }

  [data-pos='bottom'] .dot {
    top: var(--dot-off);
  }

  [data-pos='top'] .dot {
    bottom: var(--dot-off);
  }

  [data-pos='left'] .dot,
  [data-pos='right'] .dot {
    top: calc(50% - var(--dot-size) / 2);
  }

  [data-pos='left'] .dot {
    right: var(--dot-off);
  }

  [data-pos='right'] .dot {
    left: var(--dot-off);
  }
</style>
