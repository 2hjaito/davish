<script lang="ts">
  // Shows a server's pictures, video and audio, opened from Files; ← and →
  // go through the others in the same folder. Go streams each one over SFTP
  // at a URL that names that one file (internal/media), in ranges of at most
  // 8 MB. Go forgets every URL on lock and a server's URLs on disconnect:
  // playback pauses at once on lock, and the window asks for a new URL on
  // unlock, when the server is back, or when the file fails to load once,
  // picking up at the same second.
  import { untrack } from 'svelte'

  import { onLockState } from '../../lib/api/events'
  import { hasRuntime } from '../../lib/api/runtime'
  import { filesList } from '../../lib/api/files'
  import { NO_DEMO_MEDIA, mediaRelease, mediaURL } from '../../lib/api/media'
  import { t } from '../../lib/i18n'
  import { isLinux } from '../../lib/shell/platform'
  import { servers } from '../../lib/stores/servers.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { viewerRequests } from './requests.svelte'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import { wm } from '../../lib/wm/windowManager.svelte'
  import type { AppProps } from '../types'
  import { mediaSiblings, stepIn } from './nav'
  import { Media } from './media.svelte'

  let { win }: AppProps = $props()

  const media = new Media({
    url: (path) => mediaURL(win.serverID, path),
    release: (url) => void mediaRelease(url),
    // WebKitGTK's player only streams http(s), blob and file URLs, so it
    // cannot read video or audio from wails:// whatever codecs are installed.
    plays: !isLinux,
  })
  /** The files ← and → go through in the shown file's folder. */
  let siblings = $state<string[]>([])
  /** The <video> or <audio> on screen, if any. */
  let player = $state<HTMLMediaElement | null>(null)
  let hasMetadata = false
  /**
   * The player's last second. A disconnect unmounts the player in the same
   * flush that tells the window, so its position is kept as it plays.
   */
  let lastTime = 0

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')
  const name = $derived(media.path ? media.path.slice(media.path.lastIndexOf('/') + 1) : '')
  const index = $derived(media.path ? siblings.indexOf(media.path) : -1)
  const canStep = $derived(siblings.length > 1 && index >= 0)

  const folder = (p: string) => p.slice(0, p.lastIndexOf('/')) || '/'

  async function loadSiblings(p: string) {
    let list: string[]
    try {
      list = mediaSiblings(await filesList(win.serverID, folder(p)))
    } catch {
      list = [p]
    }
    // Another folder may have been opened meanwhile.
    if (media.path && folder(media.path) === folder(p)) siblings = list
  }

  function open(p: string) {
    void media.show(p)
    void loadSiblings(p)
  }

  function step(by: 1 | -1) {
    const next = media.path ? stepIn(siblings, media.path, by) : null
    if (next) void media.show(next)
  }

  function onKey(e: KeyboardEvent) {
    if (wm.focused(win.serverID)?.id !== win.id) return
    const target = e.target as HTMLElement | null
    // A focused player seeks with ← and → and plays with Space itself; a
    // focused button clicks with Space.
    if (target?.closest('input, textarea, select, button, [contenteditable], video, audio')) return
    if (e.key === 'ArrowLeft') step(-1)
    else if (e.key === 'ArrowRight') step(1)
    else if (e.key === ' ' && player) {
      // play() rejects when a load or pause interrupts it; a real failure
      // reaches onerror, so the rejection itself says nothing new.
      if (player.paused) player.play().catch(() => {})
      else player.pause()
    } else return
    e.preventDefault()
  }

  function onMetadata() {
    hasMetadata = true
    media.loaded()
    if (player && media.resumeAt > 0) player.currentTime = media.resumeAt
    media.resumed()
  }

  function onPlayerError() {
    const el = player
    media.failed({
      code: el?.error?.code,
      at: el?.currentTime ?? 0,
      afterMetadata: hasMetadata,
      playing: el ? !el.paused : false,
    })
  }

  function onTime() {
    if (!player || !hasMetadata) return
    lastTime = player.currentTime
    media.progressed(lastTime)
  }

  // Every new element starts without metadata or a position.
  $effect(() => {
    void media.url
    hasMetadata = false
    lastTime = 0
  })

  // Go forgets the server's URLs when it disconnects; ask again when it is
  // back, paused where it was.
  let wasConnected = untrack(() => connected)
  if (!wasConnected) media.disconnected()
  $effect(() => {
    const now = connected
    if (now === wasConnected) return
    wasConnected = now
    untrack(() => (now ? media.reconnected() : media.disconnected(lastTime)))
  })

  // Go forgets every URL on lock: stop the sound at once, and come back
  // paused at the same second. Lock state events also carry retry timers,
  // so only a change of locked counts.
  // The browser preview has no Wails runtime, so no lock and no events.
  let wasLocked = false
  $effect(() => {
    if (!hasRuntime) return
    return onLockState((s) => {
      if (s.locked === wasLocked) return
      wasLocked = s.locked
      if (s.locked) {
        player?.pause()
        media.locked(player?.currentTime ?? 0)
      } else media.unlocked()
    })
  })

  // The picture asked for before this window existed, then any asked for later.
  const first = untrack(() => viewerRequests.take(win.serverID).at(-1))
  if (first) open(first.path)
  $effect(() => {
    if (!viewerRequests.list.some((r) => r.serverID === win.serverID)) return
    untrack(() => {
      const req = viewerRequests.take(win.serverID).at(-1)
      if (req) open(req.path)
    })
  })

  $effect(() => () => media.dispose())
