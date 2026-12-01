<script lang="ts">
  // Shows a server's pictures, opened from Files; ← and → go through the
  // other pictures in the same folder. Go streams each one over SFTP at a
  // URL that names that one file (internal/media). Go forgets every URL
  // on lock and a server's URLs on disconnect: the window asks for a new
  // one when the server is back, or when the picture fails to load once.
  import { untrack } from 'svelte'

  import { filesList } from '../../lib/api/files'
  import { mediaRelease, mediaURL } from '../../lib/api/media'
  import { t } from '../../lib/i18n'
  import { servers } from '../../lib/stores/servers.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { viewerRequests } from '../../lib/wm/intents.svelte'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import { wm } from '../../lib/wm/windowManager.svelte'
  import type { AppProps } from '../types'
  import { pictureSiblings, stepIn } from './nav'
  import { Picture } from './picture.svelte'

  let { win }: AppProps = $props()

  const pic = new Picture({
    url: (path) => mediaURL(win.serverID, path),
    release: (url) => void mediaRelease(url),
  })
  /** The pictures in the shown picture's folder, for ← and →. */
  let siblings = $state<string[]>([])

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')
  const name = $derived(pic.path ? pic.path.slice(pic.path.lastIndexOf('/') + 1) : '')
  const index = $derived(pic.path ? siblings.indexOf(pic.path) : -1)
  const canStep = $derived(siblings.length > 1 && index >= 0)

  const folder = (p: string) => p.slice(0, p.lastIndexOf('/')) || '/'

  async function loadSiblings(p: string) {
    let list: string[]
    try {
      list = pictureSiblings(await filesList(win.serverID, folder(p)))
    } catch {
      list = [p]
    }
    // Another folder may have been opened meanwhile.
    if (pic.path && folder(pic.path) === folder(p)) siblings = list
  }

  function open(p: string) {
    void pic.show(p)
    void loadSiblings(p)
  }

  function step(by: 1 | -1) {
    const next = pic.path ? stepIn(siblings, pic.path, by) : null
    if (next) void pic.show(next)
  }

  function onKey(e: KeyboardEvent) {
    if (wm.focused(win.serverID)?.id !== win.id) return
    const target = e.target as HTMLElement | null
    if (target?.closest('input, textarea, select, [contenteditable]')) return
    if (e.key === 'ArrowLeft') step(-1)
    else if (e.key === 'ArrowRight') step(1)
    else return
    e.preventDefault()
  }

  // Go forgets the server's URLs when it disconnects; ask again when it is back.
  let wasConnected = untrack(() => connected)
  if (!wasConnected) pic.disconnected()
  $effect(() => {
    const now = connected
    if (now === wasConnected) return
    wasConnected = now
    untrack(() => (now ? pic.reconnected() : pic.disconnected()))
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

  $effect(() => () => pic.dispose())
</script>

<svelte:window onkeydown={onKey} />

<TitleBar>
  <span class="title">{name || t.apps.viewer}</span>
  {#if canStep}
    <span class="count">{t.viewer.count(index + 1, siblings.length)}</span>
  {/if}
</TitleBar>

<div class="body">
  {#if !pic.path}
    <Empty icon="camera" title={t.viewer.emptyTitle} hint={t.viewer.emptyHint} />
  {:else if !connected}
    <Empty icon="warning" title={name} hint={t.viewer.disconnected} />
  {:else if pic.error}
    <Empty icon="warning" title={name} hint={pic.error} />
  {:else if pic.broken}
    <Empty icon="warning" title={name} hint={t.viewer.cannotShow(name)} />
  {:else if pic.url}
    {#key pic.url}
      <img src={pic.url} alt={name} onload={() => pic.loaded()} onerror={() => pic.failed()} />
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

  img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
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
