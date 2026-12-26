<script lang="ts">
  import type { WebKind } from '../../lib/api/nginx'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { techIcons } from '../../lib/ui/techIcons'

  // The top of the sidebar when the server has more than one web server
  // (#278): which one the app shows, picked like a source.
  interface Props {
    kinds: WebKind[]
    current: WebKind
    onpick: (kind: WebKind) => void
  }

  let { kinds, current, onpick }: Props = $props()
</script>

<span class="group">{t.nginx.kinds.section}</span>
{#each kinds as k (k)}
  <button
    type="button"
    class="pick"
    class:active={k === current}
    aria-current={k === current ? 'true' : undefined}
    aria-label={t.nginx.kinds[k]}
    title={t.nginx.kinds[k]}
    onclick={() => onpick(k)}
  >
    <!-- Each web server's own mark; LiteSpeed has none in the set. -->
    {#if k !== 'litespeed'}
      <span class="logo" style:color={techIcons[k].color ?? undefined}
        ><Icon def={techIcons[k]} size={16} /></span
      >
    {:else}
      <Icon name="globe2" size={16} />
    {/if}
    <span class="name">{t.nginx.kinds[k]}</span>
  </button>
{/each}
<span class="gap"></span>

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

  .pick {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 8px;
    text-align: start;
    border: 0;
    border-radius: var(--control-radius);
    background: none;
    color: inherit;
    transition: background var(--dur-fast) var(--ease-out);
  }

  .pick:hover:not(.active) {
    background: var(--row-hover);
  }

  .pick.active {
    background: var(--sidebar-active);
  }

  .logo {
    display: flex;
    line-height: 0;
  }

  .pick > :global(svg) {
    color: var(--accent);
    flex-shrink: 0;
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .gap {
    height: 8px;
  }

  /* Narrow window: the sidebar is a rail of icons, as in FilterShell. */
  @container window (max-width: 560px) {
    .group,
    .name {
      display: none;
    }

    .pick {
      justify-content: center;
    }
  }

  /* A narrow phone draws the sidebar as a row of chips (FilterShell): no
     heading, the picks as chips like the filters beside them. */
  :global([data-phone]:not([data-wide])) .group,
  :global([data-phone]:not([data-wide])) .gap {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .pick {
    flex: none;
    min-height: 40px;
    padding: 7px 14px;
    border-radius: 999px;
    background: var(--fill-soft);
  }

  :global([data-phone]:not([data-wide])) .pick.active {
    background: var(--sidebar-active);
  }
</style>
