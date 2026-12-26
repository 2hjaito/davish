<script lang="ts">
  import type { AppId } from '../apps/types'
  import AppIcon from '../lib/ui/AppIcon.svelte'

  interface Props {
    id: AppId
    size?: number
  }

  let { id, size = 60 }: Props = $props()
</script>

<!-- The desktop artwork with the finish the desktop Dock gives it (sheen,
     edge, shadow), on the rounder corners of a phone's icon. -->
<span class="tile" style:--size="{size}px"><AppIcon {id} {size} /></span>

<style>
  .tile {
    position: relative;
    display: block;
    width: var(--size);
    height: var(--size);
    border-radius: calc(var(--size) * 0.23);
    overflow: hidden;
    box-shadow: var(--tile-shadow);
    line-height: 0;
  }

  .tile :global(svg) {
    width: 100%;
    height: 100%;
  }

  .tile::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    background: var(--tile-sheen);
    box-shadow: var(--tile-edge);
    pointer-events: none;
  }
</style>
