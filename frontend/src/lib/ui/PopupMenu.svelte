<script lang="ts" module>
  export interface Action {
    label: string
    run: () => void
    disabled?: boolean
    danger?: boolean
    /** Shown on hover. A disabled item still needs it, so the reason is readable. */
    title?: string
    /** The shortcut, shown in a column on the right (Ctrl+Shift+P). */
    keys?: string
  }
</script>

<script lang="ts">
  import { portal } from './portal'

  // A menu at a point of the screen, moved to <body> so that nothing clips
  // it: the ⋮ button's menu and every right-click menu.
  interface Props {
    x: number
    y: number
    label: string
    /** null is a divider. */
    actions: readonly (Action | null)[]
    onclose: () => void
    /** The button that opened the menu, which handles its own presses. */
    anchor?: HTMLElement
    /** Hangs to the left of x, as under a button at the right edge. */
    alignRight?: boolean
    /** Opens above y; by default it does when it would leave the window. */
    up?: boolean
    /** Stacking order, for a menu over a layer above the windows (Launchpad). */
    zIndex?: number
  }

  let { x, y, label, actions, onclose, anchor, alignRight = false, up, zIndex }: Props = $props()

  let menu = $state<HTMLElement>()
  let width = $state(0)
  let height = $state(0)

  const left = $derived(alignRight || x + width > window.innerWidth)
  const above = $derived(up ?? y + height > window.innerHeight)

  $effect(() => {
    requestAnimationFrame(() => menu?.querySelector<HTMLElement>('button:not(:disabled)')?.focus())
  })

  function run(a: Action) {
    a.run()
    onclose()
  }

  function onPointer(e: PointerEvent) {
    if (!menu?.contains(e.target as Node) && !anchor?.contains(e.target as Node)) onclose()
  }
</script>

<svelte:window
  onpointerdown={onPointer}
  onkeydown={(e) => e.key === 'Escape' && onclose()}
  onblur={onclose}
/>

<div
  bind:this={menu}
  bind:clientWidth={width}
  bind:clientHeight={height}
  use:portal
  class="action-menu glass glass-strong"
  role="menu"
  aria-label={label}
  style:left="{x}px"
  style:top="{y}px"
  style:z-index={zIndex}
  style:translate="{left ? '-100%' : '0'}
  {above ? '-100%' : '0'}"
>
  {#each actions as a, i (i)}
    {#if a === null}
      <div class="divider"></div>
    {:else}
      <span class="tip" title={a.title}>
        <button role="menuitem" class:danger={a.danger} disabled={a.disabled} onclick={() => run(a)}
          >{a.label}{#if a.keys}<kbd>{a.keys}</kbd>{/if}</button
        >
      </span>
    {/if}
  {/each}
</div>

<style>
  .action-menu {
    position: fixed;
    z-index: 3000;
    min-width: 200px;
    padding: 5px;
    border-radius: var(--menu-radius);
    background: var(--glass-bg-menu);
    font-size: var(--text-md);
  }

  .action-menu button {
    display: flex;
    gap: 24px;
    width: 100%;
    padding: 5px 10px;
    border: 0;
    border-radius: var(--item-radius);
    background: transparent;
    text-align: left;
  }

  .action-menu button:hover:not(:disabled),
  .action-menu button:focus-visible {
    background: var(--accent);
    color: var(--fg-on-accent);
    outline: none;
  }

  .action-menu kbd {
    margin-left: auto;
    font: inherit;
    opacity: 0.6;
  }

  /* The button fills the row; pointer-events let the span show the tooltip. */
  .tip {
    display: block;
  }

  .action-menu button:disabled {
    pointer-events: none;
    color: var(--fg-subtle);
  }

  .action-menu button.danger:not(:hover) {
    color: var(--danger);
  }

  .divider {
    height: 1px;
    margin: 4px 8px;
    background: var(--divider);
  }
</style>
