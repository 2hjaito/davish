<script lang="ts">
  // The map of a folder (#679): tiles for its children, divided as far as the
  // app has measured them. Nothing here talks to the server — a click on a
  // folder is handed up, and the app measures it the way the tree does.
  import type { DiskEntry } from '../../lib/api/disk'
  import { formatBytes } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { mapOf, tileAt, type Tile } from '../../lib/ui/charts/treemap'

  interface Props {
    /** Children by parent, largest first. */
    tree: Map<string, DiskEntry[]>
    /** Whether a folder's children are known. */
    known: (path: string) => boolean
    /** The folder whose children fill the map. */
    focus: string
    /** Its measured size, for the heading. */
    size: number
    /** Folders du could not enter: drawn hatched, never empty. */
    unreadable: string[]
    /** du ran out of time; the map shows what it got to. */
    partial: boolean
    /** What the folder holds beyond what was measured, and could not be read. */
    unmeasured: number
    /**
     * Why that part is missing: "root" when folders needed sudo, "other" when
     * du simply cannot reach it (another filesystem, deleted but open files).
     * Blaming root for the second made the hatching look like a bug (#679).
     */
    unmeasuredWhy: 'root' | 'other'
    /** A folder is being measured right now: say so, or a click looks dead. */
    measuring: boolean
    /** The whole mount is being scanned: a minute or two of nothing is a lot. */
    scanning: boolean
    /** Stops whatever is running. */
    oncancel: () => void
    /** The mount, so "up" knows where it stops. */
    root: string
    /** Go up one folder — decided by the app, not by string slicing here. */
    onup: () => void
    /** The tile of folded folders was clicked: show them as a list instead. */
    onlist: (path: string) => void
    /** A folder was clicked: go into it. */
    onfocus: (path: string) => void
  }

  let {
    tree,
    known,
    focus,
    size,
    unreadable,
    partial,
    unmeasured,
    unmeasuredWhy,
    measuring,
    scanning,
    oncancel,
    root,
    onup,
    onlist,
    onfocus,
  }: Props = $props()

  const d = t.disk

  // The size is taken from the map itself, which the layout only stretches.
  // Measuring the wrapper made the map feed its own height back: the bottom
  // edge flickered between the drawn map and the line of text below it.
  let width = $state(0)
  let height = $state(0)
  let hover = $state<Tile | null>(null)

  // A scan of a whole disk takes minutes: a number that keeps moving is the
  // difference between "working" and "hung" (#679).
  const busy = $derived(scanning || measuring)
  let elapsed = $state(0)
  $effect(() => {
    if (!busy) {
      elapsed = 0
      return
    }
    const started = Date.now()
    const tick = setInterval(() => (elapsed = Math.round((Date.now() - started) / 1000)), 500)
    return () => clearInterval(tick)
  })

  // Rounded to whole pixels: a sub-pixel wobble must not redraw the map.
  const box = $derived({ x: 0, y: 0, w: Math.round(width), h: Math.round(height) })
  // The part du could not read is a tile of its own, hatched: without it the
  // measured share would fill the whole map and quietly claim the rest is empty.
  // Folded folders can be spread across the whole map instead: they are the
  // same data, and sharing a tenth of a folder's rectangle is what made them
  // unreadable slivers in the first place (#679).
  const FOLD_ABOVE = 16
  const KEEP = 14
  // A fold can be spread at any depth, not only at the folder the app opened:
  // clicking "408 more" inside a child spreads that child's tail, and the map
  // needs a focus of its own for as long as it is doing so.
  let localFocus = $state<string | null>(null)
  const view = $derived(localFocus ?? focus)
  const kids = $derived(
    (tree.get(view) ?? []).filter((k) => k.size > 0).sort((a, b) => b.size - a.size),
  )
  let spread = $state<DiskEntry[] | null>(null)
  $effect(() => {
    // A new folder from the app means neither the local focus nor the spread
    // of the old one is what should be on screen.
    void focus
    localFocus = null
    spread = null
  })
  const shownKids = $derived(spread ?? kids)
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- a fresh map per derivation, never mutated after
  const mapTree = $derived(new Map(tree).set(view, shownKids))

  const extra = $derived(
    unmeasured > 0 && view === focus
      ? [{ path: `${view}/…`, size: unmeasured, synthetic: 'unmeasured' as const }]
      : [],
  )
  const tiles = $derived(
    mapOf({
      focus: view,
      tree: mapTree,
      known,
      box,
      levels: 3,
      minSide: 26,
      extra,
      foldAbove: spread ? Number.MAX_SAFE_INTEGER : FOLD_ABOVE,
    }),
  )
  // These describe the folder the app opened: only then do they describe
  // what is on screen.
  const blind = $derived(new Set(view === focus ? unreadable : []))

  // The same path can be drawn twice: flat where its children were unknown and
  // divided once they are measured. The deepest wins, and a tile thinner than a
  // pixel is not drawn at all — a hover on it would only be a mystery.
  const drawn = $derived.by(() => {
    const out: Tile[] = []
    for (const tile of tiles) {
      if (tile.w < 1.5 || tile.h < 1.5) continue
      const at = out.findIndex((s) => s.path === tile.path)
      if (at === -1) out.push(tile)
      else if (tile.depth > out[at]!.depth) out[at] = tile
    }
    return out
  })

  const nameOf = (p: string) => p.slice(p.lastIndexOf('/') + 1) || p

  // A map of near-black rectangles is a map nobody can read: the theme's accent
  // alone cannot tell ten folders apart, and "color-mix with the card" landed
  // at four shades of black. Every top-level folder gets a hue of its own, and
  // depth steps it darker so nesting still reads (#679).
  const HUES = [212, 190, 168, 145, 265, 292, 32, 348, 100, 240]
  function hueOf(path: string) {
    const key = path.slice(view.length).split('/').filter(Boolean)[0] ?? path
    let h = 0
    for (const ch of key) h = (h * 31 + ch.charCodeAt(0)) % 9973
    return HUES[h % HUES.length]!
  }
  const colorOf = (path: string, depth: number) =>
    `hsl(${hueOf(path)} 36% ${Math.max(17, 31 - depth * 5)}%)`
  const stripColor = (path: string, depth: number) =>
    `hsl(${hueOf(path)} 46% ${Math.max(28, 44 - depth * 6)}%)`
  // Depth beyond three is drawn as its parent's inside.
  const depthClass = (depth: number) => Math.min(3, depth)

  /** Back out one step: out of the spread first, then up a folder. */
  function up() {
    if (spread) {
      spread = null
      return
    }
    if (localFocus) {
      localFocus = null
      return
    }
    onup()
  }

  function hitAt(ev: MouseEvent) {
    const r = (ev.currentTarget as Element).getBoundingClientRect()
    return tileAt(drawn, ev.clientX - r.left, ev.clientY - r.top)
  }

  function click(ev: MouseEvent) {
    const hit = hitAt(ev)
    if (!hit) return
    // The folded tile has no inside to open: the folders it stands for go to a
    // list, where their names and sizes can actually be read (#679).
    // Lay the folded ones across the whole map: the same folders, with room
    // to be read. The tile may belong to a folder deeper than the one the app
    // opened — "/x/…" is the fold of /x — so the map first moves there.
    if (hit.synthetic === 'merged') {
      const parent = hit.path.replace(/\/…$/, '')
      const tail = (p: string) =>
        (tree.get(p) ?? [])
          .filter((k) => k.size > 0)
          .sort((a, b) => b.size - a.size)
          .slice(KEEP)
      if (parent !== view) localFocus = parent
      spread = parent === view ? kids.slice(KEEP) : tail(parent)
      return
    }
    if (hit.path === view) return
    // The part du could not read is not a folder to open either.
    if (hit.synthetic) return
    // Anything drawn is a folder du measured, so a click always goes in. If a
    // file slips through, measuring it answers with its own size and no
    // children — an empty map with the path in the heading, and Up to leave.
    onfocus(hit.path)
  }
