<script lang="ts" module>
  import type { IconName } from './icons'

  export interface FilterItem {
    id: string
    label: string
    icon: IconName
    count?: number
    /** Draws the count in red: something needs attention. */
    alert?: boolean
    /** Starts a new group in the sidebar, under this heading. */
    section?: string
  }
</script>

<script lang="ts">
  import type { Snippet } from 'svelte'

  import { lang, t } from '../i18n'
  import { getWindowContext } from '../wm/context'
  import { load, save } from '../stores/persist'
  import TitleBar from '../wm/TitleBar.svelte'
  import { claimBack } from './backStack'
  import { pullToRefresh } from './pull'
  import Icon from './Icon.svelte'
  import { sidebarWidth, splitRatio, storedRatio, storedSidebar } from './split'

  // The Finder layout of Services and Docker: filters in a translucent
  // sidebar, then a toolbar with search over a list and its detail.
  interface Props {
    /**
     * A filter that accepts a drop, and what to do with it: the servers list
     * uses it to move a server into the folder named by the sidebar entry, the
     * place a person tries first (#711). Return false for the rest.
     */
    ondropitem?: (id: string, e: DragEvent) => void
    group: string
    filters: readonly FilterItem[]
    filter: string
    sidebarLabel: string
    searchLabel: string
    query: string
    /** Loading: the refresh icon turns, and can still be pressed to retry. */
    refreshing: boolean
    /** False shows placeholder instead of the list and detail. */
    ready: boolean
    /** What to show until ready (offline, loading). */
    placeholder: Snippet
    list: Snippet
    /** Beside the list; without it the list takes the whole width (Docker's tables). */
    detail?: Snippet
    /** Buttons of the app before search, such as "add". */
    actions?: Snippet
    /** Under the list: a count, or an error. */
    footer: string
    error?: string
    /** Share of the width the list takes, such as Git's wider history. */
    listWidth?: string
    /** Where the width the user drags the list to is kept; the app by default. */
    splitKey?: string
    /** Puts a search over the sidebar that narrows the filters by name. */
    filterSearchLabel?: string
    /** Above the filters, under their search: an account card, say. */
    sidebarTop?: Snippet
    /** Shown in place of the list and detail, under pageTitle. */
    page?: Snippet
    /** Closes the page: a phone's Back does it before leaving the app. */
    onpageclose?: () => void
    pageTitle?: string
    onrefresh: () => void
  }

  let {
    group,
    filters,
    filter = $bindable(),
    sidebarLabel,
    searchLabel,
    query = $bindable(),
    refreshing,
    ready,
    placeholder,
    list,
    detail,
    actions,
    footer,
    error = '',
    listWidth = '42%',
    splitKey,
    filterSearchLabel,
    sidebarTop,
    page,
    onpageclose,
    pageTitle = '',
    onrefresh,
    ondropitem,
  }: Props = $props()

  const ctx = getWindowContext()

  // The phone app's build (ADR 0050); written out here, not imported, so the
  // desktop build folds it to false and drops what it guards.
  const isPhone = import.meta.env.MODE === 'mobile'

  // On a phone the list takes the screen and a tapped row's detail covers
  // it, with a way back; the filters become a row of chips above.
  let detailOpen = $state(false)
  function openDetail(e: MouseEvent) {
    if (
      isPhone &&
      e.target instanceof Element &&
      e.target.closest('button, [role="option"], tr, li')
    )
      detailOpen = true
  }
  // On a phone, pulling the list down from its top refreshes it.
  $effect(() => {
    if (isPhone && listEl) return pullToRefresh(listEl, () => onrefresh())
  })

  // Android's Back closes a page (Git's account, a server's map) first.
  let pageEl = $state<HTMLElement>()
  $effect(() => {
    if (isPhone && page && onpageclose && pageEl) return claimBack(pageEl, onpageclose)
  })

  // Android's Back closes the detail before it leaves the app.
  let detailEl = $state<HTMLElement>()
  $effect(() => {
    // A tablet shows the detail beside the list (data-wide): nothing to close.
    if (isPhone && detailOpen && detailEl && !document.documentElement.hasAttribute('data-wide'))
      return claimBack(detailEl, () => (detailOpen = false))
  })
  const title = $derived(page ? pageTitle : (filters.find((f) => f.id === filter)?.label ?? ''))

  // The sidebar search ignores case and accents, like Settings.
  let filterQuery = $state('')
  /** The sidebar entry a drag is over, when the app takes drops there. */
  let dropOver = $state<string | null>(null)
  const fold = (s: string) =>
    s.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/g, 'd').toLowerCase()
  const shownFilters = $derived.by(() => {
    const q = fold(filterQuery.trim())
    return q ? filters.filter((f) => fold(f.label).includes(q)) : filters
  })

  // Two lines drag: the sidebar's edge (one width per app) and the one
  // between list and detail. A double click puts either back.
  type Edge = 'side' | 'split'
  const storeKey = $derived(`split:${splitKey ?? ctx.win.appId}`)
  const sideKey = $derived(`sidebar:${ctx.win.appId}`)
  let ratio = $derived(storedRatio(load<unknown>(storeKey, null)))
  let sideW = $derived(storedSidebar(load<unknown>(sideKey, null)))
  let shell = $state<HTMLDivElement>()
  let nav = $state<HTMLElement>()
  let split = $state<HTMLDivElement>()
  let listEl = $state<HTMLDivElement>()
  let dragging = $state<Edge | null>(null)

  function moveTo(edge: Edge, x: number) {
    const box = (edge === 'side' ? shell : split)?.getBoundingClientRect()
    if (!box) return
    const offset = lang === 'ar' ? box.right - x : x - box.left
    if (edge === 'side') sideW = sidebarWidth(offset) ?? sideW
    else ratio = splitRatio(offset, box.width) ?? ratio
  }

  function keep(edge: Edge) {
    if (edge === 'side') save(sideKey, sideW)
    else save(storeKey, ratio)
  }

  function ondown(e: PointerEvent, edge: Edge) {
    if (e.button !== 0) return
    e.preventDefault()
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    dragging = edge
  }

  function onmove(e: PointerEvent) {
    if (dragging) moveTo(dragging, e.clientX)
  }

  function onup() {
    if (!dragging) return
    keep(dragging)
    dragging = null
  }

  function onkey(e: KeyboardEvent, edge: Edge) {
    const step = e.key === 'ArrowLeft' ? -20 : e.key === 'ArrowRight' ? 20 : 0
    const box = (edge === 'side' ? nav : listEl)?.getBoundingClientRect()
    if (!step || !box) return
    e.preventDefault()
    moveTo(edge, (lang === 'ar' ? box.left : box.right) + step)
    keep(edge)
  }

  function reset(edge: Edge) {
    if (edge === 'side') sideW = null
    else ratio = null
    keep(edge)
  }
