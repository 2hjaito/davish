<script lang="ts">
  import { formatClock } from '../format'
  import { lang, t } from '../i18n'
  import { bindings } from '../keys/bindings.svelte'
  import { LOCAL_ID, metrics } from '../stores/metrics.svelte'
  import { servers } from '../stores/servers.svelte'
  import { ui } from '../stores/ui.svelte'
  import Icon from '../ui/Icon.svelte'
  import MenuDropdown from './MenuDropdown.svelte'
  import { buildMenus, openApp } from './menuModel.svelte'
  import NotificationMenu from './NotificationMenu.svelte'
  import { toggleMaximizeWindow } from '../api/runtime'
  import { hasNativeTrafficLights, needsWindowControls } from './platform'
  import ServerPicker from './ServerPicker.svelte'
  import { mascotFor } from '../mascot/mood'
  import MenuStat from './MenuStat.svelte'
  import { statViews } from './menuStats'
  import { settings } from '../stores/settings.svelte'
  import { syncDot } from '../stores/syncDot.svelte'
  import SystemMenu from './SystemMenu.svelte'
  import WindowControls from './WindowControls.svelte'

  let now = $state(new Date())
  const menus = $derived(buildMenus())
  let openId = $state('')

  function step(dir: -1 | 1) {
    const i = menus.findIndex((m) => m.id === openId)
    openId = menus[(i + (lang === 'ar' ? -dir : dir) + menus.length) % menus.length]?.id ?? ''
  }
  // Only a connected server is watched, so a reconnect starts a fresh
  // collector and the server's numbers disappear while it is unreachable.
  const serverId = $derived(
    servers.active?.state === 'connected' &&
      servers.active.protocol !== 'sftp' &&
      servers.active.protocol !== 'rdp'
      ? servers.active.id
      : '',
  )
  // Until then the bar shows the computer Davish runs on, said so beside
  // the numbers (ADR 0037).
  const local = $derived(!serverId)
  const watchedId = $derived(serverId || LOCAL_ID)
  const m = $derived(watchedId ? metrics.latest(watchedId) : undefined)
  const hist = $derived(watchedId ? metrics.history(watchedId) : [])
  const views = $derived(m ? statViews(settings.menubarStats, m, settings.menubarOrder) : [])
  const mascots = $derived(settings.menubarMascots)

  $effect(() => {
    const timer = setInterval(() => (now = new Date()), 1000)
    return () => clearInterval(timer)
  })

  $effect(() => {
    if (watchedId) return metrics.watch(watchedId)
  })

  // As on a title bar: double-clicking the empty part maximizes or restores.
  function onDoubleClick(e: MouseEvent) {
    const drag = getComputedStyle(e.target as Element).getPropertyValue('--wails-draggable')
    if (drag.trim() === 'drag') toggleMaximizeWindow()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
  class="menubar glass"
  class:native-lights={hasNativeTrafficLights}
  ondblclick={onDoubleClick}
>
  {#if servers.active?.tag && servers.active.color}
    <!-- A thin line in the server's color, so the environment shows with any window open. -->
    <span class="env" style:background={servers.active.color} aria-hidden="true"></span>
  {/if}
  <nav class="left" aria-label={t.menubar.label}>
    <SystemMenu />
    <ServerPicker />
    {#each menus as menu (menu.id)}
      <MenuDropdown
        {menu}
        open={openId === menu.id}
        onopen={() => (openId = menu.id)}
        onhover={() => openId && (openId = menu.id)}
        onclose={() => openId === menu.id && (openId = '')}
        onstep={step}
      />
    {/each}
  </nav>

  <div class="right">
    {#if m}
      <div class="stats">
        {#if local}
          <span class="local" title={t.menubar.localTitle}>{t.menubar.local}</span>
        {/if}
        {#each views as view (view.id)}
          <MenuStat {view} history={hist} end={m.at} mascot={mascotFor(mascots, view.id)} />
        {/each}
      </div>
    {/if}
    <button
      class="mbtn search"
      aria-label={t.menubar.search(bindings.label('global.spotlight'))}
      title={t.menubar.search(bindings.label('global.spotlight'))}
      aria-expanded={ui.spotlight}
      onclick={() => ui.toggleSpotlight()}
    >
      <Icon name="search" size={15} />
    </button>
    {#if syncDot.state}
      <button
        class="mbtn syncdot"
        aria-label={t.menubar.sync[syncDot.state]}
        title={t.menubar.sync[syncDot.state]}
        onclick={() => {
          ui.settingsPane = 'account'
          openApp('settings')
        }}
      >
        <span class="dot" aria-hidden="true"></span>
      </button>
    {/if}
    <NotificationMenu />
    <span class="clock">{formatClock(now, t.menubar)}</span>
    {#if needsWindowControls}<WindowControls />{/if}
  </div>
</header>

<style>
  .menubar {
    position: absolute;
    top: 0;
    left: 0;
    right: 0;
    height: var(--menubar-h);
    z-index: 1000;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 12px;
    font-size: var(--text-md);
    border-radius: 0;
    border-width: 0 0 1px 0;
    /* Lets the user move the OS window by the menu bar when it is not maximized. */
    --wails-draggable: drag;
  }

  /*
   * The blur sits on a pseudo-element: an element with backdrop-filter becomes
   * the backdrop root of its descendants, which would leave the dropdown menus
   * inside the bar unable to blur the windows underneath them.
   */
  .menubar.glass {
    background: none;
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }

  .menubar::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    background: var(--glass-bg);
    -webkit-backdrop-filter: var(--glass-blur);
    backdrop-filter: var(--glass-blur);
    /* App.svelte flips this after a wallpaper change: WebKit keeps a stale blur otherwise. */
    opacity: var(--backdrop-nudge, 1);
  }

  /* Drawn over the bottom border and just below it, never inside the bar:
     3px inside it covered the names under the readings. */
  .env {
    position: absolute;
    left: 0;
    right: 0;
    bottom: -2px;
    height: 2px;
    opacity: 0.8;
    pointer-events: none;
  }

  /* Room for the macOS close/minimize/zoom buttons drawn by the OS. */
  .menubar.native-lights {
    padding-left: 78px;
  }

  .left,
  .right {
    display: flex;
    align-items: center;
  }

  .left {
    flex-shrink: 0;
    gap: 2px;
  }

  .right {
    flex: 1;
    min-width: 0;
    align-self: stretch;
    justify-content: flex-end;
    gap: 16px;
    margin-inline-start: 16px;
    font-variant-numeric: tabular-nums;
  }

  /*
   * Stats that do not fit wrap onto a second line, which the height hides, so
   * the last ones go first on any font, language or server name.
   */
  .stats {
    flex: 1;
    min-width: 0;
    height: var(--menubar-h);
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    column-gap: 6px;
    overflow: hidden;
  }

  .local {
    align-self: center;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--fg-label);
  }

  /* Custom properties inherit, so reset it for everything inside the bar,
     otherwise clicks on buttons and menus would start a window drag. */
  .menubar :global(*) {
    --wails-draggable: no-drag;
  }

  /* Except what only shows text: the stats and the clock fill most of the
     bar, and are where the window is grabbed to move it. */
  .right,
  .stats,
  .clock {
    --wails-draggable: drag;
  }

  /* One color only: something about sync needs a look. */
  .syncdot .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }

  .menubar :global(.mbtn) {
    white-space: nowrap;
    background: transparent;
    border: 0;
    padding: 2px 9px;
    border-radius: 6px;
    transition: background var(--dur-fast) var(--ease-out);
  }

  .menubar :global(.mbtn:hover) {
    background: var(--glass-hover);
  }

  .menubar :global(.mbtn.picker) {
    background: var(--glass-highlight);
  }

  .clock {
    flex-shrink: 0;
    font-weight: 500;
    white-space: nowrap;
  }
</style>
