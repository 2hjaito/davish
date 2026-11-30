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
  import Icon from './Icon.svelte'
  import { splitRatio, storedRatio } from './split'

  // The Finder layout of Services and Docker: filters in a translucent
  // sidebar, then a toolbar with search over a list and its detail.
  interface Props {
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
    pageTitle = '',
    onrefresh,
  }: Props = $props()

  const ctx = getWindowContext()
  const title = $derived(page ? pageTitle : (filters.find((f) => f.id === filter)?.label ?? ''))

  // The sidebar search ignores case and accents, like Settings.
  let filterQuery = $state('')
  const fold = (s: string) =>
    s.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/g, 'd').toLowerCase()
  const shownFilters = $derived.by(() => {
    const q = fold(filterQuery.trim())
    return q ? filters.filter((f) => fold(f.label).includes(q)) : filters
  })

  // The line between list and detail drags; a double click puts it back.
  const storeKey = $derived(`split:${splitKey ?? ctx.win.appId}`)
  let ratio = $derived(storedRatio(load<unknown>(storeKey, null)))
  let split = $state<HTMLDivElement>()
  let listEl = $state<HTMLDivElement>()
  let resizing = $state(false)

  function setRatio(x: number) {
    const box = split?.getBoundingClientRect()
    if (!box) return
    const offset = lang === 'ar' ? box.right - x : x - box.left
    const r = splitRatio(offset, box.width)
    if (r !== null) ratio = r
  }

  function onresizedown(e: PointerEvent) {
    if (e.button !== 0) return
    e.preventDefault()
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    resizing = true
  }

  function onresizemove(e: PointerEvent) {
    if (resizing) setRatio(e.clientX)
  }

  function onresizeup() {
    if (!resizing) return
    resizing = false
    save(storeKey, ratio)
  }

  function onresizekey(e: KeyboardEvent) {
    const step = e.key === 'ArrowLeft' ? -20 : e.key === 'ArrowRight' ? 20 : 0
    const list = listEl?.getBoundingClientRect()
    if (!step || !list) return
    e.preventDefault()
    setRatio((lang === 'ar' ? list.left : list.right) + step)
    save(storeKey, ratio)
  }

  function resetSplit() {
    ratio = null
    save(storeKey, null)
  }
</script>

<div class="shell" class:blurred={!ctx.focused}>
  <nav class="sidebar" aria-label={sidebarLabel}>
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

  <div class="main">
    <!-- Pointer handlers here only add window dragging, as on the title bar. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="toolbar" onpointerdown={ctx.startDrag} ondblclick={ctx.toggleMaximize}>
      <h2 class="title">{title}</h2>
      <span class="spacer"></span>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <span class="actions" onpointerdown={(e) => e.stopPropagation()}>{@render actions?.()}</span>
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
    </div>

    {#if page}
      <div class="page">{@render page()}</div>
    {:else if !ready}
      {@render placeholder()}
    {:else}
      <div class="split" class:resizing bind:this={split}>
        <div
          class="list"
          class:full={!detail}
          style:--list-w={ratio === null ? listWidth : `${(ratio * 100).toFixed(2)}%`}
          bind:this={listEl}
        >
          {#if error}<p class="error"><Icon name="warning" size={13} /> {error}</p>{/if}
          {@render list()}
          {#if footer}<p class="footer">{footer}</p>{/if}
        </div>
        {#if detail}
          <!-- A focusable separator is a widget (ARIA); Svelte does not know it. -->
          <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
          <div
            class="resizer"
            role="separator"
            aria-orientation="vertical"
            aria-label={t.common.resizeSplit}
            aria-valuenow={Math.round((ratio ?? 0) * 100) || undefined}
            title={t.common.resizeSplit}
            tabindex="0"
            onpointerdown={onresizedown}
            onpointermove={onresizemove}
            onpointerup={onresizeup}
            onpointercancel={onresizeup}
            ondblclick={resetSplit}
            onkeydown={onresizekey}
          ></div>
          <div class="detail">{@render detail()}</div>
        {/if}
      </div>
    {/if}
  </div>
</div>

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
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-subtle);
    padding: 6px 8px 4px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .item {
    display: flex;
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

  .title {
    min-width: 0;
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .spacer {
    flex: 1;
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
    flex: 0 1 180px;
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
    inset: 0 -1px 0 -2px;
    background: var(--accent);
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .resizer:hover::after,
  .resizer:focus-visible::after,
  .resizing .resizer::after {
    opacity: 1;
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
</style>
