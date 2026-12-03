<script lang="ts">
  import { getApp } from '../../apps/registry'
  import { hasRuntime, quit } from '../api/runtime'
  import { t } from '../i18n'
  import { bindings } from '../keys/bindings.svelte'
  import { servers } from '../stores/servers.svelte'
  import { appLock } from '../stores/lock.svelte'
  import { sleep } from '../stores/sleep.svelte'
  import { ui } from '../stores/ui.svelte'
  import { updates } from '../stores/updates.svelte'
  import Icon from '../ui/Icon.svelte'
  import { openAudit } from '../wm/intents.svelte'
  import { wm } from '../wm/windowManager.svelte'
  import { isMac, shortcut } from './platform'
  import Popover from './Popover.svelte'

  let open = $state(false)

  function run(action: () => void) {
    open = false
    action()
  }

  function openSettings() {
    const app = getApp('settings')
    if (app) wm.openOrFocus(app.id, servers.activeId, { title: app.label, size: app.size })
  }
</script>

<!-- The keys bound to a command now, or nothing while it has none. -->
{#snippet key(command: string)}
  {@const label = bindings.label(command)}
  {#if label}<span class="key" dir="ltr">{label}</span>{/if}
{/snippet}

<div class="anchor">
  <button
    class="mbtn icon"
    aria-label={t.menubar.system}
    aria-haspopup="menu"
    aria-expanded={open}
    onclick={() => (open = !open)}
  >
    <Icon name="server" size={16} />
    <span class="name">{t.app.name}</span>
  </button>

  <Popover {open} onclose={() => (open = false)} label={t.menubar.system} width={240}>
    <button role="menuitem" class="item" onclick={() => run(() => (ui.spotlight = true))}>
      <Icon name="search" size={15} />
      <span class="text">{t.system.search}</span>
      {@render key('global.spotlight')}
    </button>
    <button role="menuitem" class="item" onclick={() => run(openSettings)}>
      <Icon name="settings" size={15} />
      <span class="text">{t.system.settings}</span>
      {@render key('global.settings')}
    </button>
    <button role="menuitem" class="item" onclick={() => run(() => openAudit(servers.activeId))}>
      <Icon name="list" size={15} />
      <span class="text">{t.system.audit}</span>
    </button>
    <button
      role="menuitem"
      class="item"
      disabled={!hasRuntime}
      onclick={() => run(() => void updates.check(true))}
    >
      <Icon name="download" size={15} />
      <span class="text">{t.update.check}</span>
    </button>
    <div class="divider"></div>
    {#if appLock.state.enabled}
      <button role="menuitem" class="item" onclick={() => run(() => appLock.lock())}>
        <Icon name="lock" size={15} />
        <span class="text">{t.system.lock}</span>
        {@render key('global.lock')}
      </button>
    {/if}
    <button role="menuitem" class="item" onclick={() => run(() => sleep.start())}>
      <Icon name="moon" size={15} />
      <span class="text">{t.system.sleep}</span>
    </button>
    <div class="divider"></div>
    <button role="menuitem" class="item" disabled={!hasRuntime} onclick={() => run(quit)}>
      <Icon name="power" size={15} />
      <span class="text">{t.system.quit}</span>
      <!-- The native App menu's ⌘Q, which no binding changes. -->
      {#if isMac}<span class="key" dir="ltr">{shortcut('Q')}</span>{/if}
    </button>
  </Popover>
</div>

<style>
  .anchor {
    position: relative;
  }

  .icon {
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 2px 8px;
  }

  /* The app's own name, bold like the frontmost app on the macOS menu bar. */
  .name {
    font-weight: 700;
  }

  .item {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 10px;
    border: 0;
    border-radius: var(--item-radius);
    background: transparent;
    text-align: start;
    transition: background var(--dur-fast) var(--ease-out);
  }

  .item:hover:not(:disabled) {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .item:disabled {
    color: var(--fg-subtle);
  }

  .text {
    flex: 1;
  }

  .key {
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .item:hover:not(:disabled) .key {
    color: inherit;
    opacity: 0.85;
  }

  .divider {
    height: 1px;
    background: var(--divider);
    margin: 5px 8px;
  }
</style>