</script>

<svelte:window onkeydown={onKey} />

<TitleBar>
  <span class="title">{name || t.apps.viewer}</span>
  {#if canStep}
    <span class="count">{t.viewer.count(index + 1, siblings.length)}</span>
  {/if}
</TitleBar>

<div class="body">
  {#if !media.path}
    <Empty icon="camera" title={t.viewer.emptyTitle} hint={t.viewer.emptyHint} />
  {:else if !connected}
    <Empty icon="warning" title={name} hint={t.viewer.disconnected} />
  {:else if media.noPlayback}
    <Empty icon="warning" title={name} hint={t.viewer.noPlaybackHere(name)} />
  {:else if media.url === NO_DEMO_MEDIA}
    <Empty icon="warning" title={name} hint={t.viewer.noDemoVideo} />
  {:else if media.error}
    <Empty icon="warning" title={name} hint={media.error} />
  {:else if media.unsupported}
    <Empty icon="warning" title={name} hint={t.viewer.cannotPlay(name)} />
  {:else if media.broken}
    <Empty
      icon="warning"
      title={name}
      hint={media.kind === 'picture' ? t.viewer.cannotShow(name) : t.viewer.cannotRead(name)}
    />
  {:else if media.url}
    {#key media.url}
      {#if media.kind === 'video'}
        <!-- A server's video has no caption track to give it. -->
        <!-- svelte-ignore a11y_media_has_caption -->
        <video
          bind:this={player}
          src={media.url}
          controls
          autoplay={media.autoplay}
          playsinline
          preload="metadata"
          onloadedmetadata={onMetadata}
          ontimeupdate={onTime}
          onerror={onPlayerError}
        ></video>
      {:else if media.kind === 'audio'}
        <div class="audio">
          <svg class="note" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M9 18V5l12-2v13" />
            <circle cx="6" cy="18" r="3" />
            <circle cx="18" cy="16" r="3" />
          </svg>
          <span class="audio-name">{name}</span>
          <audio
            bind:this={player}
            src={media.url}
            controls
            autoplay={media.autoplay}
            preload="metadata"
            onloadedmetadata={onMetadata}
            ontimeupdate={onTime}
            onerror={onPlayerError}
          ></audio>
        </div>
      {:else}
        <img
          src={media.url}
          alt={name}
          onload={() => media.loaded()}
          onerror={() => media.failed()}
        />
      {/if}
    {/key}
  {/if}

  {#if canStep}
    <button
      class="nav prev"
      aria-label={t.viewer.prev}
      title={t.viewer.prev}
      onclick={() => step(-1)}
    >
      <Icon name="chevronLeft" />
    </button>
    <button
      class="nav next"
      aria-label={t.viewer.next}
      title={t.viewer.next}
      onclick={() => step(1)}
    >
      <Icon name="chevronRight" />
    </button>
  {/if}
</div>

<style>
  .title {
    flex: 1;
    text-align: center;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .count {
    min-width: 52px;
    text-align: end;
    opacity: 0.7;
    font-variant-numeric: tabular-nums;
  }

  .body {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    background: #111;
    color: #ddd;
  }

  img,
  video {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }

  .audio {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 16px;
    width: min(480px, 90%);
  }

  .note {
    width: 64px;
    height: 64px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.5;
    stroke-linecap: round;
    stroke-linejoin: round;
    opacity: 0.6;
  }

  .audio-name {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
  }

  audio {
    width: 100%;
  }

  .nav {
    position: absolute;
    top: 50%;
    transform: translateY(-50%);
    width: 36px;
    height: 36px;
    border-radius: 50%;
    border: none;
    background: rgb(0 0 0 / 0.45);
    color: #fff;
    display: grid;
    place-items: center;
    opacity: 0;
    transition: opacity 0.15s;
  }

  .body:hover .nav,
  .nav:focus-visible {
    opacity: 1;
  }

  /* Physical sides, like the ← and → keys, in right-to-left languages too. */
  .prev {
    left: 12px;
  }

  .next {
    right: 12px;
  }
</style>
