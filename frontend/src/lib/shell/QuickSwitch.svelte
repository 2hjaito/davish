<script lang="ts">
  import { getApp } from '../../apps/registry'
  import { t } from '../i18n'
  import { servers } from '../stores/servers.svelte'
  import Icon from '../ui/Icon.svelte'
  import { portal } from '../ui/portal'
  import { wm } from '../wm/windowManager.svelte'
  import { lastAppOf, rankServers } from '../servers/quickSwitch'

  interface Props {
    open: boolean
    onclose: () => void
  }

  let { open, onclose }: Props = $props()

  let query = $state('')
  let index = $state(0)
  let input = $state<HTMLInputElement>()
  const listId = $props.id()

  // The server menu's order, so ↑↓ walks the list the menu shows.
  const items = $derived(rankServers(servers.list, query))

  $effect(() => {
    if (!open) return
    query = ''
    index = 0
    requestAnimationFrame(() => input?.focus())
  })

  /**
   * Switches to the server and puts its last app in front, as the issue asks:
   * one keystroke instead of a menu, a click and a second click on the new
   * desktop.
   */
  function choose(id: string | undefined) {
    const server = items.find((s) => s.id === id)
    if (!server) return
    onclose()
    servers.select(server.id)
    const app = lastAppOf(wm.layoutOf(server.id))
    const def = app ? getApp(app) : undefined
    if (def) wm.openOrFocus(def.id, server.id, { title: def.label, size: def.size })
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      onclose()
    } else if (e.key === 'ArrowDown') {
      e.preventDefault()
      index = Math.min(items.length - 1, index + 1)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      index = Math.max(0, index - 1)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      choose(items[index]?.id)
    }
  }
</script>

{#if open}
  <!-- The backdrop only closes; every choice has a key. -->
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="backdrop" use:portal onclick={onclose}>
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      class="panel glass glass-strong"
      role="dialog"
      aria-label={t.servers.switch.label}
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
    >
      <div class="searchbox">
        <Icon name="search" size={18} strokeWidth={2.2} />
        <input
          bind:this={input}
          bind:value={query}
          {onkeydown}
          type="text"
          role="combobox"
          aria-expanded="true"
          aria-controls="{listId}-list"
          aria-activedescendant={items[index] ? `${listId}-${index}` : undefined}
          placeholder={t.servers.switch.placeholder}
          spellcheck="false"
          autocomplete="off"
        />
      </div>
      {#if items.length > 0}
        <ul id="{listId}-list" role="listbox" aria-label={t.servers.switch.label}>
          {#each items as server, i (server.id)}
            <li
              id="{listId}-{i}"
              role="option"
              aria-selected={i === index}
              class:active={i === index}
              onpointermove={() => (index = i)}
              onclick={() => choose(server.id)}
            >
              <span
                class="state"
                class:on={server.state === 'connected'}
                class:bad={server.state === 'failed'}
              ></span>
              <span class="label">{server.name}</span>
              <span class="host">{server.user}@{server.host}</span>
              {#if server.tag}<span class="tag">{server.tag}</span>{/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p class="none">{t.servers.switch.none}</p>
      {/if}
      <p class="hint">{t.servers.switch.hint}</p>
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 9000;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding-top: 16vh;
    background: var(--overlay);
  }

  .panel {
    width: min(560px, calc(100vw - 40px));
    max-height: 64vh;
    display: flex;
    flex-direction: column;
    border-radius: var(--menu-radius);
    overflow: hidden;
    animation: pop var(--dur) var(--ease-out);
  }

  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.97) translateY(-4px);
    }
  }

  .searchbox {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 16px;
    color: var(--fg-muted);
    border-bottom: 1px solid var(--divider-soft);
  }

  .searchbox input {
    flex: 1;
    border: 0;
    background: transparent;
    color: var(--fg);
    font: inherit;
    font-size: 15px;
    outline: none;
  }

  ul {
    margin: 0;
    padding: 6px;
    list-style: none;
    overflow-y: auto;
  }

  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border-radius: var(--item-radius);
    cursor: default;
  }

  li.active {
    background: var(--selection);
  }

  .state {
    width: 8px;
    height: 8px;
    flex: none;
    border-radius: 50%;
    background: var(--fg-faint);
  }

  .state.on {
    background: var(--ok);
  }

  .state.bad {
    background: var(--danger);
  }

  .label {
    font-weight: 550;
    color: var(--fg);
  }

  .host {
    color: var(--fg-muted);
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .tag {
    margin-left: auto;
    padding: 1px 6px;
    border-radius: 6px;
    background: var(--chip);
    color: var(--fg-muted);
    font-size: 11px;
  }

  .none,
  .hint {
    margin: 0;
    padding: 12px 16px;
    color: var(--fg-muted);
    font-size: 12px;
  }

  .hint {
    border-top: 1px solid var(--divider-soft);
  }
</style>
