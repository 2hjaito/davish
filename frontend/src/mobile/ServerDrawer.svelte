<script lang="ts">
  import { t } from '../lib/i18n'
  import { railDot } from '../lib/servers/rail'
  import { displayOrder } from '../lib/shell/groups'
  import { notifications } from '../lib/stores/notifications.svelte'
  import { servers } from '../lib/stores/servers.svelte'
  import { ui } from '../lib/stores/ui.svelte'
  import Icon from '../lib/ui/Icon.svelte'
  import OsIcon from '../lib/ui/OsIcon.svelte'
  import { fadeOut } from '../lib/motion'

  interface Props {
    open: boolean
    onclose: () => void
    /** After a server is picked, with its id. */
    onpicked?: (id: string) => void
  }

  let { open, onclose, onpicked }: Props = $props()

  // The desktop server menu's order and dots (lib/servers/rail).
  const list = $derived(displayOrder(servers.list))
  const alerts = $derived(
    new Set(
      notifications.list.flatMap((n) => (n.serverID && n.level !== 'info' ? [n.serverID] : [])),
    ),
  )

  function pick(id: string) {
    servers.select(id)
    onpicked?.(id)
    onclose()
  }

  function add() {
    onclose()
    ui.addServer()
  }

  function scan() {
    onclose()
    ui.scanServers = true
  }
</script>

{#if open}
  <!-- The backdrop is a plain tap target; the list itself is reached by keyboard too. -->
  <div class="scrim" role="presentation" onclick={onclose} out:fadeOut></div>
  <aside class="drawer glass glass-strong" aria-label={t.mobile.servers}>
    <h2>{t.mobile.servers}</h2>
    <ul>
      {#each list as s (s.id)}
        {@const dot = railDot(s, servers.activeId, alerts)}
        <li>
          <button class:active={dot.active} onclick={() => pick(s.id)}>
            <!-- The state as one dot on the logo's corner, as a contact's
                 presence: one color, an unread warning turns it amber. -->
            <span class="mark">
              <OsIcon distro={s.distro} size={40} tile />
              <span class="dot {dot.alert && dot.tone === 'ok' ? 'busy' : dot.tone}"></span>
            </span>
            <span class="text">
              <span class="name">{s.name}</span>
              <span class="host">{s.user}@{s.host}</span>
            </span>
          </button>
        </li>
      {/each}
    </ul>
    <button class="add" onclick={add}>
      <Icon name="plus" size={14} />
      {t.menu.addServer}
    </button>
    <button class="add second" onclick={scan}>
      <Icon name="camera" size={14} />
      {t.mobile.scanTitle}
    </button>
  </aside>
{/if}

<style>
  .scrim {
    position: absolute;
    inset: 0;
    background: var(--overlay);
    z-index: 20;
  }

  .drawer {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    width: min(82vw, 340px);
    box-sizing: border-box;
    padding: calc(var(--sat) + 18px) 12px calc(var(--sab) + 16px);
    border-left: 0;
    border-radius: 0 26px 26px 0;
    display: flex;
    flex-direction: column;
    z-index: 21;
    color: var(--fg);
    animation: slide var(--dur-slow) var(--ease-out);
  }

  @keyframes slide {
    from {
      translate: -100% 0;
    }
  }

  h2 {
    margin: 0 8px 12px;
    font-size: 22px;
    font-weight: 700;
  }

  ul {
    flex: 1;
    margin: 0;
    padding: 0;
    list-style: none;
    overflow-y: auto;
  }

  li button {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px;
    border: 0;
    border-radius: 14px;
    background: none;
    color: inherit;
    text-align: start;
    font: inherit;
    -webkit-tap-highlight-color: transparent;
  }

  li button.active,
  li button:active {
    background: var(--accent-soft);
  }

  .mark {
    flex: none;
    line-height: 0;
    border-radius: 10px;
    box-shadow: var(--tile-shadow);
  }

  .text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .name {
    font-weight: 600;
    font-size: var(--text-lg);
  }

  .host {
    font-size: var(--text-sm);
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .mark {
    position: relative;
  }

  .dot {
    position: absolute;
    right: -3px;
    bottom: -3px;
    width: 13px;
    height: 13px;
    border-radius: 50%;
    border: 2.5px solid var(--glass-bg-strong);
    background: var(--offline);
  }

  .dot.ok {
    background: var(--ok);
  }

  .dot.bad {
    background: var(--danger);
  }

  .dot.busy {
    background: var(--warn);
  }

  .add {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: 44px;
    margin-top: 10px;
    border: 0;
    border-radius: 14px;
    background: var(--accent);
    color: var(--fg-on-accent);
    font: 600 var(--text-lg) var(--font-ui);
  }

  /* The other way in, under the main one: a plain button. */
  .add.second {
    margin-top: 8px;
    background: var(--fill-soft);
    color: var(--fg);
    font-weight: 500;
  }
</style>
