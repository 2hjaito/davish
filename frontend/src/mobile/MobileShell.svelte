<script lang="ts">
  import { untrack } from 'svelte'

  import { getApp, isAvailable, loadApp } from '../apps/registry'
  import type { AppId } from '../apps/types'
  import { hasRuntime, openURL } from '../lib/api/runtime'
  import { probeConnections } from '../lib/api/servers'
  import {
    installUpdate,
    onBack,
    onOpenApp,
    onOpenAlert,
    onLink,
    onNetworkChange,
    onShare,
    onShareFiles,
    onUpdateInstall,
    alertConfig,
    askNotify,
    setBarsDark,
    shareFile,
    toBackground,
    updateWidget,
  } from '../lib/api/mobile/system'
  import { railDot } from '../lib/servers/rail'
  import { retryOnNetwork } from '../lib/servers/retry'
  import { displayOrder } from '../lib/shell/groups'
  import { statView } from '../lib/shell/menuStats'
  import { metrics } from '../lib/stores/metrics.svelte'
  import { widgetRows } from './widgetFeed'
  import { remember, SEEN_KEY, type SeenMap } from './lastSeen'
  import { load, save } from '../lib/stores/persist'
  import { watch } from './watch.svelte'
  import { toUserError } from '../lib/api/errors'
  import { lang, t } from '../lib/i18n'
  import { guideURL } from './guide'
  import Icon from '../lib/ui/Icon.svelte'
  import {
    describeTransfer,
    type Transfer,
    type TransferActions,
    transferNoticeId,
    transfers,
  } from '../lib/stores/transfers.svelte'
  import { monitorSetIdle, monitorSetThresholds } from '../lib/api/monitor'
  import { sudoForgetAfter } from '../lib/api/sudo'
  import Banners from '../lib/shell/Banners.svelte'
  import ConnErrorDialog from '../lib/shell/ConnErrorDialog.svelte'
  import HostKeyDialog from '../lib/shell/HostKeyDialog.svelte'
  import ProxyConfirmDialog from '../lib/shell/ProxyConfirmDialog.svelte'
  import SudoDialog from '../lib/shell/SudoDialog.svelte'
  import Welcome from '../lib/shell/Welcome.svelte'
  import { audit } from '../lib/stores/audit.svelte'
  import { appLock } from '../lib/stores/lock.svelte'
  import { notifications } from '../lib/stores/notifications.svelte'
  import { servers } from '../lib/stores/servers.svelte'
  import { resolveTheme, settings } from '../lib/stores/settings.svelte'
  import { wallpaperImage } from '../lib/stores/wallpaperImage.svelte'
  import { MediaQuery } from 'svelte/reactivity'
  import { ui } from '../lib/stores/ui.svelte'
  import {
    openAccess,
    openAccessLink,
    openAccessRevoke,
    openDisk,
    openFilesAt,
    openLogs,
    openTerminalAt,
    uploadToFiles,
    openTransfers,
  } from '../lib/wm/intents.svelte'
  import { takeBack } from '../lib/ui/backStack'
  import { resolveCommand } from '../lib/keys/handlers.svelte'
  import { wm } from '../lib/wm/windowManager.svelte'
  import AppScreen from './AppScreen.svelte'
  import HomeScreen from './HomeScreen.svelte'
  import MobileDock from './MobileDock.svelte'
  import MobileHeader from './MobileHeader.svelte'
  import ServerDrawer from './ServerDrawer.svelte'
  import ServerHandle from './ServerHandle.svelte'
  import HoldTip from './HoldTip.svelte'
  import TerminalKeys from './TerminalKeys.svelte'
  import UpdateDialog from '../lib/shell/UpdateDialog.svelte'
  import { updates } from '../lib/stores/updates.svelte'

  // The phone app's screen (ADR 0050, M74 step 4): a home screen per server
  // and one app at a time over the whole screen. The apps are the desktop's,
  // in windows the window manager keeps as on the desktop, so what opens an
  // app there (a notification's "Show logs") opens it here too; only the
  // frontmost one of the server is drawn, and Home minimizes them all.

  // Shared parts that lay out differently on a phone (FilterShell) read this.
  document.documentElement.dataset.phone = 'true'

  let innerWidth = $state(window.innerWidth)
  let innerHeight = $state(window.innerHeight)
  // A tablet, or a phone on its side: lists keep their detail beside them,
  // as on the desktop, instead of one column (FilterShell, Settings, Files).
  $effect(() => {
    document.documentElement.toggleAttribute('data-wide', innerWidth >= 700)
  })
  let drawer = $state(false)
  let scanning = $state(false)
  // Asked for from Settings or the server drawer, not only the welcome
  // screen: a phone with servers can take more, and their keys (#706).
  $effect(() => {
    if (!ui.scanServers) return
    ui.scanServers = false
    scanning = true
  })

  const serverID = $derived(servers.activeId)
  const front = $derived(wm.focused(serverID))

  // Every app is as large as the screen.
  $effect(() => {
    const all = { x: 0, y: 0, w: innerWidth, h: innerHeight }
    wm.screen = all
    wm.area = all
  })

  wm.allowApp((appId, id) =>
    isAvailable(getApp(appId), servers.platformOf(id), servers.protocolOf(id)),
  )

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

  $effect(() =>
    notifications.init(
      (id) => servers.list.find((s) => s.id === id)?.name ?? id,
      openLogs,
      openDisk,
      () => openAccess(servers.activeId),
      openAccessRevoke,
    ),
  )
  $effect(() => audit.init())

  // A davish:// link opened in another app or the browser: Davish Access,
  // with what it carries filled in (lib/deeplink.svelte.ts).
  $effect(() => onLink((url) => void openAccessLink(serverID || servers.activeId, url)))

  // Text shared from another app (a command copied from a page) is typed
  // at a new Terminal tab's prompt and never run. It is not the user's own
  // typing, so it goes through the Terminal's check: a line with a control
  // character or a new line is refused, not typed.
  $effect(() =>
    onShare((text) => {
      if (serverID) openTerminalAt(serverID, undefined, text.trim())
    }),
  )

  // Transfers say when they start and how they end, as on the desktop. A
  // finished download is in Davish's own folder: its notification offers
  // it to the phone's share sheet, to save it to Files or open it elsewhere.
  $effect(() => {
    const actions: TransferActions = {
      showProgress: () => openTransfers(serverID),
      showCopy: (j) => openFilesAt(j.serverID, j.dst.slice(0, j.dst.lastIndexOf('/')) || '/'),
      nameOf: (id) => servers.list.find((s) => s.id === id)?.name ?? id,
      reveal: (j) =>
        void shareFile(j.dst).catch((e: unknown) =>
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

  // Files shared from another app go to the server on screen through
  // Files, which waits for the folder before it uploads them.
  $effect(() =>
    onShareFiles((paths) => {
      if (serverID) uploadToFiles(serverID, paths)
    }),
  )

  // The launcher's long-press shortcut opens the Terminal of the server on
  // screen; only the apps it names are opened.
  $effect(() =>
    onOpenApp((app) => {
      if (app === 'terminal') open('terminal')
    }),
  )

  // A tapped alert notification opens its server, then what the alert
  // points at (a service's log, the disk), as its banner's button does.
  // The alert itself may reach the webview a moment after the tap, when
  // the phone wakes it: it is looked for for a few seconds.
  $effect(() =>
    onOpenAlert((id, server) => {
      if (servers.list.some((s) => s.id === server)) servers.select(server)
      let tries = 0
      const look = () => {
        const n = notifications.list.find((x) => x.id === id)
        if (n) {
          notifications.hideBanner(id)
          n.action?.run()
        } else if (++tries < 20) setTimeout(look, 250)
      }
      look()
    }),
  )

  // The Android home-screen widget gets the servers' last state: on each
  // change, at most every 30 seconds (readings tick every few).
  const rows = $derived(
    widgetRows(
      displayOrder(servers.list),
      (id) => {
        const s = servers.list.find((x) => x.id === id)
        return s ? railDot(s, '', new Set()).tone : 'idle'
      },
      (id) => {
        const sample = metrics.latest(id)
        return sample
          ? (['cpu', 'mem', 'disk'] as const).flatMap((k) => statView(k, sample) ?? [])
          : []
      },
    ),
  )
  const widgetJSON = $derived(JSON.stringify(rows))
  let widgetSent = 0
  let widgetTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => {
    // With the app lock on, the home screen shows no server at all.
    const json = appLock.state.enabled ? '[]' : widgetJSON
    if (!servers.ready) return
    const wait = Math.max(0, widgetSent + 30_000 - Date.now())
    clearTimeout(widgetTimer)
    widgetTimer = setTimeout(() => {
      widgetSent = Date.now()
      updateWidget(json)
    }, wait)
  })

  // The last readings of each server, for the home screen to show when a
  // server is not connected (lastSeen.ts). Written to storage at most
  // every 30 seconds, and when Davish goes to the background.
  let seen = $state<SeenMap>(load(SEEN_KEY, {}))
  let seenSaved = 0
  $effect(() => {
    // Before the list loads every server would look removed.
    if (!servers.ready) return
    const next = remember(
      untrack(() => seen),
      rows,
      Date.now(),
    )
    seen = next
    if (Date.now() - seenSaved < 30_000) return
    seenSaved = Date.now()
    save(SEEN_KEY, next)
  })
  $effect(() => {
    if (hidden)
      save(
        SEEN_KEY,
        untrack(() => seen),
      )
  })

  // The wallpaper picture chosen in Settings → Appearance, as the desktop
  // draws it behind everything.
  $effect(() => {
    if (servers.ready) void wallpaperImage.ensure()
  })
  const picture = $derived(wallpaperImage.has && settings.knobs.wallpaperImage)

  // The phone's own bars follow Davish's theme, not only the system's.
  const systemDark = new MediaQuery('prefers-color-scheme: dark')
  $effect(() => setBarsDark(resolveTheme(settings.theme, systemDark.current) === 'dark'))

  // Warnings and errors that arrive while Davish is in the background show
  // as the phone's own notifications. The webview sleeps there, so the
  // plugin does it from the core's alerts; it gets the words and the lock
  // state from here. The phone asks for the permission once, after the
  // first unlock.
  let askedNotify = false
  $effect(() => {
    if (!askedNotify && !appLock.state.locked && hasRuntime) {
      askedNotify = true
      askNotify()
    }
  })
  $effect(() =>
    alertConfig(t.mobile.alertLocked, appLock.state.enabled, watch.on, t.access.inboxNew),
  )

  // Sync with the davish.app account, as on the desktop: started after the
  // unlock, off unless turned on in Settings → Account (lib/shell/linkResume).
  // A phone has no window focus to pull on, so coming back from the
  // background asks for a pull instead.
  let syncStarted = false
  $effect(() => {
    if (syncStarted || appLock.state.locked || !hasRuntime) return
    syncStarted = true
    setTimeout(() => void import('../lib/shell/linkResume').then((m) => m.startSync()), 2000)
  })
  $effect(() => {
    if (!hidden && syncStarted && settings.syncBeta) {
      untrack(() => void import('../lib/api/sync').then((m) => m.syncWake().catch(() => {})))
    }
  })

  // Davish's own updates, as on the desktop: checked at start and every few
  // hours, installed from the same dialog. On Android, Restart hands the
  // verified APK to the system installer; iOS gets the release page.
  $effect(() => updates.init())
  $effect(() =>
    onUpdateInstall((path) => {
      installUpdate(path).catch((e: unknown) => {
        updates.error = String(e instanceof Error ? e.message : e)
        updates.dialog = true
      })
    }),
  )

  // Settings that reach into the core, as the desktop sends them: the
  // thresholds alerts fire at (Settings → Alerts) and how long an unused
  // sudo password is kept (Settings → Security).
  $effect(() => {
    if (!hasRuntime) return
    void monitorSetThresholds(settings.alertMem, settings.alertDisk, settings.alertHold)
  })
  $effect(() => {
    if (hasRuntime) void sudoForgetAfter(settings.sudoForgetAfter).catch(() => {})
  })

  // In the background or locked, metrics are read every 30s, enough for alerts.
  let hidden = $state(document.hidden)
  $effect(() => {
    if (hasRuntime) void monitorSetIdle(hidden || appLock.state.locked)
  })

  // The server on screen connects as soon as it is shown, as on the
  // desktop; a phone app starts on one, not on the welcome of a desktop.
  // Back from the background too: the phone may have dropped the connection
  // while Davish was behind (ADR 0050, "reconnects and says so"). And when
  // the network comes back; with none, trying only shows an error.
  let online = $state(navigator.onLine)
  $effect(() => {
    const id = serverID
    if (!hidden && online && servers.ready && id && servers.list.some((s) => s.id === id)) {
      untrack(() => void servers.ensureConnected(id))
    }
  })

  // A connection made over a network the phone has left, or one that sat
  // in the background, may be dead without knowing it: each is checked at
  // once when the network changes or Davish comes back to the front, and
  // the ones that do not answer reconnect now instead of after their
  // missed keepalives (internal/conn Probe).
  // A new network (or coming back to the front): open connections are
  // checked, and servers that failed for the network try again (#668)
  // instead of waiting for a restart.
  const probe = () => {
    if (!hasRuntime || !servers.ready) return
    void probeConnections().catch(() => {})
    for (const id of retryOnNetwork(servers.list)) void servers.reconnect(id).catch(() => {})
  }
  $effect(() => onNetworkChange(probe))
  $effect(() => {
    if (!hidden) untrack(probe)
  })

  // Locks after settings.lockAfter minutes without a touch, as the desktop
  // does; time spent behind the launcher counts, so coming back after that
  // long finds Davish locked. Checked on return too: the timer may not
  // run while the app is in the background.
  let lastActive = Date.now()
  const markActive = () => (lastActive = Date.now())
  function lockIfIdle() {
    const after = settings.lockAfter
    if (!appLock.state.enabled || appLock.state.locked || after === 0) markActive()
    else if (Date.now() - lastActive > after * 60_000) appLock.lock()
  }
  $effect(() => {
    const timer = setInterval(lockIfIdle, 15_000)
    return () => clearInterval(timer)
  })
  $effect(() => {
    if (!hidden) untrack(lockIfIdle)
  })

  function open(id: AppId) {
    const app = getApp(id)
    if (app && serverID) wm.reveal(app.id, serverID, { title: app.label, size: app.size })
  }

  // A server picked in the drawer while an app is open opens that app on
  // it, as switching server on the desktop keeps the app in front.
  function switchTo(id: string) {
    const app = front ? getApp(front.appId) : undefined
    if (app && isAvailable(app, servers.platformOf(id), servers.protocolOf(id)))
      wm.reveal(app.id, id, { title: app.label, size: app.size })
  }

  // The app library, and whether the app on screen came from it: Back
  // from that app goes to the library again, as it came.
  let library = $state(false)
  let fromLibrary = false

  function home() {
    for (const w of wm.visible(serverID)) if (!w.minimized) wm.minimize(w.id)
    if (fromLibrary) {
      fromLibrary = false
      library = true
    }
  }

  // A hardware keyboard (a tablet's, or one paired with a phone) gets the
  // apps' own shortcuts, as on the desktop. Of the desktop-wide ones only
  // those that mean something here: ⌘/Ctrl+1…9 picks a server, ⌘/Ctrl+M
  // goes home. The rest move or arrange windows a phone does not have.
  function onKey(e: KeyboardEvent) {
    markActive()
    const hit = resolveCommand(e)
    if (!hit) return
    const id = hit.command.id
    let run: (() => void) | null = null
    if (id === 'global.minimize') run = home
    else if (id.startsWith('servers.select')) {
      const n = Number(id.slice('servers.select'.length))
      run = () => servers.selectIndex(n - 1)
    } else if (hit.command.group !== 'global') run = hit.run
    if (!run) return
    e.preventDefault()
    run()
  }

  // Android's Back: an open dialog closes, the drawer closes, what the app on screen has open
  // closes (backStack.ts), an app goes back to the home screen,
  // and from the home screen the app goes behind the launcher, still
  // running, as Home would.
  $effect(() => onBack(() => back(true)))

  /** One step back; at the home screen Android's Back leaves the app. */
  function back(leave: boolean) {
    if (takeBack(true)) return
    if (drawer) drawer = false
    else if (takeBack()) return
    else if (front) home()
    else if (leave) toBackground()
  }

  // An iPhone has no Back button: a swipe in from the left edge does it, as
  // in its own apps (the webview's own edge swipe is off). Android's system
  // takes that swipe for its Back, which calls back() above.
  const isApple = /iPhone|iPad|iPod/.test(navigator.userAgent)
  let edge: { x: number; y: number } | null = null
  function edgeDown(e: PointerEvent) {
    edge = isApple && e.isPrimary && e.clientX < 20 ? { x: e.clientX, y: e.clientY } : null
  }
  function edgeUp(e: PointerEvent) {
    if (!edge) return
    const dx = e.clientX - edge.x
    const dy = e.clientY - edge.y
    edge = null
    if (dx > 70 && Math.abs(dy) < 60) back(false)
  }
</script>

<svelte:window
  onpointerdowncapture={edgeDown}
  onpointerupcapture={edgeUp}
  bind:innerWidth
  bind:innerHeight
  onpointerdown={markActive}
  onkeydown={onKey}
  ononline={() => (online = true)}
  onoffline={() => (online = false)}
/>
<svelte:document onvisibilitychange={() => (hidden = document.hidden)} />

<div class="phone" class:with-picture={picture}>
  {#if picture}
    <img class="picture" src={wallpaperImage.url} alt="" draggable="false" decoding="async" />
    {#if settings.wallpaperDim > 0}
      <div class="picture-dim" style:opacity={settings.wallpaperDim / 100}></div>
    {/if}
  {/if}
  {#if servers.ready && servers.list.length === 0}
    <Welcome onadd={() => ui.addServer()} onimport={() => (ui.importDialog = true)}>
      {#snippet more()}
        <!-- A new phone: take the servers from the computer (internal/handoff). -->
        <button class="scan btn btn-primary" onclick={() => (scanning = true)}>
          <Icon name="camera" size={15} />
          {t.mobile.scanTitle}
        </button>
        <button class="guide" onclick={() => openURL(guideURL(lang))}>{t.mobile.guide}</button>
      {/snippet}
    </Welcome>
  {:else if servers.ready}
    <MobileHeader {serverID} onservers={() => (drawer = true)} />
    <HomeScreen
      {serverID}
      seen={seen[serverID]}
      onopen={open}
      bind:library
      onopenfromlibrary={(id) => {
        fromLibrary = true
        open(id)
      }}
    />
    <MobileDock {serverID} onopen={open} />
  {/if}

  <!-- Every app stays mounted, as on the desktop, so a Terminal keeps its
       session while the home screen or another server is in front. -->
  {#each wm.windows as win (win.id)}
    {@const app = getApp(win.appId)}
    {#if app}
      <AppScreen
        {win}
        title={win.title}
        theme={app.theme}
        shown={win.serverID === serverID && front?.id === win.id}
        onhome={home}
      >
        {#await loadApp(app) then AppView}<AppView {win} />{/await}
        {#snippet footer()}
          {#if app.id === 'terminal'}<TerminalKeys />{/if}
        {/snippet}
      </AppScreen>
    {/if}
  {/each}

  {#if scanning}
    {#await import('./Scanner.svelte') then m}
      <m.default
        onresult={(d) => {
          scanning = false
          void import('./handoff').then((h) => h.importScanned(d))
        }}
        onclose={() => (scanning = false)}
      />
    {/await}
  {/if}

  <ServerHandle
    {serverID}
    inApp={front !== undefined && front !== null}
    onopen={() => (drawer = true)}
  />
  <HoldTip />
  <ServerDrawer open={drawer} onclose={() => (drawer = false)} onpicked={switchTo} />
  <UpdateDialog />
  <Banners />
  {#if ui.serverDialog}
    {#await import('../lib/shell/ServerDialog.svelte') then m}<m.default />{/await}
  {/if}
  {#if servers.loginCheck}
    {#await import('../lib/shell/LoginCheckDialog.svelte') then m}<m.default />{/await}
  {/if}
  {#if servers.loginPrompts.length > 0}
    {#await import('../lib/shell/LoginPromptDialog.svelte') then m}<m.default />{/await}
  {/if}
  <HostKeyDialog />
  <ProxyConfirmDialog />
  <ConnErrorDialog />
  <SudoDialog />
</div>

<style>
  /* The desktop's banners (top right, 340px) drop from the top across the
     screen, as a phone's notifications do. */
  .phone :global(.banners) {
    top: calc(var(--sat) + 10px);
    left: 50%;
    right: auto;
    width: min(440px, 100% - 20px);
    translate: -50% 0;
  }

  /* One at a time, the newest: a stack covered the whole screen. The bell
     keeps the others. */
  .phone :global(.banner:not(:first-child)) {
    display: none;
  }

  /* No hover on a touch screen: the close button is always there. */
  .phone :global(.banner .close) {
    opacity: 1;
    width: 26px;
    height: 26px;
  }

  /* On its side with the keyboard up: one line, title only. */
  @media (max-height: 300px) {
    .phone :global(.banner) {
      padding: 6px 12px;
    }

    .phone :global(.banner .body),
    .phone :global(.banner .action) {
      display: none;
    }

    .phone :global(.banner strong) {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }

  .phone {
    /* The system bars' room: Capacitor's SystemBars (insetsHandling css)
       sets --safe-area-inset-*, a browser knows env(). */
    --sat: var(--safe-area-inset-top, env(safe-area-inset-top, 0px));
    --sab: var(--safe-area-inset-bottom, env(safe-area-inset-bottom, 0px));

    position: fixed;
    inset: 0;
    overflow: clip;
    /* The desktop's wallpaper (Desktop.svelte), the blobs placed for a tall screen. */
    background-color: var(--wallpaper-base);
    background-image:
      radial-gradient(
        circle at 15% 12%,
        color-mix(in srgb, var(--wallpaper-accent) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 45%
      ),
      radial-gradient(
        circle at 90% 40%,
        color-mix(in srgb, var(--wallpaper-pink) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 40%
      ),
      radial-gradient(
        circle at 30% 85%,
        color-mix(in srgb, var(--wallpaper-teal) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 45%
      ),
      radial-gradient(
        circle at 80% 95%,
        color-mix(in srgb, var(--wallpaper-gold) var(--wallpaper-mix), var(--wallpaper-base)) 0,
        transparent 35%
      );
  }

  .scan {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 10px;
    padding: 8px 18px;
    font-size: var(--text-md);
  }

  .guide {
    border: 0;
    background: none;
    padding: 4px 8px;
    font-size: var(--text-sm);
    color: var(--accent);
  }

  /* A chosen picture replaces the blobs, under everything (Desktop.svelte). */
  .phone.with-picture {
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
</style>
