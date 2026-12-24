<script lang="ts">
  // The details pane beside the list, as in Finder and Explorer: what the
  // selected row is, from what the listing already holds. Its buttons open
  // the row or its right-click menu, so no action has a second way in.
  import { untrack } from 'svelte'
  import { type Entry, filesRead } from '../../lib/api/files'
  import { mediaKind, mediaRelease, mediaURL } from '../../lib/api/media'
  import { type Accounts, filesAccounts } from '../../lib/api/perm'
  import { hasRuntime } from '../../lib/api/runtime'
  import { formatBytes } from '../../lib/format'
  import { locale, t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { clampDetailsWidth, settings } from '../../lib/stores/settings.svelte'
  import {
    accountName,
    fullDate,
    kindOf,
    permText,
    PREVIEW_DELAY_MS,
    previewOf,
    textHead,
  } from './details'
  import type { SizeCell } from './folderSizes'
  import { baseName } from './listing'

  interface Props {
    serverID: string
    /** The folder on screen, described when nothing is selected. */
    folder: string
    /** How many rows the folder shows. */
    count: number
    /** The selected rows. */
    picked: Entry[]
    /** What several selected rows weigh, as the path bar says it. */
    pickedSize: string
    cell: (e: Entry) => SizeCell
    onopen: (e: Entry) => void
    onmenu: (e: Entry, x: number, y: number) => void
    oncopy: (path: string) => void
  }

  let { serverID, folder, count, picked, pickedSize, cell, onopen, onmenu, oncopy }: Props =
    $props()

  const one = $derived(picked.length === 1 ? picked[0] : null)

  // Names for uid and gid, read once per server from /etc/passwd and
  // /etc/group over SFTP; numbers until then, or for good if that fails.
  let accounts = $state.raw<Accounts | null>(null)
  let askedFor = ''
  $effect(() => {
    if (!hasRuntime || !one || askedFor === serverID) return
    askedFor = serverID
    const id = serverID
    filesAccounts(id).then(
      (a) => {
        if (id === serverID) accounts = a
      },
      () => {},
    )
  })

  // What the pane shows of the selected file, read a moment after it is
  // picked; a row passed through on the way down the list reads nothing.
  type Shown =
    | { kind: 'none' }
    | { kind: 'picture'; url: string }
    | { kind: 'text'; text: string }
    | { kind: 'note'; text: string }
  let shown = $state.raw<Shown>({ kind: 'none' })
  // A new listing brings new rows; only a different file is read again.
  const previewKey = $derived(one ? `${one.path}\0${one.size}\0${one.modTime}` : '')
  $effect(() => {
    if (!previewKey) {
      shown = { kind: 'none' }
      return
    }
    const e = untrack(() => one)
    const id = untrack(() => serverID)
    shown = { kind: 'none' }
    if (!e) return
    const what = previewOf(e, mediaKind(e.path))
    if (what === 'none') return
    if (what === 'tooLarge') {
      shown = { kind: 'note', text: t.files.details.tooLarge }
      return
    }
    // The browser preview has pictures, but no files to read.
    if (what === 'text' && !hasRuntime) return
    let live = true
    let url = ''
    const timer = setTimeout(async () => {
      try {
        if (what === 'picture') {
          url = await mediaURL(id, e.path)
          if (live) shown = { kind: 'picture', url }
          else void mediaRelease(url)
          return
        }
        const head = textHead((await filesRead(id, e.path)).data)
        if (!live) return
        shown =
          head === null
            ? { kind: 'note', text: t.files.details.binary }
            : { kind: 'text', text: head }
      } catch {
        if (live) shown = { kind: 'note', text: t.files.details.unreadable }
      }
    }, PREVIEW_DELAY_MS)
    return () => {
      live = false
      clearTimeout(timer)
      if (url) void mediaRelease(url)
    }
  })

  // Dragging the edge next to the list makes the pane wider or narrower; the
  // width is kept once the drag ends.
  let width = $state(settings.filesDetailsWidth)
  let pane = $state<HTMLElement>()
  function startResize(ev: PointerEvent) {
    if (ev.button !== 0) return
    ev.preventDefault()
    const grip = ev.currentTarget as HTMLElement
    grip.setPointerCapture(ev.pointerId)
    const startX = ev.clientX
    const startW = width
    // The pane sits on the right, or on the left in Arabic.
    const sign = pane && getComputedStyle(pane).direction === 'rtl' ? 1 : -1
    const move = (e: PointerEvent) =>
      (width = clampDetailsWidth(startW + sign * (e.clientX - startX)))
    const end = () => {
      grip.removeEventListener('pointermove', move)
      grip.removeEventListener('pointerup', end)
      grip.removeEventListener('pointercancel', end)
      settings.set('filesDetailsWidth', width)
    }
    grip.addEventListener('pointermove', move)
    grip.addEventListener('pointerup', end)
    grip.addEventListener('pointercancel', end)
  }
  function resizeKey(ev: KeyboardEvent) {
    const step = ev.key === 'ArrowLeft' ? 16 : ev.key === 'ArrowRight' ? -16 : 0
    if (!step || !pane) return
    ev.preventDefault()
    const rtl = getComputedStyle(pane).direction === 'rtl'
    width = clampDetailsWidth(width + (rtl ? -step : step))
    settings.set('filesDetailsWidth', width)
  }

  function sizeText(e: Entry): string {
    const c = cell(e)
    if (c.kind === 'pending') return '…'
    if (c.kind === 'none') return '--'
    return c.atLeast ? t.files.folderSize.atLeast(formatBytes(c.bytes)) : formatBytes(c.bytes)
  }

  function icon(e: Entry) {
    if (e.dir) return 'folder'
    return e.kind === 'link' ? 'link' : 'file'
  }

  function openMenu(ev: MouseEvent, e: Entry) {
    const r = (ev.currentTarget as HTMLElement).getBoundingClientRect()
    onmenu(e, r.left, r.bottom + 4)
  }
</script>

<aside class="details" aria-label={t.files.details.toggle} style:width="{width}px" bind:this={pane}>
  <!-- A focusable separator is a widget (ARIA); Svelte does not know it. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    class="grip"
    title={t.files.details.resize}
    role="separator"
    aria-orientation="vertical"
    aria-label={t.files.details.resize}
    aria-valuenow={width}
    tabindex="0"
    onpointerdown={startResize}
    onkeydown={resizeKey}
  ></div>
  {#if one}
    {@const p = permText(one)}
    <div class="head">
      <Icon name={icon(one)} size={44} strokeWidth={1.2} />
      <span class="name">{one.name}</span>
      <span class="sub">{t.files.details[kindOf(one)]}</span>
    </div>
    {#if shown.kind === 'picture'}
      <img class="picture" src={shown.url} alt={one.name} draggable="false" />
    {:else if shown.kind === 'text'}
      <pre class="text">{shown.text}</pre>
    {:else if shown.kind === 'note'}
      <p class="note">{shown.text}</p>
    {/if}
    <dl>
      <dt>{t.files.size}</dt>
      <dd>{sizeText(one)}</dd>
      <dt>{t.files.modified}</dt>
      <dd>{fullDate(one.modTime, locale)}</dd>
      {#if one.mode}
        <dt>{t.files.details.permissions}</dt>
        <dd class="mono">{p.symbolic} <span class="muted">{p.octal}</span></dd>
      {/if}
      <dt>{t.files.details.owner}</dt>
      <dd class="mono">
        {accountName(accounts?.users, one.uid)}:{accountName(accounts?.groups, one.gid)}
      </dd>
      {#if one.kind === 'link' && one.target}
        <dt>{t.files.details.target}</dt>
        <dd class="mono wrap">{one.target}</dd>
      {/if}
      <dt>{t.files.details.path}</dt>
      <dd class="mono wrap">{one.path}</dd>
    </dl>
    <div class="actions">
      <button type="button" class="btn btn-sm" onclick={() => onopen(one)}>{t.files.open}</button>
      <button
        type="button"
        class="btn btn-sm icon"
        aria-label={t.files.actions.copyPath}
        title={t.files.actions.copyPath}
        onclick={() => oncopy(one.path)}
      >
        <Icon name="copy" size={14} />
      </button>
      <button
        type="button"
        class="btn btn-sm icon"
        aria-label={t.files.details.more}
        title={t.files.details.more}
        onclick={(ev) => openMenu(ev, one)}
      >
        <Icon name="more" size={14} />
      </button>
    </div>
  {:else if picked.length > 1}
    <div class="head">
      <Icon name="files" size={44} strokeWidth={1.2} />
      <span class="name">{t.files.selectedCount(picked.length, pickedSize)}</span>
    </div>
  {:else}
    <div class="head">
      <Icon name="folder" size={44} strokeWidth={1.2} />
      <span class="name">{folder === '/' ? '/' : baseName(folder)}</span>
      <span class="sub">{t.files.count(count)}</span>
    </div>
    <dl>
      <dt>{t.files.details.path}</dt>
      <dd class="mono wrap">{folder}</dd>
    </dl>
    <div class="actions">
      <button
        type="button"
        class="btn btn-sm icon"
        aria-label={t.files.actions.copyPath}
        title={t.files.actions.copyPath}
        onclick={() => oncopy(folder)}
      >
        <Icon name="copy" size={14} />
      </button>
    </div>
  {/if}
</aside>

<style>
  .details {
    position: relative;
    flex-shrink: 0;
    overflow-y: auto;
    padding: 18px 14px;
    border-inline-start: 1px solid var(--divider-soft);
    display: flex;
    flex-direction: column;
    gap: 14px;
    font-size: var(--text-sm);
  }

  /* The edge next to the list, dragged to resize. */
  .grip {
    position: absolute;
    inset-block: 0;
    inset-inline-start: -3px;
    width: 6px;
    cursor: col-resize;
    z-index: 1;
  }

  .grip:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  .picture {
    display: block;
    max-width: 100%;
    max-height: 200px;
    margin: 0 auto;
    object-fit: contain;
    border-radius: 6px;
    background: var(--fill-soft);
  }

  .text {
    margin: 0;
    max-height: 240px;
    overflow: auto;
    padding: 8px;
    border-radius: 6px;
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: 10.5px;
    line-height: 1.45;
    white-space: pre;
    color: var(--fg-muted);
  }

  .note {
    margin: 0;
    text-align: center;
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .head {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    text-align: center;
    color: var(--fg-muted);
  }

  .name {
    color: var(--fg);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .sub {
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 6px 10px;
  }

  dt {
    color: var(--fg-subtle);
  }

  dd {
    margin: 0;
    min-width: 0;
    color: var(--fg);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  dd.wrap {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .mono {
    font-family: var(--font-mono);
    font-size: var(--text-xs);
  }

  .muted {
    color: var(--fg-subtle);
  }

  .actions {
    display: flex;
    gap: 6px;
    justify-content: center;
  }

  .actions .icon {
    display: grid;
    place-items: center;
    padding-inline: 6px;
  }
</style>
