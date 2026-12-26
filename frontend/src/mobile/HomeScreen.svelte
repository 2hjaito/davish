<script lang="ts">
  import { apps } from '../apps/registry'
  import type { AppId } from '../apps/types'
  import { t } from '../lib/i18n'
  import { notifications } from '../lib/stores/notifications.svelte'
  import { servers } from '../lib/stores/servers.svelte'
  import Icon from '../lib/ui/Icon.svelte'
  import { widgetDefs } from '../lib/widgets/registry'
  import AppTile from './AppTile.svelte'
  import { displayOrder } from '../lib/shell/groups'
  import AppLibrary from './AppLibrary.svelte'
  import { appsFor, gridIds, isSwipe, isSwipeUp, swipeTarget, widgetsFor } from './home'
  import type { Seen } from './lastSeen'
  import { dockChoice } from './dockChoice.svelte'
  import { homeChoice } from './homeChoice.svelte'
  import { claimBack } from '../lib/ui/backStack'
  import { haptic } from '../lib/api/mobile/system'
  import { formatClock } from '../lib/format'

  interface Props {
    serverID: string
    /** The server's last readings, shown while it is not connected. */
    seen?: Seen | undefined
    onopen: (id: AppId) => void
    onservers: () => void
  }

  let { serverID, seen, onopen, onservers }: Props = $props()

  const connected = $derived(servers.list.find((s) => s.id === serverID)?.state === 'connected')
  let online = $state(navigator.onLine)

  const platform = $derived(servers.platformOf(serverID))
  const protocol = $derived(servers.protocolOf(serverID))
  const kinds = $derived(widgetsFor(platform, protocol))
  // The person's page of apps (homeChoice), less those in the Dock.
  const grid = $derived(
    appsFor(
      apps,
      gridIds(
        protocol,
        homeChoice.ids.filter((id) => !dockChoice.ids.includes(id)),
      ),
      platform,
      protocol,
    ),
  )

  // Arranging, as an iPhone's home screen: a touch and hold starts it, the
  // icons jiggle, one dragged onto another takes its place, − takes one off
  // the page (it stays in the library), Done or Back ends it.
  let editing = $state(false)
  let mainEl = $state<HTMLElement>()
  $effect(() => {
    if (editing && mainEl) return claimBack(mainEl, () => (editing = false))
  })
  const HOLD_MS = 450
  let press: { x: number; y: number; timer: ReturnType<typeof setTimeout> } | null = null
  let drag = $state<{ id: AppId; x: number; y: number; dx: number; dy: number } | null>(null)
  // The click that ends a hold or a drag must not open the app.
  let swallowClick = false
  function appDown(e: PointerEvent, id: AppId) {
    if (!e.isPrimary) return
    const x = e.clientX
    const y = e.clientY
    if (editing) {
      drag = { id, x, y, dx: 0, dy: 0 }
      return
    }
    press = {
      x,
      y,
      timer: setTimeout(() => {
        press = null
        editing = true
        swallowClick = true
        haptic()
        drag = { id, x, y, dx: 0, dy: 0 }
      }, HOLD_MS),
    }
  }
  function appMove(e: PointerEvent) {
    if (press && Math.hypot(e.clientX - press.x, e.clientY - press.y) > 10) {
      clearTimeout(press.timer)
      press = null
    }
    if (drag) drag = { ...drag, dx: e.clientX - drag.x, dy: e.clientY - drag.y }
  }
  function appUp(e: PointerEvent) {
    if (press) {
      clearTimeout(press.timer)
      press = null
    }
    if (!drag) return
    const moved = Math.hypot(drag.dx, drag.dy) > 10
    const over = document
      .elementsFromPoint(e.clientX, e.clientY)
      .map((el) => el.closest<HTMLElement>('[data-app]'))
      .find((el) => el && el.dataset.app !== drag?.id)
    if (moved && over?.dataset.app) homeChoice.move(drag.id, over.dataset.app as AppId)
    if (moved) swallowClick = true
    drag = null
  }
  function openApp(id: AppId) {
    if (swallowClick) {
      swallowClick = false
      return
    }
    if (!editing) onopen(id)
  }
  // The handle carries the same warm dot as the desktop rail: another
  // server has a warning or an error unread.
  // A sideways swipe goes to the next or previous server, in the drawer's
  // order, as a phone's home pages do.
  // The app library: every app, over the home screen (AppLibrary.svelte).
  let library = $state(false)
  let start: { x: number; y: number } | null = null
  function down(e: PointerEvent) {
    start = e.isPrimary ? { x: e.clientX, y: e.clientY } : null
  }
  function up(e: PointerEvent) {
    if (!start || !e.isPrimary || editing) return
    const dx = e.clientX - start.x
    const dy = e.clientY - start.y
    start = null
    if (isSwipeUp(dx, dy)) {
      library = true
      return
    }
    if (!isSwipe(dx, dy)) return
    const order = displayOrder(servers.list).map((s) => s.id)
    const next = swipeTarget(order, serverID, dx < 0 ? 1 : -1)
    if (next) servers.select(next)
  }
  const alert = $derived(
    notifications.list.some((n) => n.serverID && n.serverID !== serverID && n.level !== 'info'),
  )
</script>

