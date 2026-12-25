<script lang="ts">
  // Draws Markdown read from a server with ordinary elements: every word is
  // text, never markup. Links are shown with their target in a tooltip but
  // do not navigate (a click would take the app's own page away), and
  // images are named, not fetched.
  import type { Snippet } from 'svelte'

  import { type Block, type Inline, parseMarkdown } from './markdown'

  interface Props {
    text: string
    /** Draws a code block in place of the plain one, given its text. */
    code?: Snippet<[string]>
  }

  let { text, code }: Props = $props()

  const blocks = $derived(parseMarkdown(text))
</script>

{#snippet inline(parts: Inline[])}
  {#each parts as p, i (i)}
    {#if p.t === 'code'}
      <code>{p.text}</code>
    {:else if p.t === 'strong'}
      <strong>{p.text}</strong>
    {:else if p.t === 'em'}
      <em>{p.text}</em>
    {:else if p.t === 'link'}
      <span class="link" title={p.href}>{p.text}</span>
    {:else if p.t === 'image'}
      <span class="image" title={p.href}>[{p.text || p.href}]</span>
    {:else}
      {p.text}
    {/if}
  {/each}
{/snippet}

{#snippet block(b: Block)}
  {#if b.type === 'heading'}
    <p class="h h{b.level}">{@render inline(b.inline)}</p>
  {:else if b.type === 'paragraph'}
    <p>{@render inline(b.inline)}</p>
  {:else if b.type === 'list'}
    {#if b.ordered}
      <ol>
        {#each b.items as item, i (i)}<li>{@render inline(item)}</li>{/each}
      </ol>
    {:else}
      <ul>
        {#each b.items as item, i (i)}<li>{@render inline(item)}</li>{/each}
      </ul>
    {/if}
  {:else if b.type === 'quote'}
    <blockquote>{@render inline(b.inline)}</blockquote>
  {:else if b.type === 'code'}
    {#if code}{@render code(b.text)}{:else}<pre>{b.text}</pre>{/if}
  {:else if b.type === 'rule'}
    <hr />
  {:else if b.type === 'table'}
    <div class="table">
      <table>
        <tbody>
          {#each b.rows as row, r (r)}
            <tr>
              {#each row as cell, c (c)}
                {#if r === 0}<th>{@render inline(cell)}</th>{:else}<td>{@render inline(cell)}</td
                  >{/if}
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/snippet}

<div class="md">
  {#each blocks as b, i (i)}
    {@render block(b)}
  {/each}
</div>

<style>
  .md {
    font-size: var(--text-sm);
    line-height: 1.5;
    color: var(--fg);
    overflow-wrap: anywhere;
  }

  .md > :first-child {
    margin-top: 0;
  }

  p,
  ul,
  ol,
  blockquote,
  pre,
  .table {
    margin: 0 0 8px;
  }

  .h {
    font-weight: 650;
    margin: 12px 0 6px;
  }

  .h1 {
    font-size: 1.35em;
    padding-bottom: 4px;
    border-bottom: 1px solid var(--divider-soft);
  }

  .h2 {
    font-size: 1.18em;
  }

  .h3 {
    font-size: 1.05em;
  }

  ul,
  ol {
    padding-inline-start: 18px;
  }

  li + li {
    margin-top: 2px;
  }

  blockquote {
    padding-inline-start: 10px;
    border-inline-start: 3px solid var(--divider-soft);
    color: var(--fg-muted);
  }

  code,
  pre {
    font-family: var(--font-mono);
    font-size: 0.88em;
    background: var(--fill-soft);
    border-radius: 4px;
  }

  code {
    padding: 1px 4px;
  }

  pre {
    padding: 8px;
    white-space: pre-wrap;
  }

  hr {
    border: 0;
    border-top: 1px solid var(--divider-soft);
    margin: 10px 0;
  }

  .link {
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 2px;
  }

  .image {
    color: var(--fg-subtle);
  }

  .table {
    overflow-x: auto;
  }

  table {
    border-collapse: collapse;
    font-size: 0.92em;
  }

  th,
  td {
    padding: 3px 8px;
    border: 1px solid var(--divider-soft);
    text-align: start;
  }

  th {
    font-weight: 600;
  }
</style>
