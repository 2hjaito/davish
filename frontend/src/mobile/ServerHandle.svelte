<script lang="ts">
  // The edge of the servers drawer, as the desktop rail's tab (#590), on
  // every screen: the home screen, and over any app, so a server is one
  // swipe away wherever the person is. Its warm dot: another server has a
  // warning or an error unread.
  import { t } from '../lib/i18n'
  import { notifications } from '../lib/stores/notifications.svelte'
  import Icon from '../lib/ui/Icon.svelte'

  interface Props {
    serverID: string
    /** Over an app: lower, clear of its header and its row of filters. */
    inApp: boolean
    onopen: () => void
  }

  let { serverID, inApp, onopen }: Props = $props()

  const alert = $derived(
    notifications.list.some((n) => n.serverID && n.serverID !== serverID && n.level !== 'info'),
  )
</script>

<button
  class="handle glass"
  class:in-app={inApp}
  aria-label={t.mobile.openServers}
  onclick={onopen}
>
  <Icon name="chevronRight" size={14} />
  {#if alert}<span class="alert"></span>{/if}
</button>

<style>
  .handle {
    position: absolute;
    top: calc(var(--sat) + 76px);
    left: 0;
    width: 24px;
    height: 56px;
    padding: 0;
    border-left: 0;
    border-radius: 0 14px 14px 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--fg-muted);
    z-index: 20;
  }

  .handle.in-app {
    top: 50%;
    width: 18px;
    height: 48px;
    opacity: 0.85;
  }

  .alert {
    position: absolute;
    top: 7px;
    right: 5px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }
</style>
