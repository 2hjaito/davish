<script lang="ts">
  import Icon from './Icon.svelte'
  import type { IconDef, IconName } from './icons'

  interface Props {
    /** A built-in icon, or a mark from another generated set (brandIcons). */
    icon: IconName | IconDef
    title: string
    hint?: string
    /**
     * The reason in the server's own words, such as what docker said, shown
     * under the hint as it arrived: a failure nobody can name in one sentence
     * is still explained by the command that refused.
     */
    detail?: string
  }

  let { icon, title, hint = '', detail = '' }: Props = $props()
</script>

<div class="empty">
  {#if typeof icon === 'string'}
    <Icon name={icon} size={28} strokeWidth={1.6} />
  {:else}
    <Icon def={icon} size={28} strokeWidth={1.6} />
  {/if}
  <strong>{title}</strong>
  {#if hint}<span>{hint}</span>{/if}
  {#if detail}<code class="detail">{detail}</code>{/if}
</div>

<style>
  .empty {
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

  span {
    max-width: 340px;
    font-size: var(--text-sm);
  }

  /* The server's own words: selectable, so they can be pasted into a report. */
  .detail {
    max-width: 460px;
    padding: 6px 8px;
    border: 1px solid var(--divider-soft);
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    line-height: 1.4;
    text-align: start;
    overflow-wrap: anywhere;
    user-select: text;
  }
</style>
