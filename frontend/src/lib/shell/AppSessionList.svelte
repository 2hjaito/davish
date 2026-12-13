<script lang="ts">
  // The sessions of a Tabby config or a Voltius export, to pick from in the
  // import dialog (#355). Rows are picked by the app's own id: names may
  // repeat across groups.
  import type { SvelteSet } from 'svelte/reactivity'
  import type { AppListing } from '../api/servers'
  import { t } from '../i18n'
  import { noteText, skipText } from './appimport'
  import { address } from './inventory'

  interface Props {
    listing: AppListing
    /** The ids picked; only sessions not saved yet. */
    picked: SvelteSet<string>
    /** The app's name, for the note on a key it keeps. */
    app: string
  }

  let { listing, picked, app }: Props = $props()

  const d = t.importDialog
  const free = $derived(listing.sessions.filter((s) => !s.exists))
</script>

{#if listing.sessions.length > 0}
  <label class="row all">
    <input
      type="checkbox"
      checked={free.length > 0 && free.every((s) => picked.has(s.id))}
      disabled={free.length === 0}
      onchange={(e) => {
        picked.clear()
        if (e.currentTarget.checked) for (const s of free) picked.add(s.id)
      }}
    />
    <span>{d.selectAll}</span>
  </label>
  <ul class="list">
    {#each listing.sessions as s (s.id)}
      <li>
        <label class="row" class:exists={s.exists}>
          <input
            type="checkbox"
            disabled={s.exists}
            checked={s.exists || picked.has(s.id)}
            onchange={(e) => {
              if (e.currentTarget.checked) picked.add(s.id)
              else picked.delete(s.id)
            }}
          />
          <span class="name">{s.name}</span>
          {#if s.group}<span class="group" title={s.group}>{s.group}</span>{/if}
          <span class="addr mono">{address(s)}</span>
          {#if s.exists}
            <span class="tag">{d.exists}</span>
          {:else if s.via}
            <span class="tag">{d.via(s.via)}</span>
          {/if}
          {#if s.proxyCommand}
            <span class="tag">{d.proxy}</span>
          {/if}
          {#if s.passwordImported && !s.exists}
            <span class="tag">{d.passwordTag}</span>
          {/if}
        </label>
        {#each s.notes ?? [] as n (n)}
          <p class="note">{noteText(n, app)}</p>
        {/each}
      </li>
    {/each}
  </ul>
  {#if free.some((s) => s.via)}
    <p class="muted">{d.jumpNote}</p>
  {/if}
{/if}
{#if listing.skipped.length > 0}
  <details class="skipped">
    <summary>{d.skipped(listing.skipped.length)}</summary>
    <ul>
      <!-- Names may repeat across groups. -->
      {#each listing.skipped as s, i (i)}
        <li><span class="name">{s.name}</span> · {skipText(s)}</li>
      {/each}
    </ul>
  </details>
{/if}

<style>
  /* The rows of ImportDialog.svelte's other tabs; scoped styles do not cross components. */
  .muted {
    margin: 0 0 10px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .list {
    list-style: none;
    margin: 0 0 10px;
    padding: 4px;
    max-height: 300px;
    overflow: auto;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 6px;
    font-size: var(--text-sm);
  }

  .all {
    padding-inline: 10px;
  }

  .exists {
    opacity: 0.55;
  }

  .name {
    font-weight: 600;
  }

  .group {
    max-width: 30%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .addr {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
  }

  .tag {
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .note {
    margin: -3px 0 4px 30px;
    font-size: var(--text-xs);
    color: var(--warn);
  }

  .skipped {
    margin-bottom: 10px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .skipped summary {
    cursor: pointer;
  }

  .skipped ul {
    margin: 6px 0 0;
    padding-left: 18px;
  }

  .skipped li {
    padding: 2px 0;
  }
</style>