<button class="handle glass" aria-label={t.mobile.openServers} onclick={onservers}>
  <Icon name="chevronRight" size={14} />
  {#if alert}<span class="alert"></span>{/if}
</button>

<svelte:window
  ononline={() => (online = true)}
  onoffline={() => (online = false)}
  onpointermove={appMove}
  onpointerup={appUp}
/>

<main
  class="home"
  class:editing
  bind:this={mainEl}
  onpointerdown={down}
  onpointerup={up}
  onpointercancel={() => (start = null)}
>
  {#if editing}
    <button class="done btn btn-primary" onclick={() => (editing = false)}>{t.mobile.done}</button>
  {/if}
  {#if seen && !connected}
    <!-- With no network, or the connection gone, the readings the phone
         took last, with when: the live widgets below have nothing. -->
    <section class="seen glass">
      <p class="state">
        <Icon name="clock" size={14} />
        {online ? t.mobile.notConnected : t.mobile.noNetwork}
      </p>
      <p class="when">{t.mobile.lastReadings(formatClock(new Date(seen.at), t.menubar))}</p>
      <p class="readings">
        {#each seen.readings as r (r.label)}
          <span><b>{r.label}</b> {r.value}</span>
        {/each}
      </p>
    </section>
  {/if}
  {#if kinds.length > 0}
    <div class="widgets">
      {#each kinds as kind (kind)}
        {@const def = widgetDefs[kind]}
        {@const opens = def.opens}
        <div
          class="widget"
          role="button"
          tabindex="0"
          aria-label={def.label()}
          onclick={() => opens && onopen(opens)}
          onkeydown={(e) => e.key === 'Enter' && opens && onopen(opens)}
        >
          {#await def.load() then m}<m.default {serverID} size="S" />{/await}
        </div>
      {/each}
    </div>
  {/if}

  <div class="apps">
    {#each grid as app (app.id)}
      <button
        class="app"
        class:dragging={drag?.id === app.id}
        data-app={app.id}
        style:translate={drag?.id === app.id ? `${drag.dx}px ${drag.dy}px` : undefined}
        onpointerdown={(e) => appDown(e, app.id)}
        oncontextmenu={(e) => e.preventDefault()}
        onclick={() => openApp(app.id)}
      >
        <span class="icon"><AppTile id={app.id} /></span>
        <span class="label">{app.label}</span>
        {#if editing}
          <span
            class="remove"
            role="button"
            tabindex="0"
            aria-label={t.mobile.removeFromHome(app.label)}
            onpointerdown={(e) => e.stopPropagation()}
            onclick={(e) => {
              e.stopPropagation()
              homeChoice.remove(app.id)
            }}
            onkeydown={(e) => e.key === 'Enter' && homeChoice.remove(app.id)}>−</span
          >
        {/if}
      </button>
    {/each}
  </div>
</main>

{#if library}
  <AppLibrary
    {serverID}
    {onopen}
    onclose={() => (library = false)}
    onadd={(id) => {
      homeChoice.add(id)
      library = false
      editing = true
    }}
  />
{/if}

<style>
  .home {
    /* No scrolling: a sideways move changes server, an upward one opens the
       app library, both read here. */
    touch-action: none;
    position: absolute;
    inset: calc(var(--sat) + 68px) 16px 124px 34px;
    /* One page, as a phone's home screen: the rest is in the app library. */
    overflow: hidden;
    scrollbar-width: none;
  }

  .seen {
    margin-bottom: 12px;
    padding: 12px 14px;
    border-radius: 20px;
  }

  .state {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    font: 600 var(--text-md) var(--font-ui);
  }

  .when {
    margin: 2px 0 0;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .readings {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    margin: 8px 0 0;
    font: 500 var(--text-md) var(--font-ui);
    font-variant-numeric: tabular-nums;
  }

  .readings b {
    color: var(--fg-muted);
    font-weight: 500;
  }

  .widgets {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }

  .widget {
    height: 104px;
    border-radius: 20px;
    overflow: hidden;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .widget:active,
  .app:active .icon {
    transform: scale(0.95);
  }

  .apps {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    row-gap: 18px;
    margin-top: 26px;
  }

  .app {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    color: var(--desk-label, var(--fg));
    font: 500 var(--text-xs) var(--font-ui);
    -webkit-tap-highlight-color: transparent;
  }

  .icon {
    line-height: 0;
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .label {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The edge of the server list, as the desktop rail's tab (#590). */
  .handle {
    position: absolute;
    top: calc(var(--sat) + 76px);
    left: 0;
    width: 24px;
    height: 56px;
    padding: 0;
    border-left: 0;
    border-radius: 0 14px 14px 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--fg-muted);
    z-index: 5;
  }

  .alert {
    position: absolute;
    top: 7px;
    right: 5px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }

  /* A tablet, or a phone on its side: more widgets and apps in a row. */
  :global([data-wide]) .widgets {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  :global([data-wide]) .apps {
    grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
  }

  @media (max-height: 500px) {
    .home {
      inset: calc(var(--sat) + 60px) 16px 84px 34px;
    }
  }

  /* Arranging: the icons jiggle, the dragged one follows the finger. */
  .editing .app .icon {
    animation: jiggle 0.3s ease-in-out infinite alternate;
  }

  .editing .app:nth-child(even) .icon {
    animation-delay: -0.15s;
  }

  @keyframes jiggle {
    from {
      rotate: -1.5deg;
    }
    to {
      rotate: 1.5deg;
    }
  }

  .app {
    position: relative;
  }

  .app.dragging {
    z-index: 5;
    transition: none;
  }

  .app.dragging .icon {
    animation: none;
    scale: 1.12;
  }

  .remove {
    position: absolute;
    top: -6px;
    left: calc(50% - 38px);
    width: 22px;
    height: 22px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--glass-bg-strong);
    color: var(--fg);
    font: 700 16px/1 var(--font-ui);
    box-shadow: var(--tile-shadow);
  }

  .done {
    position: absolute;
    top: 0;
    right: 0;
    z-index: 6;
  }
</style>
