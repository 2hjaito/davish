<script lang="ts">
  // The phone's list of Terminal tabs, from the left over the terminal: pick
  // one, close one, or open a new one. Back, a tap beside it or picking a tab
  // closes it.
  import { t } from '../../../lib/i18n'
  import { fadeOut } from '../../../lib/motion'
  import { claimBack } from '../../../lib/ui/backStack'
  import Icon from '../../../lib/ui/Icon.svelte'
  import type { TabItem } from './types'

  interface Props {
    open: boolean
    items: TabItem[]
    activeId: number
    onpick: (id: number) => void
    onclosetab: (id: number) => void
    onnew: () => void
    onclose: () => void
  }

  let { open, items, activeId, onpick, onclosetab, onnew, onclose }: Props = $props()

  let el = $state<HTMLElement>()
  $effect(() => {
    if (open && el) return claimBack(el, onclose)
  })
</script>

{#if open}
  <!-- The backdrop is a plain tap target; the list is reached by keyboard too. -->
  <div class="scrim" role="presentation" onclick={onclose} out:fadeOut></div>
  <aside bind:this={el} class="drawer glass-dark" aria-label={t.mobile.tabs}>
    <h2>{t.mobile.tabs}</h2>
    <ul role="tablist">
      {#each items as it (it.id)}
        <li class:active={it.id === activeId}>
          <button
            class="pick"
            role="tab"
            aria-selected={it.id === activeId}
            onclick={() => {
              onpick(it.id)
              onclose()
            }}
          >
            <span class="dot {it.tone}"></span>
            <span class="text">
              <span class="path"><span class="ltr">{it.path}</span></span>
              <span class="detail">{it.detail}</span>
            </span>
          </button>
          {#if items.length > 1}
            <button class="x" aria-label={t.terminal.closeTab} onclick={() => onclosetab(it.id)}>
              <Icon name="close" size={16} />
            </button>
          {/if}
        </li>
      {/each}
    </ul>
    <button
      class="new"
      onclick={() => {
        onnew()
        onclose()
      }}
    >
      <Icon name="plus" size={16} />
      {t.terminal.newTab}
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
    width: min(84vw, 340px);
    box-sizing: border-box;
    padding: 16px 12px calc(var(--sab) + 16px);
    border-left: 0;
    border-radius: 0 22px 22px 0;
    display: flex;
    flex-direction: column;
    z-index: 21;
    color: var(--fg-on-dark);
    animation: slide var(--dur-slow) var(--ease-out);
  }

  @keyframes slide {
    from {
      translate: -100% 0;
    }
  }

  h2 {
    margin: 0 8px 8px;
    font-size: var(--text-lg);
    font-weight: 700;
  }

  ul {
    flex: 1;
    min-height: 0;
    margin: 0;
    padding: 0;
    list-style: none;
    overflow-y: auto;
  }

  li {
    display: flex;
    align-items: center;
    border-radius: 14px;
  }

  li.active,
  li:has(.pick:active) {
    background: var(--tab-active-dark);
  }

  .pick {
    flex: 1;
    min-width: 0;
    min-height: 52px;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 6px 8px;
    border: 0;
    background: none;
    color: inherit;
    text-align: start;
    font: inherit;
    -webkit-tap-highlight-color: transparent;
  }

  .dot {
    flex: none;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--fg-on-dark-muted);
    opacity: 0.6;
  }

  .dot.ok {
    background: var(--ok-on-dark);
    opacity: 1;
  }

  .dot.busy {
    background: var(--warn-on-dark);
    opacity: 1;
  }

  .dot.bad {
    background: var(--danger-on-dark);
    opacity: 1;
  }

  .text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .path {
    font: 600 var(--text-md) var(--font-mono);
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    direction: rtl;
    text-align: left;
  }

  .ltr {
    direction: ltr;
    unicode-bidi: isolate;
  }

  .detail {
    font-size: var(--text-sm);
    color: var(--fg-on-dark-muted);
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .x {
    flex: none;
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: 12px;
    background: none;
    color: var(--fg-on-dark-muted);
  }

  .x:active {
    background: var(--tab-active-dark);
  }

  .new {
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
</style>
