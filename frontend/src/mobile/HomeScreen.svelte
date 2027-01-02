<script lang="ts">
  import { apps } from '../apps/registry'
  import type { AppId } from '../apps/types'
  import { haptic } from '../lib/api/mobile/system'
  import { formatClock } from '../lib/format'
  import { t } from '../lib/i18n'
  import { servers } from '../lib/stores/servers.svelte'
  import { claimBack } from '../lib/ui/backStack'
  import Icon from '../lib/ui/Icon.svelte'
  import { widgetDefs } from '../lib/widgets/registry'
  import AppLibrary from './AppLibrary.svelte'
  import AppTile from './AppTile.svelte'
  import { arrange, dropTarget } from './arrange.svelte'
  import { dockChoice } from './dockChoice.svelte'
  import {
    appsFor,
    gridIds,
    isSwipeUp,
    rowsThatFit,
    shownPages,
    spreadGap,
    widgetsFor,
  } from './home'
  import { homeChoice } from './homeChoice.svelte'
  import { homeWidgets } from './homeWidgets.svelte'
  import type { WidgetKind } from '../lib/widgets/kinds'
  import type { Seen } from './lastSeen'

  interface Props {
    serverID: string
    /** The server's last readings, shown while it is not connected. */
    seen?: Seen | undefined
    onopen: (id: AppId) => void
    /** The app library is up (the shell opens it again on the way back). */
    library?: boolean
    /** An app opened from the library: Back returns to the library. */
    onopenfromlibrary?: (id: AppId) => void
  }

  let { serverID, seen, onopen, library = $bindable(false), onopenfromlibrary }: Props = $props()

  // While it connects the live widgets are coming: the last readings are
  // for a server that is not connected and not on its way.
  const connected = $derived(
    ['connected', 'connecting'].includes(servers.list.find((s) => s.id === serverID)?.state ?? ''),
  )
  let online = $state(navigator.onLine)

  const platform = $derived(servers.platformOf(serverID))
  const protocol = $derived(servers.protocolOf(serverID))
  const kind = $derived(servers.kindOf(serverID))
  const kinds = $derived(widgetsFor(platform, protocol, homeWidgets.kinds, kind))
  /** The widgets this server shows on a stored page. */
  const kindsOn = (page: number) => kinds.filter((k) => homeWidgets.pageOf(k) === page)

  // The pages of apps (homeChoice), less those in the Dock and those this
  // server cannot run. While arranging an empty page waits at the end, so
  // an app or a widget can be taken to a new one. A page a widget is on is
  // there even with no apps.
  const pages = $derived.by(() => {
    if (protocol === 'sftp') return [appsFor(apps, gridIds(protocol), platform, protocol, kind)]
    const stored = homeChoice.pages.map((p) => p)
    for (const k of kinds) while (stored.length <= homeWidgets.pageOf(k)) stored.push([])
    const shown = stored.map((page) =>
      appsFor(
        apps,
        page.filter((id) => !dockChoice.ids.includes(id)),
        platform,
        protocol,
        kind,
      ),
    )
    return arrange.editing ? [...shown, []] : shown
  })

  // A page holds a set number of apps, but a short screen fits fewer rows:
  // the last one was cut off above the Dock. The pager measures how many
  // rows fit (under the widgets, on a page that has them) and what does not
  // fit goes on a page after, still part of its stored page (home.shownPages).
  const ROW_GAP = 18
  // The rows share what is left of the page instead of leaving a strip under
  // the last one, up to this gap.
  const ROW_GAP_MAX = 26
  // head: what the start of each stored page holds, under what is above
  // its apps; rest: a page of apps alone.
  let fit = $state<{ head: Record<number, number>; rest: number }>({ head: {}, rest: Infinity })
  let gaps = $state<{ head: Record<number, number>; rest: number }>({ head: {}, rest: ROW_GAP })
  const shown = $derived(shownPages(pages, (p) => fit.head[p] ?? fit.rest, fit.rest))
  /** Whether a shown page is the start of its stored page (its widgets on top). */
  const isHead = (i: number) => shown.findIndex((v) => v.page === shown[i]?.page) === i
  // The empty page that waits at the end while arranging is not counted:
  // one page keeps its layout when arranging starts, or its last row would
  // move to the next page under the user's finger.
  const single = $derived(shown.length - (arrange.editing ? 1 : 0) <= 1)

  function measure() {
    const sections = [...(pager?.querySelectorAll<HTMLElement>('.page') ?? [])]
    const first = sections[0]?.querySelector<HTMLElement>('.apps')
    const app = pager?.querySelector<HTMLElement>('.apps .app')
    if (!sections[0] || !first || !app) return
    const cols = getComputedStyle(first).gridTemplateColumns.split(' ').filter(Boolean).length || 4
    const box = sections[0].getBoundingClientRect()
    const pad = parseFloat(getComputedStyle(first).paddingTop) || 0
    const row = app.getBoundingClientRect().height
    // One page keeps the plain gap: what is left stays under the rows, as
    // room above the Dock. Split pages spread their rows over the page.
    const plain = mainEl?.classList.contains('single')
    const spread = (height: number, n: number) =>
      plain ? ROW_GAP : spreadGap(height, row, ROW_GAP, ROW_GAP_MAX, n / cols)
    const rest = cols * rowsThatFit(box.height - pad + 1, row, ROW_GAP)
    const next = { head: {} as Record<number, number>, rest }
    const nextGaps = { head: {} as Record<number, number>, rest: spread(box.height - pad, rest) }
    for (const s of sections) {
      const grid = s.querySelector<HTMLElement>('.apps')
      if (s.dataset.head !== 'true' || !grid) continue
      // A pixel of slack: layout lands on fractions, and a row that fits
      // exactly must not be pushed to the next page by 0.4px.
      const under = s.getBoundingClientRect().bottom - grid.getBoundingClientRect().top - pad + 1
      const page = Number(s.dataset.page)
      next.head[page] = cols * rowsThatFit(under, row, ROW_GAP)
      nextGaps.head[page] = spread(under - 1, next.head[page])
    }
    if (JSON.stringify(next) !== JSON.stringify(fit)) fit = next
    if (JSON.stringify(nextGaps) !== JSON.stringify(gaps)) gaps = nextGaps
  }

  $effect(() => {
    if (!pager) return
    const ro = new ResizeObserver(() => measure())
    ro.observe(pager)
    return () => ro.disconnect()
  })
  // The widgets and the last readings change what is left under them.
  $effect(() => {
    void kinds.length
    void homeWidgets.pages
    void connected
    void seen
    void pages
    requestAnimationFrame(() => measure())
  })

  // Which page is in view, from the sideways scroll.
  let pager = $state<HTMLElement>()
  let current = $state(0)
  // Pages sit PAGE_GAP apart, so no edge of the next one shows.
  const PAGE_GAP = 32
  function onScroll() {
    if (pager) current = Math.round(pager.scrollLeft / Math.max(1, pager.clientWidth + PAGE_GAP))
  }
  function goTo(page: number) {
    pager?.scrollTo({ left: page * (pager.clientWidth + PAGE_GAP), behavior: 'smooth' })
  }

  // Arranging, as an iPhone's home screen. Back, or a tap on an empty spot,
  // ends it.
  let mainEl = $state<HTMLElement>()
  $effect(() => {
    if (arrange.editing && mainEl) return claimBack(mainEl, () => arrange.stop())
  })

  const HOLD_MS = 450
  const EDGE_PX = 28
  const EDGE_MS = 500
  let press: { id: AppId; x: number; y: number; timer?: ReturnType<typeof setTimeout> } | null =
    null
  let edgeTimer: ReturnType<typeof setTimeout> | undefined
  // The click a hold or a drag ends with must not open the app.
  let swallowClick = false
  // A widget picked up while arranging, and the press that may become one.
  let widgetDrag = $state<{ kind: WidgetKind; x: number; y: number } | null>(null)
  let widgetPress: {
    kind: WidgetKind
    x: number
    y: number
    timer?: ReturnType<typeof setTimeout>
  } | null = null

  function widgetDown(e: PointerEvent, kind: WidgetKind) {
    if (!e.isPrimary) return
    const { clientX: x, clientY: y } = e
    if (arrange.editing) {
      widgetPress = { kind, x, y }
      return
    }
    widgetPress = {
      kind,
      x,
      y,
      timer: setTimeout(() => {
        widgetPress = null
        arrange.start()
        swallowClick = true
        haptic()
        widgetDrag = { kind, x, y }
      }, HOLD_MS),
    }
  }

  // Held at the screen's edge, the pages turn under the finger.
  function edgeTurn(x: number) {
    const edge = x < EDGE_PX ? -1 : x > innerWidth - EDGE_PX ? 1 : 0
    if (!edge) {
      clearTimeout(edgeTimer)
      edgeTimer = undefined
    } else if (!edgeTimer) {
      edgeTimer = setTimeout(() => {
        edgeTimer = undefined
        const next = Math.min(Math.max(current + edge, 0), shown.length - 1)
        if (next !== current) goTo(next)
      }, EDGE_MS)
    }
  }

  // A widget lands on the page under the finger: its stored page, a new one
  // for the page that waits at the end. A full page keeps it where it was.
  function dropWidget(kind: WidgetKind, x: number, y: number) {
    let page: number | null = null
    for (const el of document.elementsFromPoint(x, y)) {
      const at = el.closest<HTMLElement>('[data-page]')
      if (at?.dataset.page !== undefined) {
        page = Number(at.dataset.page)
        break
      }
    }
    const from = homeWidgets.pageOf(kind)
    if (page === null || page === from) return
    homeChoice.ensurePage(page)
    if (homeWidgets.toPage(kind, page)) homeChoice.prune(from)
  }

  function appDown(e: PointerEvent, id: AppId) {
    if (!e.isPrimary) return
    const { clientX: x, clientY: y } = e
    // Arranging already: a move picks it up.
    if (arrange.editing) {
      press = { id, x, y }
      return
    }
    press = {
      id,
      x,
      y,
      timer: setTimeout(() => {
        press = null
        arrange.start()
        swallowClick = true
        haptic()
        arrange.drag = { id, from: 'page', x, y }
      }, HOLD_MS),
    }
  }

  function onMove(e: PointerEvent) {
    if (widgetPress && Math.hypot(e.clientX - widgetPress.x, e.clientY - widgetPress.y) > 10) {
      if (arrange.editing && !widgetDrag)
        widgetDrag = { kind: widgetPress.kind, x: e.clientX, y: e.clientY }
      clearTimeout(widgetPress.timer)
      widgetPress = null
    }
    if (widgetDrag) {
      widgetDrag = { ...widgetDrag, x: e.clientX, y: e.clientY }
      edgeTurn(e.clientX)
      return
    }
    if (press && Math.hypot(e.clientX - press.x, e.clientY - press.y) > 10) {
      if (arrange.editing && !arrange.drag)
        arrange.drag = { id: press.id, from: 'page', x: e.clientX, y: e.clientY }
      clearTimeout(press.timer)
      press = null
    }
    const drag = arrange.drag
    if (!drag) return
    arrange.drag = { ...drag, x: e.clientX, y: e.clientY }
    edgeTurn(e.clientX)
  }

  function onUp(e: PointerEvent) {
    if (press) {
      clearTimeout(press.timer)
      press = null
    }
    if (widgetPress) {
      clearTimeout(widgetPress.timer)
      widgetPress = null
    }
    clearTimeout(edgeTimer)
    edgeTimer = undefined
    const wd = widgetDrag
    if (wd) {
      widgetDrag = null
      swallowClick = true
      setTimeout(() => (swallowClick = false), 400)
      dropWidget(wd.kind, e.clientX, e.clientY)
      return
    }
    const drag = arrange.drag
    if (!drag) return
    arrange.drag = null
    swallowClick = true
    setTimeout(() => (swallowClick = false), 400)
    const to = dropTarget(e.clientX, e.clientY, drag.id)
    if (!to) return
    if (drag.from === 'page') {
      if (to.kind === 'app') homeChoice.move(drag.id, to.id)
      else if (to.kind === 'page') homeChoice.toPage(drag.id, to.page)
      else {
        // Into the Dock: the app there takes this one's place on the page.
        const out = dockChoice.ids[to.slot]
        if (!out) return
        dockChoice.set(to.slot, drag.id)
        homeChoice.swapWithDock(drag.id, out)
      }
    } else if (to.kind === 'app') {
      // Out of the Dock onto an app: the two change places.
      const slot = dockChoice.ids.indexOf(drag.id)
      if (slot < 0) return
      dockChoice.set(slot, to.id)
      homeChoice.swapWithDock(to.id, drag.id)
    }
  }

  // While an icon is dragged the finger moves it, not the pages. The
  // listener sits on the home screen, not the window: a touchmove listener
  // that may cancel makes iOS wait for it before each scroll it covers, and
  // the apps open above the home screen, outside it.
  function noScroll(e: TouchEvent) {
    if (arrange.drag || widgetDrag) e.preventDefault()
  }
  $effect(() => {
    const el = mainEl
    if (!el) return
    el.addEventListener('touchmove', noScroll, { passive: false })
    return () => el.removeEventListener('touchmove', noScroll)
  })

  function openApp(id: AppId) {
    if (swallowClick) {
      swallowClick = false
      return
    }
    if (!arrange.editing) onopen(id)
  }

  // A swipe up opens the app library, as an iPhone's; sideways turns pages
  // (the browser scrolls them).
  let start: { x: number; y: number } | null = null
  function down(e: PointerEvent) {
    start = e.isPrimary ? { x: e.clientX, y: e.clientY } : null
  }
  function up(e: PointerEvent) {
    if (!start || !e.isPrimary || arrange.editing) return
    const dx = e.clientX - start.x
    const dy = e.clientY - start.y
    start = null
    if (isSwipeUp(dx, dy)) library = true
  }

  const dragged = $derived(arrange.drag?.id)

  // A tap on an empty spot ends arranging, as on an iPhone; not the click a
  // drag or a hold ends with, nor one on an app, a widget or a button.
  function tapEmpty(e: MouseEvent) {
    if (!arrange.editing || swallowClick) return
    if ((e.target as Element).closest('.app, .widget, button, .bar')) return
    arrange.stop()
  }
