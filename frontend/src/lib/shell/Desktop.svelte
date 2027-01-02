<script lang="ts">
  import { onDestroy, untrack } from 'svelte'

  import { apps, availableOn, getApp, isAvailable, loadApp } from '../../apps/registry'
  import type { AppDef } from '../../apps/types'
  import { monitorSetIdle, monitorSetThresholds } from '../api/monitor'
  import { nginxCheckCerts } from '../api/nginx'
  import { packagesCheckSecurity } from '../api/packages'
  import { exitDemo, hasRuntime, isDemo } from '../api/runtime'
  import { audit } from '../stores/audit.svelte'
  import { dockPins } from '../stores/dock.svelte'
  import { appLock } from '../stores/lock.svelte'
  import { notifications } from '../stores/notifications.svelte'
  import { onLink, takeLink } from '../api/deeplink'
  import { servers } from '../stores/servers.svelte'
  import { settings } from '../stores/settings.svelte'
  import { sudoForgetAfter } from '../api/sudo'
  import { sleep } from '../stores/sleep.svelte'
  import { toUserError } from '../api/errors'
  import { transferReveal } from '../api/transfer'
  import { t } from '../i18n'
  import { bindings } from '../keys/bindings.svelte'
  import { dispatchKey, registerGlobalCommands } from '../keys/handlers.svelte'
  import {
    describeTransfer,
    type Transfer,
    type TransferActions,
    transferNoticeId,
    transfers,
  } from '../stores/transfers.svelte'
  import {
    openAccess,
    openAccessLink,
    openAccessRevoke,
    openDisk,
    openFilesAt,
    openLogs,
    openPackagesUpdates,
    openServers,
    openTransfers,
  } from '../wm/intents.svelte'
  import Banners from './Banners.svelte'
  import { ui } from '../stores/ui.svelte'
  import Window from '../wm/Window.svelte'
  import { wm } from '../wm/windowManager.svelte'
  import Spotlight from '../spotlight/Spotlight.svelte'
  import QuickSwitch from './QuickSwitch.svelte'
  import DesktopIcons from './DesktopIcons.svelte'
  import { widgets } from '../stores/widgets.svelte'
  import { wallpaperImage } from '../stores/wallpaperImage.svelte'
  import Dock from './Dock.svelte'
  import { dockItems } from './dockItems'
  import Launchpad from './Launchpad.svelte'
  import Welcome from './Welcome.svelte'
  import MenuBar from './MenuBar.svelte'
  import ConnErrorDialog from './ConnErrorDialog.svelte'
  import HostKeyDialog from './HostKeyDialog.svelte'
  import ProxyConfirmDialog from './ProxyConfirmDialog.svelte'
  import SudoDialog from './SudoDialog.svelte'
  import Tour from './Tour.svelte'
  import UpdateDialog from './UpdateDialog.svelte'
  import { updates } from '../stores/updates.svelte'
  import SleepScreen from './SleepScreen.svelte'
  import { fadeOut } from '../motion'
  import { openApp, openNewWindow, windowSwitch } from './menuModel.svelte'
  import { switchWindow } from '../wm/switchWindow'
  import { takeUnchecked } from './serverChecks'
  import { caps } from '../stores/caps.svelte'
  import { rightsReason } from './rights'

  // The bar's height lives in tokens.css; windows start under it.
  const MENUBAR_H = parseFloat(
    getComputedStyle(document.documentElement).getPropertyValue('--menubar-h'),
  )
  const DOCK_BOTTOM = 4

  let innerWidth = $state(window.innerWidth)
  let innerHeight = $state(window.innerHeight)
  let dockHeight = $state(80)
  let dockWidth = $state(80)

  const serverID = $derived(servers.activeId)
  const focused = $derived(wm.focused(serverID))
  const serverName = $derived(servers.active?.name ?? serverID)

  $effect(() => {
    const full = { x: 0, y: MENUBAR_H, w: innerWidth, h: innerHeight - MENUBAR_H }
    // A hidden dock leaves the whole screen to windows, as on macOS; a shown
    // one keeps its edge, gap included.
    const pos = settings.dockPosition
    const side = settings.dockAutohide
      ? 0
      : (pos === 'left' || pos === 'right' ? dockWidth : dockHeight) + DOCK_BOTTOM + 6
    // The top Dock sits 8px under the menu bar rather than DOCK_BOTTOM from an edge.
    const top = pos === 'top' && side ? dockHeight + 8 + 6 : 0
    // Banners in the top right corner step clear of a Dock at the top or right.
    const root = document.documentElement.style
    root.setProperty('--dock-clear-top', `${pos === 'top' ? top : 0}px`)
    root.setProperty('--dock-clear-right', `${pos === 'right' ? side : 0}px`)
    wm.screen = full
    wm.area = {
      x: pos === 'left' ? side : 0,
      y: full.y + top,
      w: Math.max(320, full.w - (pos === 'left' || pos === 'right' ? side : 0)),
      h: Math.max(200, full.h - (pos === 'bottom' ? side : top)),
    }
    // Windows opened before this measurement — a cold start measures a moment
    // after the first window opens — take their saved size back here. untrack:
    // refit reads and writes window state, and this effect owns only the area.
    untrack(() => wm.refit())
  })

  function launch(app: AppDef): boolean {
    return wm.openOrFocus(app.id, serverID, { title: app.label, size: app.size })
  }

  const dockTiles = $derived([
    { id: 'launchpad' as const, label: t.launchpad.label },
    ...dockItems(
      availableOn(
        apps,
        servers.platformOf(serverID),
        servers.protocolOf(serverID),
        servers.kindOf(serverID),
      ),
      dockPins.idsOn(serverID),
      (id) => wm.isOpen(id, serverID),
    ),
  ])

  function launchTile(id: AppDef['id'] | 'launchpad'): boolean {
    if (id === 'launchpad') {
      ui.launchpad = !ui.launchpad
      return false
    }
    const app = getApp(id)
    // A click on the icon of the app in front hides it, as a second click
    // shows it again (toggleApp); the Launchpad and Spotlight only open.
    return app ? wm.toggleApp(app.id, serverID, { title: app.label, size: app.size }) : false
  }

  // Load saved servers and follow connection events for the app's lifetime.
  $effect(() => {
    let stop = () => {}
    let disposed = false
    void servers.init().then((off) => (disposed ? off() : (stop = off)))
    return () => {
      disposed = true
      stop()
    }
  })

  // davish:// links (internal/app/deeplink.go): the one Davish started with,
  // then each one the OS hands over while it runs. They wait for the
  // servers, since the Access app opens in a server's workspace.
  $effect(() => {
    if (!servers.ready) return
    const take = () =>
      void takeLink().then((url) => {
        if (url) openAccessLink(servers.activeId || (servers.list[0]?.id ?? ''), url)
      })
    take()
    return onLink(take)
  })

  // #281: when the setting says so, the overview is what opens first.
  let launchShown = false
  $effect(() => {
    if (launchShown || !servers.ready || servers.launchView === null) return
    launchShown = true
    if (servers.launchView === 'all' && servers.list.length > 0) {
      untrack(() => openServers(servers.activeId || (servers.list[0]?.id ?? '')))
    }
  })

  // Threshold alerts and other notify:new events, for the app's lifetime.
  $effect(() =>
    notifications.init(
      (id) => servers.list.find((s) => s.id === id)?.name ?? id,
      openLogs,
      openDisk,
      () => openAccess(servers.activeId),
      openAccessRevoke,
      openPackagesUpdates,
    ),
  )

  // Transfers outlive the Files window that started them: a download says
  // when it starts and how it ends, in one notification per job.
  $effect(() => {
    const actions: TransferActions = {
      showProgress: () => openTransfers(serverID),
      showCopy: (j) => openFilesAt(j.serverID, j.dst.slice(0, j.dst.lastIndexOf('/')) || '/'),
      nameOf: (id) => servers.list.find((s) => s.id === id)?.name ?? id,
      reveal: (j) =>
        void transferReveal(j.dst).catch((e: unknown) =>
          notifications.add({
            id: `reveal-${j.id}`,
            level: 'error',
            title: t.transfers.reveal,
            body: toUserError(e).message,
            serverID: j.serverID,
            at: Date.now(),
          }),
        ),
    }
    const notify = (j: Transfer) => {
      const n = describeTransfer(j, actions)
      if (n) notifications.add(n)
      else notifications.dismiss(transferNoticeId(j))
    }
    return transfers.init(notify, notify)
  })

  // Sync starts after the unlock, never at start: an unfinished davish.app
  // link says so, then the engine runs if this computer can sync. It loads
  // apart from the first bundle.
  let linkChecked = false
  $effect(() => {
    if (linkChecked || isDemo || appLock.state.locked) return
    linkChecked = true
    setTimeout(() => void import('./linkResume').then((m) => m.startSync()), 2000)
  })

  $effect(() => audit.init())
  $effect(() => updates.init())

  // Settings that reach outside the frontend's own components: the mono
  // font of every view, and the thresholds sysmon notifies at.
  $effect(() => {
    document.documentElement.style.setProperty('--font-mono', settings.monoFamily)
  })
  $effect(() => {
    if (!hasRuntime) return
    void monitorSetThresholds(settings.alertMem, settings.alertDisk, settings.alertHold)
  })

  // Nobody looks at Davish while it is hidden, minimized, locked or asleep:
  // metrics are then read every 30s instead of every 2s, enough for alerts.
  let hidden = $state(document.hidden)
  $effect(() => {
    if (!hasRuntime) return
    void monitorSetIdle(hidden || appLock.state.locked || sleep.active)
  })

  // TLS certificates nearing expiry notify once a server connects; checked
  // once per server for the app's lifetime (Go keeps what it notified).
  // While the app is locked Go refuses the checks; the unlock reruns this.
  const certsChecked = new Set<string>()
  $effect(() => {
    if (!hasRuntime) return
    for (const id of takeUnchecked(servers.list, certsChecked, appLock.state.locked)) {
      void nginxCheckCerts(id).catch(() => {})
      void packagesCheckSecurity(id).catch(() => {})
    }
  })

  // Each server reopens the windows it had (.claude/docs/ARCHITECTURE.md §5.1).
  wm.keepInLayout((appId) => getApp(appId)?.layout !== false)
  wm.allowMany((appId) => getApp(appId)?.multiWindow === true)
  wm.allowApp((appId, id) => {
    const app = getApp(appId)
    const kind = servers.kindOf(id)
    if (!isAvailable(app, servers.platformOf(id), servers.protocolOf(id), kind)) {
      // A WSL distribution has no sshd: say which apps need one, where the
      // click is, instead of a window that fails on its first call.
      if (kind === 'wsl') {
        notifications.add({
          id: `wsl-${appId}-${id}`,
          level: 'info',
          title: app?.label ?? appId,
          body: t.launchpad.unavailableWSL,
          serverID: id,
          at: Date.now(),
        })
      }
      return false
    }
    // What the login account may not do at all (ADR 0057, step 5b): say why.
    const why = rightsReason(
      appId,
      caps.of(id, servers.list.find((s) => s.id === id)?.state === 'connected'),
    )
    if (!why) return true
    notifications.add({
      id: `rights-${appId}-${id}`,
      level: 'info',
      title: getApp(appId)?.label ?? appId,
      body: why,
      serverID: id,
      at: Date.now(),
    })
    return false
  })
  function openOptions(appId: string) {
    const app = getApp(appId)
    return app && { title: app.label, size: app.size }
  }

  /**
   * A workspace showing for the first time this session comes back as it
   * was left; one never seen before opens a terminal (and, in the browser
   * preview, Files, like the mockup).
   */
  function showWorkspace(id: string) {
    // Remote Desktop is the system client, not a Davish workspace.
    if (servers.rdp(id)) return
    const allowed = (appId: string) =>
      isAvailable(getApp(appId), servers.platformOf(id), servers.protocolOf(id), servers.kindOf(id))
    if (wm.hasLayout(id)) {
      wm.restoreLayout(id, (appId) => (allowed(appId) ? openOptions(appId) : undefined))
      // A layout of only shell apps leaves an SFTP-only server with nothing
      // open. Files is where that server starts.
      if (servers.sftpOnly(id) && wm.visible(id).length === 0) openFiles(id)
      // A WSL distribution has no terminal, and a layout of only those
      // leaves it empty: Services is where it starts.
      if (servers.wsl(id) && wm.visible(id).length === 0) openFirst(id, 'services')
      return
    }
    if (wm.visible(id).length > 0) return
    if (servers.sftpOnly(id)) {
      openFiles(id)
      return
    }
    if (servers.wsl(id)) {
      // There is no terminal on a WSL distribution (wsl.exe has no PTY for
      // Davish), so the workspace opens on what runs there instead.
      openFirst(id, 'services')
      return
    }
    const start = hasRuntime
      ? ([['terminal', { x: 120, y: 120 }]] as const)
      : ([
          ['terminal', { x: 120, y: 120 }],
          ['files', { x: 790, y: 200 }],
        ] as const)
    for (const [appId, at] of start) {
      const app = getApp(appId)
      if (app) wm.open(app.id, id, { title: app.label, size: app.size, at })
    }
  }

  function openFiles(id: string) {
    openFirst(id, 'files')
  }

  /** Opens appId at the top-left of the workspace, as Files does on an SFTP-only server. */
  function openFirst(id: string, appId: AppDef['id']) {
    const app = getApp(appId)
    if (app) wm.open(app.id, id, { title: app.label, size: app.size, at: { x: 120, y: 120 } })
  }

  // Once servers are known, and on every switch (including to a server just
  // added): with no server yet, the welcome page asks for one.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
  const shown = new Set<string>()
  $effect(() => {
    const id = servers.activeId
    if (!servers.ready || !id || !servers.list.some((s) => s.id === id) || shown.has(id)) return
    shown.add(id)
    untrack(() => showWorkspace(id))
  })

  // Go forgets an unused sudo password after the minutes chosen in
  // Settings (ADR 0018); it starts at 15 until told.
  $effect(() => void sudoForgetAfter(settings.sudoForgetAfter).catch(() => {}))

  // Locks after settings.lockAfter idle minutes. Activity is any key or
  // pointer use; checked every 15s, which is precise enough for minutes.
  let lastActive = Date.now()
  const markActive = () => (lastActive = Date.now())
  $effect(() => {
    const timer = setInterval(() => {
      const after = settings.lockAfter
      if (!appLock.state.enabled || appLock.state.locked || after === 0) {
        lastActive = Date.now()
        return
      }
      if (Date.now() - lastActive > after * 60_000) appLock.lock()
    }, 15_000)
    return () => clearInterval(timer)
  })

  // Every icon-only button gets its accessible name as a tooltip, so none
  // is left unexplained; buttons with their own title, or their own
  // tooltip like the Dock's label, keep it.
  function tooltip(e: PointerEvent) {
    const b =
      e.target instanceof Element
        ? e.target.closest('button[aria-label]:not([title]):not([data-own-tooltip])')
        : null
    const label = b?.getAttribute('aria-label')
    if (b && label && !b.textContent?.trim()) b.setAttribute('title', label)
  }

  // Help loads the first time it opens, then stays: Dialog closes its native
  // dialog itself, which hands the focus back to where it was.
  let helpLoaded = $state(false)
  $effect(() => {
    if (ui.help) helpLoaded = true
  })

  // Every shortcut runs a command (lib/keys): the focused app's, a menu
  // item's, or one of these. keybindings.json is read again each time Davish
  // comes back to the front, so a hand edit applies on return.
  void bindings.load()
  windowSwitch.step = switchWindow
  onDestroy(
    registerGlobalCommands(
      Object.fromEntries(
        Array.from({ length: 9 }, (_, i) => [
          `servers.select${i + 1}`,
          () => servers.selectIndex(i),
        ]),
      ),
    ),
  )
