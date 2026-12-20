<script lang="ts">
  import type { Component } from 'svelte'

  import type { AppId } from '../../apps/types'
  import { t } from '../i18n'
  import type { WindowSwitcher } from './switcher.svelte'

  interface Props {
    sw: WindowSwitcher
    /** The Dock's AppIcon, handed in so it stays in the first screen's chunk. */
    icon: Component<{ id: AppId; size?: number }>
  }

  let { sw, icon: AppIcon }: Props = $props()

  const items = $derived(sw.windows)
  const chosen = $derived(items[sw.index])
</script>

<!-- Keys drive it (Tab to move, letting go to choose); a click picks too.
     Moving the pointer, not its resting place, chooses a tile. -->
<div class="panel glass glass-strong" role="listbox" aria-label={t.menu.openWindows}>
  <div class="tiles">
    {#each items as w, i (w.id)}
      <button
        type="button"
        class="tile"
        class:active={i === sw.index}
        class:minimized={w.minimized}
        role="option"
        aria-selected={i === sw.index}
        title={w.title}
        tabindex="-1"
        onpointermove={() => (sw.index = i)}
        onclick={() => sw.pick(i)}
      >
        <AppIcon id={w.appId as AppId} size={56} />
      </button>
    {/each}
  </div>
  <div class="title">{chosen?.title ?? ''}</div>
</div>

<style>
  .panel {
    position: fixed;
    top: 38%;
    left: 50%;
    z-index: 9000;
    translate: -50% -50%;
    max-width: calc(100vw - 40px);
    padding: 14px 14px 10px;
    border-radius: var(--menu-radius);
    animation: pop var(--dur) var(--ease-out);
  }

  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.97);
    }
  }

  .tiles {
    display: flex;
    gap: 6px;
    overflow-x: auto;
  }

  .tile {
    flex: none;
    display: grid;
    place-items: center;
    width: 76px;
    height: 76px;
    padding: 0;
    border: 0;
    border-radius: var(--dock-tile-radius);
    background: transparent;
    cursor: default;
    transition: background var(--dur-fast);
  }

  .tile.active {
    background: var(--accent-soft);
  }

  .tile.minimized :global(svg) {
    opacity: 0.55;
  }

  .title {
    max-width: 480px;
    margin: 8px auto 0;
    overflow: hidden;
    font-size: 13px;
    font-weight: 600;
    text-align: center;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
