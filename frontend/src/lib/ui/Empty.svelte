<script lang="ts">
  import Icon from './Icon.svelte'
  import type { IconDef, IconName } from './icons'

  interface Props {
    /** A built-in icon, or a mark from another generated set (brandIcons). */
    icon: IconName | IconDef
    title: string
    hint?: string
  }

  let { icon, title, hint = '' }: Props = $props()
</script>

<div class="empty">
  {#if typeof icon === 'string'}
    <Icon name={icon} size={28} strokeWidth={1.6} />
  {:else}
    <Icon def={icon} size={28} strokeWidth={1.6} />
  {/if}
  <strong>{title}</strong>
  {#if hint}<span>{hint}</span>{/if}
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
</style>