</script>

<svelte:window
  bind:innerWidth
  bind:innerHeight
  onkeydown={dispatchKey}
  onfocus={() => void bindings.load()}
  onkeydowncapture={markActive}
  onpointerdowncapture={markActive}
  onpointermove={markActive}
  onpointerover={tooltip}
/>
<svelte:document onvisibilitychange={() => (hidden = document.hidden)} />

<div class="desktop">
  {#if wallpaperImage.has && settings.knobs.wallpaperImage}
    <!-- Under everything; the glass above blurs it like the blobs. -->
    <img class="picture" src={wallpaperImage.url} alt="" draggable="false" decoding="async" />
    {#if settings.wallpaperDim > 0}
      <div class="picture-dim" style:opacity={settings.wallpaperDim / 100}></div>
    {/if}
  {/if}
  <MenuBar />
  <Spotlight open={ui.spotlight} onclose={() => (ui.spotlight = false)} />
  <QuickSwitch open={ui.serverSwitch} onclose={() => (ui.serverSwitch = false)} />
  <Launchpad
    open={ui.launchpad}
    {serverID}
    {serverName}
    platform={servers.platformOf(serverID)}
    protocol={servers.protocolOf(serverID)}
    onclose={() => (ui.launchpad = false)}
    onlaunch={launch}
  />

  <!-- Loaded once turned on: most people never use it, and it is not on the first screen. -->
  {#if settings.serverRail}
    {#await import('./ServerRail.svelte') then rail}<rail.default />{/await}
  {/if}

  {#if servers.ready && servers.list.length > 0}
    <DesktopIcons />
  {/if}
  <!-- Before the first server, the layer shows this computer's Monitor (ADR 0037). -->
  {#if servers.ready && settings.knobs.widgets && (servers.list.length === 0 || widgets.of(serverID).length > 0)}
    <!-- Loaded once the desktop has a widget, so it is not in the first bundle. -->
    {#await import('./WidgetLayer.svelte') then m}
      <m.default onopen={(id) => openApp(id)} />
    {/await}
  {/if}

  {#if wm.snapPreview}
    {@const p = wm.snapPreview}
    <div
      class="snap-preview"
      out:fadeOut
      style:transform="translate({p.x}px, {p.y}px)"
      style:width="{p.w}px"
      style:height="{p.h}px"
    ></div>
  {/if}

  {#if wm.dragOutline}
    {@const o = wm.dragOutline}
    <div
      class="drag-outline"
      class:filled={settings.outlineFill}
      style:transform="translate({o.x}px, {o.y}px)"
      style:width="{o.w}px"
      style:height="{o.h}px"
    ></div>
  {/if}

  {#each wm.windows as win (win.id)}
    {@const app = getApp(win.appId)}
    {#if app}
      <!-- Other workspaces stay mounted so their state survives switching. -->
      <div class="workspace" class:hidden={win.serverID !== serverID}>
        <Window {win} theme={app.theme} focused={focused?.id === win.id}>
          {#await loadApp(app) then AppView}
            <AppView {win} />
          {/await}
        </Window>
      </div>
    {/if}
  {/each}

  {#if servers.ready && servers.list.length === 0}
    <Welcome onadd={() => ui.addServer()} onimport={() => (ui.importDialog = true)} />
  {:else}
    <Dock
      apps={dockTiles}
      {serverID}
      {serverName}
      isOpen={(id) => wm.isOpen(id, serverID)}
      onlaunch={launchTile}
      onclose={(id) =>
        wm
          .visible(serverID)
          .filter((w) => w.appId === id)
          .forEach((w) => wm.close(w.id))}
      canNew={(id) => wm.many(id)}
      onnew={(id) => openNewWindow(id, serverID)}
      bind:height={dockHeight}
      bind:width={dockWidth}
    />
  {/if}

  <Banners />
  <!-- Its check runs after start-up, so it loads apart from the first bundle. -->
  {#await import('./PerfBanner.svelte') then m}<m.default />{/await}
  {#if ui.serverDialog}
    <!-- Loaded on first use, with the suggestion field it brings (#389). -->
    {#await import('./ServerDialog.svelte') then m}<m.default />{/await}
  {/if}
  {#if ui.importDialog}
    <!-- Loaded on first use; it is not needed to start. -->
    {#await import('./ImportDialog.svelte') then m}<m.default />{/await}
  {/if}
  {#if ui.portableDialog}
    <!-- Loaded on first use; it is not needed to start. -->
    {#await import('./PortableDialog.svelte') then m}<m.default />{/await}
  {/if}
  {#if ui.help || helpLoaded}
    {#await import('./HelpDialog.svelte') then m}<m.default />{/await}
  {/if}
  <Tour />
  <UpdateDialog />
  {#if isDemo}
    <div class="demo glass glass-strong" role="status">
      <span>{t.demo.banner}</span>
      <button type="button" class="btn" onclick={exitDemo}>{t.demo.exit}</button>
    </div>
  {/if}
  <HostKeyDialog />
  {#if servers.loginCheck}
    {#await import('./LoginCheckDialog.svelte') then m}<m.default />{/await}
  {/if}
  <ProxyConfirmDialog />
  <ConnErrorDialog />
  <SudoDialog />
  <SleepScreen />
</div>

<style>
  .desktop {
    position: fixed;
    inset: 0;
    /* clip, not hidden: focusing something in a window that hangs off
       screen must not scroll the whole desktop sideways. */
    overflow: clip;
    background-color: var(--wallpaper-base);
    /* The dark theme dims each blob toward the base (--wallpaper-mix). */
    background-image:
      radial-gradient(
        circle at 18% 22%,
        color-mix(in srgb, var(--wallpaper-accent) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 38%
      ),
      radial-gradient(
        circle at 82% 30%,
        color-mix(in srgb, var(--wallpaper-pink) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 34%
      ),
      radial-gradient(
        circle at 60% 88%,
        color-mix(in srgb, var(--wallpaper-teal) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 40%
      ),
      radial-gradient(
        circle at 30% 80%,
        color-mix(in srgb, var(--wallpaper-gold) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 30%
      );
  }

  /* A chosen picture replaces the blobs; the base color shows while it decodes. */
  :global(:root[data-perf-wallpaper='image']) .desktop {
    background-image: none;
  }

  .picture,
  .picture-dim {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
    user-select: none;
  }

  .picture {
    object-fit: cover;
  }

  .picture-dim {
    background: #000;
  }

  /* Light preset: one solid color, still the swatch mixed into the base. */
  :global(:root[data-perf-wallpaper='flat']) .desktop {
    background-image: none;
    background-color: var(--wallpaper-flat, var(--wallpaper-base));
  }

  .workspace.hidden {
    display: none;
  }

  /* The outline of a window being dragged in the outline mode. It moves instead of the window, so
     it is plain: no blur, no shadow, a border and at most a light tint. Its own layer (will-change)
     and contained, so moving it only re-composites it instead of repainting what it passes over. */
  .drag-outline {
    position: absolute;
    top: 0;
    left: 0;
    z-index: 900;
    box-sizing: border-box;
    border-radius: var(--window-radius);
    border: 2px solid var(--accent);
    pointer-events: none;
    will-change: transform;
    contain: strict;
  }

  .drag-outline.filled {
    background: color-mix(in srgb, var(--accent) 12%, transparent);
  }

  .snap-preview {
    position: absolute;
    top: 0;
    left: 0;
    z-index: 800;
    border-radius: var(--window-radius);
    background: var(--snap-preview);
    border: 1px solid var(--snap-preview-border);
    pointer-events: none;
    transition:
      transform var(--dur) var(--ease-out),
      width var(--dur) var(--ease-out),
      height var(--dur) var(--ease-out);
    animation: appear var(--dur) var(--ease-out);
  }

  @keyframes appear {
    from {
      opacity: 0;
      scale: 0.97;
    }
  }

  .demo {
    position: fixed;
    top: calc(var(--menubar-h) + 8px + var(--dock-clear-top, 0px));
    left: 50%;
    translate: -50% 0;
    z-index: 900;
    display: flex;
    align-items: center;
    gap: 12px;
    width: max-content;
    max-width: calc(100vw - 24px);
    padding: 6px 8px 6px 14px;
    border-radius: 12px;
    font-size: var(--text-sm);
  }

  .demo .btn {
    flex-shrink: 0;
    white-space: nowrap;
  }
</style>
