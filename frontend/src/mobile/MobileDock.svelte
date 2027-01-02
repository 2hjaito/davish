<script lang="ts">
  import { apps } from '../apps/registry'
  import type { AppId } from '../apps/types'
  import { t } from '../lib/i18n'
  import { servers } from '../lib/stores/servers.svelte'
  import AppTile from './AppTile.svelte'
  import { dockChoice } from './dockChoice.svelte'
  import { appsFor } from './home'
  import { arrange } from './arrange.svelte'

  interface Props {
    serverID: string
    onopen: (id: AppId) => void
  }

  let { serverID, onopen }: Props = $props()

  const docked = $derived(
    appsFor(
      apps,
      dockChoice.ids,
      servers.platformOf(serverID),
      servers.protocolOf(serverID),
      servers.kindOf(serverID),
    ),
  )
</script>

<!-- An iPhone's Dock: four icons on one floating pane of glass, no labels,
     no running dots. While the home screen is arranged an icon dragged onto
     one of these takes its place, and one of these dragged onto the home
     screen changes places with the app it lands on (HomeScreen). -->
{#if docked.length > 0}
  <nav class="dock glass" class:editing={arrange.editing} aria-label={t.dock.label}>
    {#each docked as app (app.id)}
      <button
        aria-label={app.label}
        data-dock-slot={dockChoice.ids.indexOf(app.id)}
        data-app={app.id}
        class:lifted={arrange.drag?.id === app.id}
        onpointerdown={(e) => {
          if (arrange.editing && e.isPrimary)
            arrange.drag = { id: app.id, from: 'dock', x: e.clientX, y: e.clientY }
        }}
        onclick={() => !arrange.editing && onopen(app.id)}
      >
        <AppTile id={app.id} />
      </button>
    {/each}
  </nav>
{/if}

<style>
  .dock {
    position: absolute;
    left: 12px;
    right: 12px;
    bottom: calc(var(--sab) + 12px);
    height: 90px;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    justify-content: space-around;
    padding: 0 8px;
    border-radius: 34px;
    z-index: 5;
  }

  button {
    padding: 0;
    border: 0;
    background: none;
    line-height: 0;
    -webkit-tap-highlight-color: transparent;
    transition: transform var(--dur-fast) var(--ease-out);
  }

  button:active {
    transform: scale(0.94);
  }

  .editing button {
    animation: jiggle 0.3s ease-in-out infinite alternate;
  }

  .editing button:nth-child(even) {
    animation-delay: -0.15s;
  }

  @keyframes jiggle {
    from {
      rotate: -1.5deg;
    }
    to {
      rotate: 1.5deg;
    }
  }

  button.lifted {
    opacity: 0.25;
  }

  /* A phone on its side is short: a lower Dock, smaller icons. */
  @media (max-height: 500px) {
    .dock {
      height: 64px;
      bottom: calc(var(--sab) + 8px);
    }

    button {
      transform: scale(0.72);
    }

    button:active {
      transform: scale(0.68);
    }
  }
</style>