</script>

<div class="wrap">
  <div class="head">
    <!-- Up lives in the map's own header, always in the same place: the button
         above the map could scroll out of view, and there was no way back. -->
    <button class="up" disabled={view === root} title={d.mapUp} aria-label={d.mapUp} onclick={up}>
      ↑
    </button>
    <span class="crumb" title={view}>{view}</span>
    {#if spread}
      <span class="flag">{d.mapMore(spread.length)}</span>
    {/if}
    <span class="total">{formatBytes(size)}</span>
    {#if partial && view === focus}<span class="flag">{d.mapPartial}</span>{/if}
  </div>

  <!-- A map of rectangles is not four hundred buttons: the picture is one focus
       stop, and Backspace or ← goes up a folder. -->
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex -->
  <svg
    class="map"
    role="application"
    tabindex="0"
    aria-label={d.mapOfPath(view)}
    bind:clientWidth={width}
    bind:clientHeight={height}
    onkeydown={(ev) => {
      if (ev.key === 'Escape' || ev.key === 'Backspace' || ev.key === 'ArrowLeft') {
        ev.preventDefault()
        up()
      }
    }}
    onmousemove={(ev) => (hover = hitAt(ev))}
    onmouseleave={() => (hover = null)}
    onclick={click}
  >
    <defs>
      <!-- The same hatching the overview bar uses for what could not be read:
           in the map it has to be drawn, not a flat colour, or a folder that
           needs root looks like a folder with nothing in it. -->
      <pattern
        id="hatch"
        width="6"
        height="6"
        patternUnits="userSpaceOnUse"
        patternTransform="rotate(45)"
      >
        <rect class="hatch-base" width="6" height="6" />
        <line class="hatch-line" x1="0" y1="0" x2="0" y2="6" />
      </pattern>
    </defs>
    {#each drawn as tile (tile.path + ':' + tile.depth)}
      <rect
        x={tile.x}
        y={tile.y}
        width={tile.w}
        height={tile.h}
        class="depth{depthClass(tile.depth)}"
        class:blind={blind.has(tile.path) || tile.synthetic === 'unmeasured'}
        fill={colorOf(tile.path, tile.depth)}
      />
      {#if tile.header}
        <!-- The name strip is what says "this rectangle is a folder": the
             inside is drawn under it, so nesting reads at a glance. -->
        <rect
          x={tile.x}
          y={tile.y}
          width={tile.w}
          height={13}
          class="strip{depthClass(tile.depth)}"
          fill={stripColor(tile.path, tile.depth)}
        />
        <text x={tile.x + 4} y={tile.y + 10} class="strip-name">
          {nameOf(tile.path)}{#if tile.w > 150}
            · {formatBytes(tile.size)}{/if}
        </text>
      {:else if !tile.divided && tile.w > 40 && tile.h > 14}
        <text x={tile.x + 4} y={tile.y + 12}>
          {tile.synthetic === 'merged'
            ? d.mapMore(tile.merged ?? 0)
            : tile.synthetic === 'unmeasured'
              ? d.mapUnmeasured
              : nameOf(tile.path)}
        </text>
        {#if tile.h > 28 && tile.w > 64}
          <text x={tile.x + 4} y={tile.y + 25} class="size">{formatBytes(tile.size)}</text>
        {/if}
      {/if}
    {/each}
  </svg>

  {#if drawn.length === 0}
    <p class="tip muted">
      {d.mapEmpty}
    </p>
  {:else if measuring}
    <p class="tip measuring">{d.measureHere}…</p>
  {:else if hover}
    <p class="tip">
      <span class="path">{hover.path}</span>
      <span class="bytes">{formatBytes(hover.size)}</span>
      {#if hover.synthetic === 'merged'}
        <span class="flag">{d.mapMoreHint}</span>
        <button class="btn small" onclick={() => onlist(view)}>{d.mapMoreList}</button>
      {:else if hover.synthetic === 'unmeasured'}
        <span class="flag">{unmeasuredWhy === 'root' ? d.mapBlind : d.mapOther}</span>
      {:else if blind.has(hover.path)}
        <span class="flag">{d.needsRoot}</span>
      {/if}
    </p>
  {:else}
    <p class="tip muted">{d.mapHint}</p>
  {/if}

  {#if busy}
    <!-- Over the map, not beside it: the picture being redrawn is what the
         seconds refer to, and a row that appears would move the map (#679). -->
    <div class="busy" role="status" aria-live="polite">
      <span class="spinner" aria-hidden="true"></span>
      <span class="what">{scanning ? d.scanning : `${d.measureHere}…`}</span>
      <span class="secs">{elapsed}s</span>
      <button class="btn small" onclick={oncancel}>{d.cancel}</button>
    </div>
  {/if}
</div>

<style>
  .wrap {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 8px;
    /* The map takes what is left, and nothing here depends on its height. */
    flex: 1 1 auto;
    min-height: 0;
    overflow: hidden;
    padding: 10px 12px;
    box-sizing: border-box;
  }

  .head {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: var(--text-sm);
    flex: 0 0 auto;
  }

  .crumb {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
  }

  .total {
    margin-left: auto;
    font-variant-numeric: tabular-nums;
  }

  .flag {
    color: var(--warn);
    font-size: var(--text-xs);
  }

  .map {
    flex: 1 1 auto;
    /* Sized by the flex box alone and measured from itself, so the fill and the
       height cannot chase each other. */
    min-height: 180px;
    width: 100%;
    display: block;
    cursor: pointer;
    border-radius: 6px;
    outline: none;
  }

  .map:focus-visible {
    box-shadow: 0 0 0 2px var(--accent);
  }

  /* The fill is set from CSS, never from a `fill` attribute: var() in a
     presentation attribute does not resolve, and the first version drew blue
     outlines over an empty picture. */
  rect {
    stroke: var(--card);
    stroke-width: 1;
  }

  /* The colours themselves are set per tile (a hue per top-level folder, darker
     with depth), because a theme accent plus the card has only one direction to
     go in: black. */
  text.strip-name {
    font-size: 10.5px;
    font-weight: 500;
  }

  /* A folder du could not enter is hatched, never an empty rectangle. */
  rect.blind {
    fill: url(#hatch);
    stroke: var(--fg-muted);
    stroke-dasharray: 3 3;
  }

  .hatch-base {
    fill: var(--card);
  }

  .hatch-line {
    stroke: var(--fg-muted);
    stroke-width: 1.5;
    stroke-opacity: 0.5;
  }

  /* The tiles are dark in both themes, so their names are light in both
     (var(--fg) is dark in the light theme: dark on dark). */
  text {
    font-size: var(--text-xs);
    fill: var(--fg-on-dark);
    pointer-events: none;
  }

  text.size {
    opacity: 0.8;
  }

  /* One line, always the same height: a longer path in the footer used to
     wrap and push the map taller, so hovering redrew the whole picture. */
  .tip {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: var(--text-xs);
    height: 18px;
    flex: 0 0 18px;
    overflow: hidden;
    white-space: nowrap;
  }

  .path {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .bytes {
    margin-left: auto;
    font-variant-numeric: tabular-nums;
  }

  .measuring {
    color: var(--fg-muted);
  }

  .busy {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 12px;
    border-radius: 6px;
    background: color-mix(in oklab, var(--card) 78%, transparent);
    backdrop-filter: blur(1px);
    font-size: var(--text-sm);
  }

  .what {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 60%;
  }

  .secs {
    font-variant-numeric: tabular-nums;
    color: var(--fg-muted);
  }

  .spinner {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 2px solid color-mix(in oklab, var(--fg-muted) 40%, transparent);
    border-top-color: var(--accent);
    animation: spin 0.9s linear infinite;
  }

  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation: none;
      border-top-color: var(--fg-muted);
    }
  }

  .muted {
    color: var(--fg-muted);
  }
</style>
