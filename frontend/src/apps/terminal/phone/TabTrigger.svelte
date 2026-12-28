<script lang="ts">
  // In the phone's Terminal toolbar: the open tab's folder and how many tabs
  // there are. A tap opens the drawer that lists them; there is no edge swipe
  // for it, since the left edge is Back and the server handle.
  import { t } from '../../../lib/i18n'
  import Icon from '../../../lib/ui/Icon.svelte'

  interface Props {
    path: string
    count: number
    onopen: () => void
  }

  let { path, count, onopen }: Props = $props()
</script>

<button
  class="current"
  aria-haspopup="dialog"
  aria-label={t.mobile.showTabs(count)}
  onclick={onopen}
>
  <Icon name="list" size={18} />
  <!-- The end of a long folder shows; the inner span keeps its order. -->
  <span class="path"><span class="ltr">{path}</span></span>
  {#if count > 1}<span class="count">{count}</span>{/if}
</button>

<style>
  .current {
    flex: 1 1 0;
    min-width: 0;
    height: 40px;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--control-radius);
    background: var(--tab-active-dark);
    color: var(--fg-on-dark);
    font: 500 var(--text-md) var(--font-mono);
    text-align: start;
    -webkit-tap-highlight-color: transparent;
  }

  .path {
    flex: 1;
    min-width: 0;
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

  .count {
    flex: none;
    min-width: 22px;
    padding: 1px 7px;
    border-radius: 11px;
    background: var(--tab-hover-dark);
    font: 600 var(--text-xs) var(--font-ui);
    text-align: center;
  }
</style>