</script>

<div
  class="shell"
  class:blurred={!ctx.focused}
  class:resizing={dragging === 'side'}
  bind:this={shell}
>
  <nav
    class="sidebar"
    aria-label={sidebarLabel}
    style:width={sideW === null ? undefined : `${sideW}px`}
    bind:this={nav}
  >
    <TitleBar bare />
    {#if filterSearchLabel}
      <label class="side-search">
        <Icon name="search" size={13} />
        <input
          type="search"
          placeholder={filterSearchLabel}
          aria-label={filterSearchLabel}
          spellcheck="false"
          bind:value={filterQuery}
          onkeydown={(e) => {
            if (e.key === 'Escape' && filterQuery) {
              e.stopPropagation()
              filterQuery = ''
            }
          }}
        />
      </label>
    {/if}
    <div class="items">
      {@render sidebarTop?.()}
      {#if group}<span class="group">{group}</span>{/if}
      {#each shownFilters as f (f.id)}
        {#if f.section && !filterQuery.trim()}<span class="group">{f.section}</span>{/if}
        <button
          class="item"
          class:active={filter === f.id}
          class:dropover={dropOver === f.id}
          ondragover={(e) => {
            if (!ondropitem) return
            e.preventDefault()
            dropOver = f.id
          }}
          ondragleave={() => (dropOver = dropOver === f.id ? null : dropOver)}
          ondrop={(e) => {
            dropOver = null
            ondropitem?.(f.id, e)
          }}
          aria-current={filter === f.id ? 'page' : undefined}
          aria-label={f.label}
          title={f.label}
          onclick={() => (filter = f.id)}
        >
          <Icon name={f.icon} size={16} />
          <span class="label">{f.label}</span>
          {#if f.count !== undefined}
            <span class="value" class:alert={f.alert && f.count > 0}>{f.count}</span>
          {/if}
        </button>
      {/each}
    </div>
  </nav>
  {@render separator('side', t.common.resizeSidebar, sideW ?? undefined)}

  <div class="main">
    <!-- Pointer handlers here only add window dragging, as on the title bar. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="toolbar" onpointerdown={ctx.startDrag} ondblclick={ctx.toggleMaximize}>
      <h2 class="title">{title}</h2>
      {#if !page}
        <label class="search" onpointerdown={(e) => e.stopPropagation()}>
          <Icon name="search" size={13} strokeWidth={2.2} />
          <input
            type="text"
            placeholder={searchLabel}
            aria-label={searchLabel}
            bind:value={query}
            onkeydown={(e) => e.key === 'Escape' && (query = '')}
          />
        </label>
      {/if}
      <span class="end">
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <span class="actions" onpointerdown={(e) => e.stopPropagation()}>{@render actions?.()}</span
        >
        <!-- A phone refreshes with a pull on the list instead. -->
        {#if !isPhone}
          <button
            class="tool"
            aria-label={t.common.refresh}
            title={t.common.refresh}
            class:spin={refreshing}
            onpointerdown={(e) => e.stopPropagation()}
            onclick={onrefresh}
          >
            <Icon name="refresh" size={14} strokeWidth={2.2} />
          </button>
        {/if}
      </span>
    </div>

    {#if page}
      <div class="page" bind:this={pageEl}>{@render page()}</div>
    {:else if !ready}
      {@render placeholder()}
    {:else}
      <div class="split" class:resizing={dragging === 'split'} bind:this={split}>
        <!-- On a phone a tap on a row opens its detail (openDetail); keys still select. -->
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div
          class="list"
          class:full={!detail}
          onclick={openDetail}
          style:--list-w={ratio === null ? listWidth : `${(ratio * 100).toFixed(2)}%`}
          bind:this={listEl}
        >
          {#if error}<p class="error"><Icon name="warning" size={13} /> {error}</p>{/if}
          {@render list()}
          {#if footer}<p class="footer">{footer}</p>{/if}
        </div>
        {#if detail}
          {@render separator(
            'split',
            t.common.resizeSplit,
            Math.round((ratio ?? 0) * 100) || undefined,
          )}
          <div class="detail" class:open={detailOpen} bind:this={detailEl}>
            {#if isPhone}
              <button class="back" onclick={() => (detailOpen = false)}>
                <Icon name="chevronLeft" size={15} />
                <span>{title}</span>
              </button>
            {/if}
            {@render detail()}
          </div>
        {/if}
      </div>
    {/if}
  </div>
</div>

{#snippet separator(edge: Edge, label: string, value: number | undefined)}
  <!-- A focusable separator is a widget (ARIA); Svelte does not know it. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    class="resizer"
    role="separator"
    aria-orientation="vertical"
    aria-label={label}
    aria-valuenow={value}
    title={label}
    tabindex="0"
    onpointerdown={(e) => ondown(e, edge)}
    onpointermove={onmove}
    onpointerup={onup}
    onpointercancel={onup}
    ondblclick={() => reset(edge)}
    onkeydown={(e) => onkey(e, edge)}
  ></div>
{/snippet}

<style>
  .shell {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .sidebar {
    width: var(--sidebar-w);
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
  }

  .side-search {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 10px 8px;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    color: var(--fg-subtle);
    transition: box-shadow var(--dur-fast) var(--ease-out);
  }

  .side-search:focus-within {
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .side-search input {
    flex: 1;
    min-width: 0;
    border: 0;
    padding: 0;
    background: none;
    outline: none;
    color: var(--fg);
  }

  .page {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .items {
    flex: 1;
    min-height: 0;
    padding: 4px 10px 10px;
    display: flex;
    flex-direction: column;
    gap: 1px;
    overflow-y: auto;
  }

  .group {
    flex-shrink: 0;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-subtle);
    padding: 6px 8px 4px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .item.dropover {
    outline: 2px dashed var(--accent);
    outline-offset: -2px;
    border-radius: var(--control-radius);
  }

  .item {
    display: flex;
    /* In a column flex box that scrolls, children shrink instead of the box
       scrolling, and a row of text is cut to a sliver: never shrink here. */
    flex-shrink: 0;
    align-items: center;
    gap: 8px;
    text-align: start;
    border: 0;
    background: none;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .item :global(svg) {
    color: var(--accent);
    flex-shrink: 0;
  }

  .item:hover:not(.active) {
    background: var(--row-hover);
  }

  .item.active {
    background: var(--sidebar-active);
  }

  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .value {
    font-size: var(--text-xs);
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
  }

  .value.alert {
    color: var(--danger);
    font-weight: 600;
  }

  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--content-bg);
    border-left: 1px solid var(--divider-soft);
  }

  .toolbar {
    height: var(--window-titlebar-h);
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 10px 0 16px;
    border-bottom: 1px solid var(--divider-soft);
  }

  /* Title and buttons share what the search leaves, so it sits in the middle. */
  .title {
    flex: 1 1 0;
    min-width: 0;
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .end {
    flex: 1 1 0;
    min-width: max-content;
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
  }

  .actions {
    flex-shrink: 0;
    display: flex;
    gap: 4px;
  }

  .actions :global(.tool) {
    display: flex;
    padding: 6px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--fg-muted);
  }

  .actions :global(.tool:hover:not(:disabled)) {
    background: var(--fill-soft);
  }

  .actions :global(.tool:disabled) {
    opacity: 0.5;
  }

  .search {
    flex: 0 1 320px;
    min-width: 72px;
    display: flex;
    align-items: center;
    gap: 6px;
    background: var(--fill-soft);
    border-radius: 8px;
    padding: 4px 9px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .search input {
    border: 0;
    background: transparent;
    flex: 1;
    width: 0;
    outline: none;
    color: var(--fg);
  }

  .tool {
    flex-shrink: 0;
    display: flex;
    padding: 6px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--fg-muted);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .tool:hover:not(:disabled) {
    background: var(--fill-soft);
  }

  .tool:disabled {
    opacity: 0.5;
  }

  .split {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .shell.resizing,
  .split.resizing {
    cursor: col-resize;
    -webkit-user-select: none;
    user-select: none;
  }

  .list {
    width: var(--list-w);
    min-width: 220px;
    max-width: calc(100% - 280px);
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    border-inline-end: 1px solid var(--divider-soft);
  }

  /* No detail beside it: the whole width, not what a detail would leave. */
  .list.full {
    flex: 1;
    width: auto;
    min-width: 0;
    max-width: none;
    border-inline-end: 0;
  }

  .detail {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  /* A wide grab area over the list's border, which lights up while held. */
  .resizer {
    position: relative;
    z-index: 1;
    flex: none;
    width: 0;
    outline: none;
  }

  .resizer::before {
    content: '';
    position: absolute;
    inset: 0 -4px;
    cursor: col-resize;
  }

  .resizer::after {
    content: '';
    position: absolute;
    inset: 0 -1px;
    background: var(--accent);
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  /* A light hint on hover, a little stronger while held. */
  .resizer:hover::after,
  .resizer:focus-visible::after {
    opacity: 0.4;
  }

  .shell.resizing > .resizer::after,
  .split.resizing > .resizer::after {
    opacity: 0.65;
  }

  .error {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 6px 16px 0;
    font-size: var(--text-xs);
    color: var(--warn);
  }

  .footer {
    margin: 0;
    padding: 5px 16px;
    border-top: 1px solid var(--divider-soft);
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .tool.spin :global(svg) {
    animation: spin 1s linear infinite;
  }

  /* Narrow window: the sidebar becomes a rail of icons. */
  @container window (max-width: 560px) {
    .sidebar {
      width: var(--sidebar-rail-w);
    }

    .group,
    .label,
    .value {
      display: none;
    }

    .item {
      position: relative;
      justify-content: center;
    }

    /* Something needing attention still shows on the icon. */
    .value.alert {
      display: block;
      position: absolute;
      top: 0;
      right: 8px;
    }

    .title {
      display: none;
    }
  }

  /* Too narrow for two panes well before the sidebar has to shrink. */
  @container window (max-width: 720px) {
    .split {
      flex-direction: column;
    }

    .resizer {
      display: none;
    }

    .list:not(.full) {
      flex: 0 0 45%;
      width: auto;
      min-width: 0;
      max-width: none;
      min-height: 0;
      border-inline-end: 0;
      border-bottom: 1px solid var(--divider-soft);
    }

    .detail {
      min-height: 0;
    }
  }

  @keyframes spin {
    to {
      rotate: 360deg;
    }
  }

  /* The phone app (data-phone, set by its shell): one column. */
  :global([data-phone]:not([data-wide])) .shell {
    flex-direction: column;
  }

  :global([data-phone]:not([data-wide])) .sidebar {
    width: auto !important;
    flex-direction: row;
  }

  :global([data-phone]:not([data-wide])) .sidebar :global(.titlebar),
  :global([data-phone]:not([data-wide])) .side-search,
  :global([data-phone]:not([data-wide])) .group,
  :global([data-phone]:not([data-wide])) .resizer,
  :global([data-phone]:not([data-wide])) .title {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .items {
    flex-direction: row;
    gap: 6px;
    padding: 6px 12px 8px;
    overflow-x: auto;
    overflow-y: hidden;
    scrollbar-width: none;
  }

  :global([data-phone]:not([data-wide])) .items::-webkit-scrollbar {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .item {
    flex: none;
    min-height: 40px;
    padding: 7px 14px;
    border-radius: 999px;
    background: var(--fill-soft);
  }

  :global([data-phone]:not([data-wide])) .item .label {
    overflow: visible;
  }

  :global([data-phone]:not([data-wide])) .main {
    border-left: 0;
    /* In the phone's column the main part must not grow past the screen,
       or a page in it (Git's account) never scrolls. */
    min-height: 0;
  }

  :global([data-phone]:not([data-wide])) .toolbar {
    padding: 0 8px 0 12px;
    height: 46px;
  }

  :global([data-phone]:not([data-wide])) .search {
    flex: 1 1 auto;
  }

  :global([data-phone]:not([data-wide])) .split {
    position: relative;
  }

  :global([data-phone]:not([data-wide])) .list {
    flex: 1;
    width: auto;
    min-width: 0;
    max-width: none;
    border-inline-end: 0;
  }

  :global([data-phone]:not([data-wide])) .detail {
    position: absolute;
    inset: 0;
    z-index: 2;
    display: flex;
    flex-direction: column;
    /* Opaque: the list must not show through the detail that covers it. */
    background: linear-gradient(var(--content-bg), var(--content-bg)), var(--wallpaper-base);
    visibility: hidden;
    translate: 100% 0;
    transition:
      translate var(--dur) var(--ease-out),
      visibility 0s var(--dur);
  }

  :global([data-phone]:not([data-wide])) .detail.open {
    visibility: visible;
    translate: 0 0;
    transition: translate var(--dur) var(--ease-out);
  }

  .back {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
    align-self: flex-start;
    height: 40px;
    padding: 0 10px 0 6px;
    border: 0;
    background: none;
    color: var(--accent);
    font: 500 var(--text-lg) var(--font-ui);
  }

  /* A tablet shows the detail beside its list: no way back to show. */
  :global([data-wide]) .back {
    display: none;
  }

  /* With three tools or more beside it the search was left a few letters
     on a narrow phone: it takes the first line, the tools the next. */
  :global([data-phone]:not([data-wide])) .toolbar:global(:has(.actions > :nth-child(3))) {
    height: auto;
    flex-wrap: wrap;
    row-gap: 6px;
    padding-block: 6px 8px;
  }

  :global([data-phone]:not([data-wide])) .toolbar:global(:has(.actions > :nth-child(3))) .search {
    flex: 1 0 100%;
  }

  /* Labelled tools (controls.css) take more room: on a narrow phone they
     stay one row that scrolls sideways, as the chips above do, rather than
     run off the screen. */
  :global([data-phone]:not([data-wide])) .end {
    /* Only as wide as its tools: none leaves the search the whole line. */
    flex: 0 1 auto;
    min-width: 0;
    max-width: 100%;
    overflow-x: auto;
    scrollbar-width: none;
  }

  :global([data-phone]:not([data-wide])) .end::-webkit-scrollbar {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .toolbar:global(:has(.actions > :nth-child(3))) .end {
    flex: 1 0 100%;
    justify-content: flex-start;
  }
</style>
