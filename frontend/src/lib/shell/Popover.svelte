<script lang="ts">
  import type { Snippet } from 'svelte'

  import { fadeOut, popIn } from '../motion'

  interface Props {
    open: boolean
    onclose: () => void
    label: string
    width?: number
    align?: 'start' | 'end'
    children: Snippet
  }

  let { open, onclose, label, width = 270, align = 'start', children }: Props = $props()

  let el = $state<HTMLElement>()

  function onPointerDown(e: PointerEvent) {
    // The panel shares an anchor with its toggle button, which closes it itself;
    // anything else, including another menu's toggle, closes it here.
    const anchor = el?.parentElement
    if (open && anchor && !anchor.contains(e.target as Node)) onclose()
  }

  function onKeyDown(e: KeyboardEvent) {
    if (!open || e.key !== 'Escape') return
    e.preventDefault()
    e.stopPropagation()
    onclose()
  }
</script>

<svelte:window onpointerdown={onPointerDown} onkeydowncapture={onKeyDown} />

{#if open}
  <div
    bind:this={el}
    class="popover glass"
    class:end={align === 'end'}
    role="menu"
    aria-label={label}
    style:width="{width}px"
    in:popIn
    out:fadeOut
  >
    {@render children()}
  </div>
{/if}

<style>
  .popover {
    position: absolute;
    top: calc(100% + 4px);
    inset-inline-start: 0;
    max-width: calc(100vw - 16px);
    max-height: calc(100vh - var(--menubar-h) - 12px);
    overflow-y: auto;
    z-index: 100;
    padding: 6px;
    border-radius: var(--menu-radius);
    background: var(--glass-bg-menu);
    font-size: var(--text-md);
    color: var(--fg);
    transform-origin: top left;
  }

  .end {
    inset-inline-start: auto;
    inset-inline-end: 0;
    transform-origin: top right;
  }

  :global([dir='rtl']) .popover {
    transform-origin: top right;
  }

  :global([dir='rtl']) .end {
    transform-origin: top left;
  }

  /* On a phone the panel opens over busy widgets: opaque enough to read. */
  :global([data-phone]) .popover {
    background: linear-gradient(var(--content-bg), var(--content-bg)), var(--wallpaper-base);
  }
</style>
