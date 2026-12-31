<script lang="ts" module>
  export type DragPhase = 'start' | 'move' | 'end' | 'cancel'
</script>

<script lang="ts">
  import type { Entry } from '../../lib/api/files'
  import { formatBytes } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import type { SizeCell } from './folderSizes'
  import {
    formatModTime,
    scrollToRow,
    SORT_KEYS,
    type SortKey,
    type SortOrder,
    visibleRows,
  } from './listing'
  import { all, click, extend, type Mods, type Selection, single } from './selection'

  interface Props {
    entries: readonly Entry[]
    order: SortOrder
    /** What is selected; focus is the row the keyboard is on. */
    selection: Selection
    /** When the listing was fetched; dates read "today" relative to it. */
    now: Date
    /** What the Size column shows for a row. */
    cell: (entry: Entry) => SizeCell
    /** What the server said when it could not measure folders. */
    failure?: string
    onsort: (key: SortKey) => void
    onselect: (selection: Selection) => void
    onopen: (entry: Entry) => void
    /**
     * A row dragged out of place, for the drag menu. Positions are in
     * viewport pixels; start gives where the press began.
     */
    ondrag?: (entry: Entry, phase: DragPhase, x: number, y: number) => void
    /** The folder row a drag of several is over, highlighted as the drop. */
    dropPath?: string | null
    /** A row right-clicked, at screen coordinates. */
    onmenu?: (entry: Entry, x: number, y: number) => void
  }

  let {
    entries,
    order,
    selection,
    now,
    cell,
    failure = '',
    onsort,
    onselect,
    onopen,
    ondrag,
    onmenu,
    dropPath = null,
  }: Props = $props()

  // Must match .row's height in CSS; the virtual window is computed from it.
  // A finger needs a taller row than a pointer: 44px, Apple's and Material's
  // touch target, on a phone (the .row rule below matches it).
  const ROW_H = import.meta.env.MODE === 'mobile' ? 44 : 30

  let scroller = $state<HTMLDivElement>()
  let scrollTop = $state(0)
  let viewport = $state(0)

  const win = $derived(visibleRows(scrollTop, viewport, ROW_H, entries.length))
  const rows = $derived(entries.slice(win.start, win.end))
  const selected = $derived(selection.focus)
  const selectedIndex = $derived(entries.findIndex((e) => e.path === selected))
  const paths = $derived(entries.map((e) => e.path))
  const listId = $props.id()

  const labels: Record<SortKey, string> = {
    name: t.files.name,
    size: t.files.size,
    modified: t.files.modified,
  }

  /** Where the list is scrolled, for the caller to come back to later. */
  export function getScroll(): number {
    return scroller?.scrollTop ?? 0
  }

  /**
   * Scrolls to top (or keeps the position when null), then brings path into
   * view if it is listed. Call after the entries are rendered.
   */
  export function restore(top: number | null, path: string | null) {
    if (!scroller) return
    if (top !== null) scroller.scrollTop = top
    scrollTop = scroller.scrollTop
    const i = path === null ? -1 : entries.findIndex((e) => e.path === path)
    if (i >= 0) reveal(i)
  }

  function reveal(index: number) {
    if (!scroller) return
    const top = scrollToRow(index, scroller.scrollTop, scroller.clientHeight, ROW_H)
    if (top !== null) scroller.scrollTop = top
  }

  /** Moves the keyboard to row index; with Shift the range follows it. */
  function move(index: number, grow = false) {
    const e = entries[Math.max(0, Math.min(entries.length - 1, index))]
    if (!e) return
    onselect(grow ? extend(selection, paths, e.path) : single(e.path))
    reveal(entries.indexOf(e))
  }

  // Keys go to the scroller, never to a row: rows scrolled out of the
  // window are removed, and focus would fall to the page with them.
  // A press becomes a drag only after it moves this far, so clicks and
  // double clicks keep working.
  const DRAG_START = 12

  let press: { entry: Entry; x: number; y: number; pointer: number } | null = null
  let dragging = false
  // The click that ends a drag must not also select a row.
  let swallowClick = false

  // A phone drags to scroll, so its radial menu opens on a touch and hold
  // instead: then the finger picks an action and lets go on it, as a drag
  // does on the desktop; let go without moving and the full menu opens.
  const isPhone = import.meta.env.MODE === 'mobile'
  const HOLD_MS = 450
  let holdTimer: ReturnType<typeof setTimeout> | undefined
  let holdMoved = false

  function onRowPointerDown(ev: PointerEvent, e: Entry) {
    if (!ondrag || ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return
    press = { entry: e, x: ev.clientX, y: ev.clientY, pointer: ev.pointerId }
    if (isPhone) {
      clearTimeout(holdTimer)
      holdTimer = setTimeout(beginHold, HOLD_MS)
    }
  }

  function beginHold() {
    if (!press || !ondrag) return
    dragging = true
    holdMoved = false
    scroller?.setPointerCapture(press.pointer)
    select(press.entry.path, { range: false, toggle: false })
    ondrag(press.entry, 'start', press.x, press.y)
    // Written out so the desktop build drops it, chunk and all.
    if (import.meta.env.MODE === 'mobile')
      void import('../../lib/api/mobile/system').then((m) => m.haptic())
  }

  // While the radial menu is up the finger picks, it does not scroll.
  function noScroll(ev: TouchEvent) {
    if (dragging) ev.preventDefault()
  }
  $effect(() => {
    if (!isPhone || !scroller) return
    const el = scroller
    el.addEventListener('touchmove', noScroll, { passive: false })
    return () => el.removeEventListener('touchmove', noScroll)
  })

  function onpointermove(ev: PointerEvent) {
    if (!press || !ondrag || ev.pointerId !== press.pointer) return
    if (isPhone) {
      const moved = Math.hypot(ev.clientX - press.x, ev.clientY - press.y) >= DRAG_START
      if (!dragging) {
        // Moving before the hold is a scroll.
        if (moved) {
          clearTimeout(holdTimer)
          press = null
        }
        return
      }
      if (moved) holdMoved = true
      ondrag(press.entry, 'move', ev.clientX, ev.clientY)
      return
    }
    if (!dragging) {
      if (Math.hypot(ev.clientX - press.x, ev.clientY - press.y) < DRAG_START) return
      dragging = true
      // Keep receiving moves wherever the pointer goes, rows included.
      scroller?.setPointerCapture(ev.pointerId)
      // Dragging one of several selected rows takes them all along.
      const inMany = selection.paths.size > 1 && selection.paths.has(press.entry.path)
      if (!inMany) select(press.entry.path, { range: false, toggle: false })
      ondrag(press.entry, 'start', press.x, press.y)
    }
    ondrag(press.entry, 'move', ev.clientX, ev.clientY)
  }

  function endDrag(ev: PointerEvent, phase: 'end' | 'cancel') {
    clearTimeout(holdTimer)
    if (isPhone && press && dragging && ondrag && !holdMoved) {
      // A hold let go where it started: the full menu, as a right click.
      const entry = press.entry
      ondrag(entry, 'cancel', press.x, press.y)
      onmenu?.(entry, press.x, press.y)
      swallowClick = true
      setTimeout(() => (swallowClick = false))
      press = null
      dragging = false
      return
    }
    if (press && dragging && ondrag) {
      ondrag(press.entry, phase, ev.clientX, ev.clientY)
      // The click follows pointerup in the same task, if it comes at all.
      swallowClick = phase === 'end'
      setTimeout(() => (swallowClick = false))
    }
    press = null
    dragging = false
  }

  function onWindowKeydown(ev: KeyboardEvent) {
    if (ev.key !== 'Escape' || !dragging || !press || !ondrag) return
    ev.preventDefault()
    ondrag(press.entry, 'cancel', press.x, press.y)
    press = null
    dragging = false
  }

  function onRowClick(path: string, mods: Mods) {
    if (swallowClick) {
      swallowClick = false
      return
    }
    select(path, mods)
  }

  function select(path: string, mods: Mods) {
    scroller?.focus({ preventScroll: true })
    onselect(click(selection, paths, path, mods))
  }

  function onkeydown(ev: KeyboardEvent) {
    // Ctrl+A, or Cmd+A on macOS: every row shown, none a filter hides.
    if ((ev.metaKey || ev.ctrlKey) && !ev.altKey && !ev.shiftKey && ev.key.toLowerCase() === 'a') {
      ev.preventDefault()
      onselect(all(paths))
      return
    }
    const page = Math.max(1, Math.floor(viewport / ROW_H) - 1)
    const g = ev.shiftKey
    const keys: Record<string, () => void> = {
      ArrowDown: () => move(selectedIndex + 1, g),
      ArrowUp: () => move(selectedIndex < 0 ? 0 : selectedIndex - 1, g),
      PageDown: () => move(selectedIndex + page, g),
      PageUp: () => move(selectedIndex - page, g),
      Home: () => move(0, g),
      End: () => move(entries.length - 1, g),
      Enter: () => {
        const e = entries[selectedIndex]
        if (e) onopen(e)
      },
    }
    const action = ev.metaKey || ev.ctrlKey || ev.altKey ? undefined : keys[ev.key]
    if (!action) return
    ev.preventDefault()
    action()
  }

  function ariaSort(key: SortKey) {
    if (order.key !== key) return 'none'
    return order.desc ? 'descending' : 'ascending'
  }

  /** Why a size reads as it does; nothing for a plain one. */
  function sizeTitle(c: SizeCell): string | undefined {
    if (c.kind === 'pending') return t.files.folderSize.measuring
    if (c.kind === 'bytes') return c.atLeast ? t.files.folderSize.atLeastHint : undefined
    if (c.why === null) return undefined
    if (c.why === 'sftpOnly') return t.files.sftpOnlyNeedsShell
    if (c.why === 'failed') return t.files.folderSize.failed(failure)
    return t.files.folderSize[c.why]
  }

  function icon(e: Entry) {
    if (e.dir) return 'folder'
    return e.kind === 'link' ? 'link' : 'file'
  }
</script>

<svelte:window onkeydown={onWindowKeydown} />

<div class="table">
  <div class="row head" role="row">
    {#each SORT_KEYS as key (key)}
      <button
        class="sort"
        class:num={key === 'size'}
        class:active={order.key === key}
        role="columnheader"
        aria-sort={ariaSort(key)}
        onclick={() => onsort(key)}
      >
        {labels[key]}
        {#if order.key === key}
          <Icon name={order.desc ? 'chevronDown' : 'arrowUp'} size={11} strokeWidth={2.4} />
        {/if}
      </button>
    {/each}
  </div>

  <div
    class="scroller"
    role="listbox"
    aria-multiselectable="true"
    tabindex="0"
    aria-label={t.files.listLabel}
    aria-activedescendant={selectedIndex >= 0 ? `${listId}-${selectedIndex}` : undefined}
    bind:this={scroller}
    bind:clientHeight={viewport}
    onscroll={() => scroller && (scrollTop = scroller.scrollTop)}
    {onkeydown}
    {onpointermove}
    onclick={(ev) => {
      if (!(ev.target as Element).closest('.row')) onselect(single(null))
    }}
    onpointerup={(ev) => endDrag(ev, 'end')}
    onpointercancel={(ev) => endDrag(ev, 'cancel')}
  >
    <div class="rows" style:height="{entries.length * ROW_H}px">
      {#each rows as e, i (e.path)}
        {@const index = win.start + i}
        {@const size = cell(e)}
        <button
          id="{listId}-{index}"
          class="row"
          class:odd={index % 2 === 1}
          class:selected={selection.paths.has(e.path)}
          class:drop={e.path === dropPath}
          data-path={e.path}
          data-dir={e.dir && e.kind === 'dir' ? '' : undefined}
          role="option"
          aria-selected={selection.paths.has(e.path)}
          tabindex="-1"
          style:translate="0 {index * ROW_H}px"
          onpointerdown={(ev) => onRowPointerDown(ev, e)}
          onclick={(ev) => {
            onRowClick(e.path, { range: ev.shiftKey, toggle: ev.metaKey || ev.ctrlKey })
            // A phone opens with one tap; a long press gives the menu.
            if (import.meta.env.MODE === 'mobile') onopen(e)
          }}
          ondblclick={() => onopen(e)}
          oncontextmenu={(ev) => {
            ev.preventDefault()
            // Empty space around the rows has a menu of its own.
            ev.stopPropagation()
            // A phone's hold opens the radial menu, then the menu on letting go.
            if (!isPhone) onmenu?.(e, ev.clientX, ev.clientY)
          }}
          title={e.kind === 'link' && e.target ? `${e.name} → ${e.target}` : e.name}
        >
          <span class="name" class:dir={e.dir}>
            <Icon name={icon(e)} size={16} strokeWidth={e.dir ? 1.5 : 1.8} />
            <span class="label">{e.name}</span>
          </span>
          <span class="meta num" title={sizeTitle(size)}>
            {#if size.kind === 'bytes'}
              {size.atLeast
                ? t.files.folderSize.atLeast(formatBytes(size.bytes))
                : formatBytes(size.bytes)}
            {:else}
              <span class="none">{size.kind === 'pending' ? '…' : '--'}</span>
            {/if}
          </span>
          <span class="meta">{formatModTime(e.modTime, now, t.files)}</span>
        </button>
      {/each}
    </div>
  </div>
</div>

<style>
  .table {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    font-size: var(--text-md);
  }

  .row {
    height: 30px;
    width: 100%;
    display: grid;
    /* The size column fits "≥ 1.023,9 MB". */
    grid-template-columns: minmax(0, 1fr) 88px 116px;
    gap: 14px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--control-radius);
    background: transparent;
    align-items: center;
    text-align: left;
  }

  /* The header reserves the same scrollbar gutter as the list so the
     columns line up where scrollbars take space (Windows, Linux). */
  .head {
    flex-shrink: 0;
    height: 28px;
    padding: 0 18px;
    border-radius: 0;
    border-bottom: 1px solid var(--divider-soft);
    overflow-y: hidden;
    scrollbar-gutter: stable;
  }

  .sort {
    display: flex;
    align-items: center;
    gap: 3px;
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-muted);
  }

  .sort.num {
    justify-content: flex-end;
  }

  .sort.active {
    color: var(--fg);
  }

  .scroller {
    flex: 1;
    min-height: 0;
    /* Two empty rows under the last one: a full folder still has blank
       room to right-click for New folder, New file and Paste. */
    padding: 4px 8px 60px;
    overflow-y: auto;
    scrollbar-gutter: stable;
    outline: none;
  }

  .rows {
    position: relative;
  }

  .rows .row {
    position: absolute;
    top: 0;
    left: 0;
  }

  /* Zebra stripes, like Finder's list view, guide the eye along a row. */
  .row.odd {
    background: var(--row-stripe);
  }

  .rows .row:hover {
    background: var(--row-hover);
  }

  /* Like Finder: a solid accent row, clearly apart from the hover tint; it
     turns gray while the list does not have focus. */
  .rows .row.selected {
    background: var(--selection-inactive);
  }

  .scroller:focus-within .row.selected {
    background: var(--accent);
  }

  /* The folder a drag of several will move them into, as the sidebar marks
     another server's folder. */
  .rows .row.drop {
    background: var(--accent-soft);
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }

  .name {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    color: var(--file-stroke);
  }

  .name.dir {
    color: var(--folder-stroke);
  }

  .name.dir :global(svg *) {
    fill: var(--folder-fill);
  }

  .label {
    color: var(--fg);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .meta {
    color: var(--fg-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* Like Finder: sizes line up on the right so their magnitudes compare at a glance. */
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  /* A folder without a known size. Plain figures keep the two dashes tight. */
  .none {
    font-variant-numeric: normal;
    color: var(--fg-subtle);
  }

  .scroller:focus-within .selected :is(.name, .label, .meta) {
    color: var(--fg-on-accent);
  }

  .scroller:focus-within .selected .name.dir :global(svg *) {
    fill: var(--fg-on-accent);
  }

  /* A phone has room for the name and the size only. */
  :global([data-phone]:not([data-wide])) .row {
    grid-template-columns: minmax(0, 1fr) 76px;
    gap: 10px;
  }

  :global([data-phone]:not([data-wide])) .row > :nth-child(3) {
    display: none;
  }

  :global([data-phone]) .row {
    height: 44px;
  }
</style>