</script>

<svelte:window
  ononline={() => (online = true)}
  onoffline={() => (online = false)}
  onpointermove={onMove}
  onpointerup={onUp}
  onpointercancel={onUp}
/>

<!-- The tap on an empty spot that ends arranging has its keyboard way in
     Back and Esc (claimBack above). -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<main
  class="home"
  class:editing={arrange.editing}
  class:single
  bind:this={mainEl}
  onpointerdown={down}
  onpointerup={up}
  onpointercancel={() => (start = null)}
  onclick={tapEmpty}
>
  {#if arrange.editing}
    <div class="bar glass">
      <button class="btn-sm add-widget" onclick={() => onopen('widgets')}>
        <Icon name="plus" size={13} />{t.apps.widgets}
      </button>
    </div>
  {/if}
  <div class="pager" bind:this={pager} onscroll={onScroll}>
    {#each shown as view, i (i)}
      {@const page = view.apps}
      {@const head = isHead(i)}
      {@const here = head ? kindsOn(view.page) : []}
      <section
        class="page"
        data-page={view.page}
        data-head={head}
        aria-label={t.mobile.page(i + 1, shown.length)}
      >
        {#if i === 0 && seen && !connected}
          <!-- With no network, or the connection gone, the readings the
               phone took last, with when: the live widgets have nothing. -->
          <section class="seen glass">
            <p class="state">
              <Icon name="clock" size={14} />
              {online ? t.mobile.notConnected : t.mobile.noNetwork}
            </p>
            <p class="when">
              {t.mobile.lastReadings(formatClock(new Date(seen.at), t.menubar))}
            </p>
            <p class="readings">
              {#each seen.readings as r (r.label)}
                <span><b>{r.label}</b> {r.value}</span>
              {/each}
            </p>
          </section>
        {/if}
        {#if here.length > 0}
          <div class="widgets">
            {#each here as kind (kind)}
              {@const def = widgetDefs[kind]}
              {@const opens = def.opens}
              <div
                class="widget"
                class:lifted={widgetDrag?.kind === kind}
                role="button"
                tabindex="0"
                aria-label={def.label()}
                onpointerdown={(e) => widgetDown(e, kind)}
                oncontextmenu={(e) => e.preventDefault()}
                onclick={() => !arrange.editing && !swallowClick && opens && onopen(opens)}
                onkeydown={(e) => e.key === 'Enter' && opens && onopen(opens)}
              >
                <div class="widget-body">
                  {#await def.load() then m}<m.default {serverID} size="S" />{/await}
                </div>
                {#if arrange.editing}
                  <button
                    class="remove"
                    aria-label={t.mobile.widgetOff}
                    onpointerdown={(e) => e.stopPropagation()}
                    onclick={(e) => {
                      e.stopPropagation()
                      const from = homeWidgets.pageOf(kind)
                      homeWidgets.toggle(kind)
                      homeChoice.prune(from)
                    }}>−</button
                  >
                {/if}
              </div>
            {/each}
          </div>
        {/if}
        <div
          class="apps"
          style:row-gap="{head ? (gaps.head[view.page] ?? gaps.rest) : gaps.rest}px"
        >
          {#each page as app (app.id)}
            <button
              class="app"
              class:lifted={dragged === app.id}
              data-home-app={app.id}
              onpointerdown={(e) => appDown(e, app.id)}
              oncontextmenu={(e) => e.preventDefault()}
              onclick={() => openApp(app.id)}
            >
              <span class="icon"><AppTile id={app.id} /></span>
              <span class="label">{app.label}</span>
              {#if arrange.editing}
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
      </section>
    {/each}
  </div>
</main>

{#if shown.length > 1}
  <div class="dots" aria-hidden="true">
    {#each shown as _page, i (i)}
      <span class:on={i === current}></span>
    {/each}
  </div>
{/if}

{#if widgetDrag}
  <!-- The widget under the finger, small, over everything. -->
  <span class="ghost widget-ghost" style:left="{widgetDrag.x}px" style:top="{widgetDrag.y}px">
    {widgetDefs[widgetDrag.kind].label()}
  </span>
{/if}

{#if dragged && arrange.drag}
  <!-- The icon under the finger, over everything, the Dock included. -->
  <span class="ghost" style:left="{arrange.drag.x}px" style:top="{arrange.drag.y}px">
    <AppTile id={dragged} />
  </span>
{/if}

{#if library}
  <AppLibrary
    {serverID}
    onopen={(id) => (onopenfromlibrary ?? onopen)(id)}
    onclose={() => (library = false)}
    onadd={(id) => {
      homeChoice.add(id, current)
      library = false
      arrange.start()
    }}
  />
{/if}

<style>
  .home {
    position: absolute;
    inset: calc(var(--sat) + 68px) 16px 136px 16px;
    display: flex;
    flex-direction: column;
  }

  /* The pages side by side; a sideways swipe turns them, one at a time. */
  .pager {
    flex: 1;
    min-height: 0;
    display: flex;
    overflow-x: auto;
    overflow-y: hidden;
    gap: 32px;
    scroll-snap-type: x mandatory;
    overscroll-behavior-x: contain;
    scrollbar-width: none;
    touch-action: pan-x;
  }

  .pager::-webkit-scrollbar {
    display: none;
  }

  .page {
    flex: none;
    width: 100%;
    height: 100%;
    overflow: hidden;
    scroll-snap-align: start;
    scroll-snap-stop: always;
  }

  /* Over the header while arranging, as on an iPhone: taking room in the
     page would push a row of apps off it. */
  .bar {
    position: absolute;
    top: -58px;
    left: -6px;
    right: -6px;
    z-index: 11;
    box-sizing: border-box;
    height: 44px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 2px;
    border-radius: 16px;
  }

  .add-widget {
    display: inline-flex;
    align-items: center;
    gap: 6px;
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
    margin-bottom: 20px;
  }

  .widget {
    position: relative;
    height: 104px;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .widget-body {
    height: 100%;
    border-radius: 20px;
    overflow: hidden;
  }

  .widget:active,
  .app:active .icon {
    transform: scale(0.95);
  }

  .apps {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    align-content: start;
    row-gap: 18px;
    padding-top: 4px;
  }

  .app {
    position: relative;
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

  /* A tablet, or a phone on its side: more widgets and apps in a row. */
  :global([data-wide]) .widgets {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  :global([data-wide]) .apps {
    grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
  }

  @media (max-height: 500px) {
    .home,
    .home.single {
      inset: calc(var(--sat) + 60px) 16px 96px 16px;
    }
  }

  /* The page dots, just above the Dock. */
  /* One page has no dots: the apps may use their strip above the Dock, so a
     fourth row that misses by a few pixels still fits (the pager measures
     again when it grows). */
  .home.single {
    bottom: 104px;
  }

  .dots {
    position: absolute;
    left: 0;
    right: 0;
    bottom: calc(var(--sab) + 112px);
    display: flex;
    justify-content: center;
    gap: 8px;
    pointer-events: none;
  }

  .dots span {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: color-mix(in srgb, var(--fg) 25%, transparent);
  }

  .dots span.on {
    background: var(--fg);
  }

  /* Arranging: the icons jiggle; the picked one waits faded while its copy
     follows the finger. */
  .editing .app .icon {
    animation: jiggle 0.3s ease-in-out infinite alternate;
  }

  .editing .app:nth-child(even) .icon {
    animation-delay: -0.15s;
  }

  .editing .widget {
    animation: jiggle-small 0.3s ease-in-out infinite alternate;
  }

  @keyframes jiggle {
    from {
      rotate: -1.5deg;
    }
    to {
      rotate: 1.5deg;
    }
  }

  @keyframes jiggle-small {
    from {
      rotate: -0.5deg;
    }
    to {
      rotate: 0.5deg;
    }
  }

  .app.lifted,
  .widget.lifted {
    opacity: 0.25;
  }

  .ghost {
    position: fixed;
    z-index: 100;
    translate: -50% -50%;
    scale: 1.12;
    line-height: 0;
    pointer-events: none;
    filter: drop-shadow(0 10px 18px rgba(0, 0, 0, 0.3));
  }

  /* A widget on its way: its name on a small card, the page under it shows
     where it lands. */
  .widget-ghost {
    scale: 1;
    padding: 14px 18px;
    border-radius: var(--widget-radius);
    background: var(--glass-dark-bg, rgba(20, 22, 28, 0.85));
    color: #fff;
    font-size: var(--text-sm);
    font-weight: 600;
    line-height: 1.2;
    white-space: nowrap;
  }

  .remove {
    position: absolute;
    top: -6px;
    left: calc(50% - 38px);
    z-index: 2;
    width: 24px;
    height: 24px;
    display: grid;
    place-items: center;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--glass-bg-strong);
    color: var(--fg);
    font: 700 16px/1 var(--font-ui);
    box-shadow: var(--tile-shadow);
  }

  .widget .remove {
    left: -6px;
  }
</style>
