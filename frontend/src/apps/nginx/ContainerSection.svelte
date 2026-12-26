<script lang="ts">
  import type { Container } from '../../lib/api/docker'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { DOCKER_SIZE, openSelected } from '../../lib/wm/intents.svelte'

  // The top of the sidebar when the server has no nginx of its own and
  // nginx runs in containers (#370): which one the app manages, picked like
  // a source, with a way to the container in Docker.
  interface Props {
    serverID: string
    /** The running nginx containers, from nginxContainers. */
    containers: Container[]
    /** The one managed now. */
    current: string | null
    onpick: (name: string) => void
    /**
     * Shows the install command after all: an nginx container that does not
     * hold ports 80 and 443, such as one serving PHP behind another proxy,
     * leaves room for an nginx on the server.
     */
    oninstall: () => void
  }

  let { serverID, containers, current, onpick, oninstall }: Props = $props()

  const n = t.nginx.container

  function open(name: string) {
    openSelected('docker', serverID, name, { title: t.apps.docker, size: DOCKER_SIZE })
  }
</script>

<span class="group">{n.section(containers.length)}</span>
{#each containers as c (c.id)}
  <div class="row" class:active={c.name === current}>
    <button
      type="button"
      class="pick"
      aria-current={c.name === current ? 'true' : undefined}
      aria-label={c.name}
      title={c.image}
      onclick={() => onpick(c.name)}
    >
      <Icon name="docker" size={16} />
      <span class="text">
        <span class="name">{c.name}</span>
        <small>{c.image}</small>
      </span>
    </button>
    <button
      type="button"
      class="open"
      aria-label={n.open}
      title={n.open}
      onclick={() => open(c.name)}
    >
      <Icon name="link" size={13} />
    </button>
  </div>
{/each}
<button type="button" class="install" onclick={oninstall}>{n.installAnyway}</button>

<style>
  /* Matches FilterShell's sidebar groups and items. */
  .group {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-subtle);
    padding: 6px 8px 4px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .row {
    display: flex;
    align-items: center;
    border-radius: var(--control-radius);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .row:hover:not(.active) {
    background: var(--row-hover);
  }

  .row.active {
    background: var(--sidebar-active);
  }

  .pick {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 4px 5px 8px;
    text-align: start;
    border: 0;
    background: none;
    color: inherit;
  }

  .pick :global(svg) {
    color: var(--accent);
    flex-shrink: 0;
  }

  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .name,
  small {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .open {
    flex-shrink: 0;
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    margin-inline-end: 4px;
    border: 0;
    border-radius: var(--control-radius);
    background: none;
    color: var(--fg-muted);
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .row:hover .open,
  .row.active .open,
  .open:focus-visible {
    opacity: 1;
  }

  .open:hover {
    color: var(--fg);
    background: var(--row-hover);
  }

  .install {
    margin: 2px 0 10px;
    padding: 2px 8px;
    border: 0;
    background: none;
    text-align: start;
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .install:hover {
    color: var(--accent);
    text-decoration: underline;
  }

  /* Narrow window: the sidebar is a rail of icons, as in FilterShell. */
  @container window (max-width: 560px) {
    .group,
    .text,
    .open,
    .install {
      display: none;
    }

    .pick {
      justify-content: center;
      padding: 5px 8px;
    }
  }

  /* A narrow phone draws the sidebar as a row of chips (FilterShell): no
     heading, the picks as chips like the filters beside them. */
  :global([data-phone]:not([data-wide])) .group {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .pick {
    flex: none;
    min-height: 40px;
    padding: 7px 14px;
    border-radius: 999px;
    background: var(--fill-soft);
  }
</style>
