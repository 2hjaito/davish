<script lang="ts">
  import type { Container } from '../../lib/api/docker'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { DOCKER_SIZE, openSelected } from '../../lib/wm/intents.svelte'

  // What the Nginx app shows instead of the install command when the server
  // has no nginx of its own but runs it in a container (#370): installing
  // one would start a second nginx competing for ports 80 and 443.
  interface Props {
    serverID: string
    /** The running nginx containers, from nginxContainers. */
    containers: Container[]
    /** Looks again, e.g. after nginx was installed on the server. */
    onretry: () => void
    /**
     * Shows the install command after all: an nginx container that does not
     * hold ports 80 and 443, such as one serving PHP behind another proxy,
     * leaves room for an nginx on the server.
     */
    oninstall: () => void
  }

  let { serverID, containers, onretry, oninstall }: Props = $props()

  const n = t.nginx.container

  function open(name: string) {
    openSelected('docker', serverID, name, { title: t.apps.docker, size: DOCKER_SIZE })
  }
</script>

<div class="container">
  <Icon name="globe2" size={28} strokeWidth={1.6} />
  <strong>{n.title(containers.length)}</strong>
  <span class="hint">{n.body}</span>

  <ul>
    {#each containers as c (c.id)}
      <li>
        <Icon name="docker" size={16} />
        <span class="name">
          <span class="title">{c.name}</span>
          <span class="image" title={c.image}>{c.image}</span>
        </span>
        <button type="button" class="btn" onclick={() => open(c.name)}>{n.open}</button>
      </li>
    {/each}
  </ul>

  <button type="button" class="btn" onclick={onretry}>{t.install.check}</button>
  <button type="button" class="link" onclick={oninstall}>{n.installAnyway}</button>
</div>

<style>
  .container {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 6px;
    min-height: 200px;
    padding: 24px;
    text-align: center;
    color: var(--fg-subtle);
  }

  strong {
    font-size: var(--text-md);
    color: var(--fg-muted);
  }

  .hint {
    max-width: 380px;
    font-size: var(--text-sm);
  }

  ul {
    width: min(460px, 100%);
    margin: 10px 0 6px;
    padding: 0;
    list-style: none;
    text-align: left;
    color: var(--fg);
  }

  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 0;
  }

  li + li {
    border-top: 1px solid var(--divider-soft);
  }

  li > :global(svg) {
    flex-shrink: 0;
    color: var(--fg-muted);
  }

  .name {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .title {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .image {
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .btn {
    flex-shrink: 0;
    color: var(--fg);
  }

  .link {
    margin-top: 4px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--text-sm);
    color: var(--accent);
    cursor: pointer;
  }
</style>
