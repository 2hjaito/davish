<script lang="ts">
  // One table, read-only, a page of 100 rows at a time (ADR 0024): an SQLite
  // file's, or a MySQL or PostgreSQL table's through read (M71).
  import { untrack } from 'svelte'

  import type { SQLiteCell, SQLiteQuery, SQLiteRows } from '../../lib/api/database'
  import { toUserError } from '../../lib/api/errors'
  import { formatBytes } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { backend } from './backend'

  interface Props {
    serverID: string
    file: string
    table: string
    /** Rows counted when the file was read, for "of n". */
    total: number
    /** Reads a page another way than from an SQLite file. */
    read?: (offset: number, q: SQLiteQuery) => Promise<SQLiteRows>
    /** Offer the column filter (SQLite only for now). */
    filters?: boolean
  }

  let { serverID, file, table, total, read, filters = true }: Props = $props()
  const d = t.database.sqlite

  let page = $state.raw<SQLiteRows | null>(null)
  let offset = $state(0)
  let loading = $state(false)
  let error = $state('')
  let seq = 0
  // Sort and filter, built into SQL by the backend; no SQL is typed.
  let sort = $state<{ col: string; desc: boolean } | null>(null)
  let column = $state('')
  let contains = $state('')
  let applied = $state.raw<SQLiteQuery>({})
  const filtered = $derived(!!applied.contains)

  async function load(at: number) {
    const n = ++seq
    loading = true
    error = ''
    try {
      const p = read
        ? await read(at, applied)
        : await backend.sqliteRows(serverID, file, table, at, applied)
      if (n !== seq) return
      page = p
      offset = at
    } catch (e) {
      if (n === seq) error = toUserError(e).message
    } finally {
      if (n === seq) loading = false
    }
  }

  $effect(() => {
    void table
    untrack(() => {
      sort = null
      column = ''
      contains = ''
      applied = {}
      void load(0)
    })
  })

  function query(): SQLiteQuery {
    const q: SQLiteQuery = {}
    if (sort) {
      q.sort = sort.col
      q.desc = sort.desc
    }
    const col = column || page?.columns[0]?.name || ''
    if (contains.trim() && col) {
      q.column = col
      q.contains = contains.trim()
    }
    return q
  }

  function apply() {
    applied = query()
    void load(0)
  }

  // A header cycles: ascending, descending, unsorted.
  function toggleSort(col: string) {
    if (sort?.col !== col) sort = { col, desc: false }
    else if (!sort.desc) sort = { col, desc: true }
    else sort = null
    apply()
  }

  function show(c: SQLiteCell): string {
    if (c.k === 'null') return 'NULL'
    if (c.k === 'blob') return d.blob(formatBytes(c.size ?? 0))
    return c.cut ? `${c.v ?? ''}…` : (c.v ?? '')
  }
</script>

<div class="view">
  {#if error}
    <p class="error" role="alert">{error}</p>
  {:else if !page}
    <p class="muted pad">{t.database.loading}</p>
  {:else}
    {#if filters}
      <form
        class="filter"
        onsubmit={(e) => {
          e.preventDefault()
          apply()
        }}
      >
        <Icon name="search" size={13} />
        <select class="input" bind:value={column} aria-label={d.filterColumn}>
          {#each page.columns as c, i (i)}<option value={i === 0 ? '' : c.name}>{c.name}</option
            >{/each}
        </select>
        <input
          class="input"
          bind:value={contains}
          placeholder={d.filterContains}
          aria-label={d.filterContains}
          maxlength={1024}
        />
        <button class="btn" type="submit" disabled={loading}>{d.filter}</button>
        {#if filtered}
          <button
            class="btn"
            type="button"
            onclick={() => {
              contains = ''
              apply()
            }}>{d.clearFilter}</button
          >
        {/if}
      </form>
    {/if}
    {#if page.allColumns > page.columns.length}
      <p class="muted pad small">{d.someColumns(page.columns.length, page.allColumns)}</p>
    {/if}
    <div class="grid" class:dim={loading}>
      <table>
        <thead>
          <tr>
            <th class="num">#</th>
            {#each page.columns as c, i (i)}
              <th
                title={c.type}
                aria-sort={sort?.col === c.name
                  ? sort.desc
                    ? 'descending'
                    : 'ascending'
                  : undefined}
              >
                <button class="sort" onclick={() => toggleSort(c.name)} title={d.sortBy(c.name)}>
                  {#if c.pk}<Icon name="key" size={11} />{/if}
                  {c.name}
                  {#if c.type}<small>{c.type}</small>{/if}
                  {#if sort?.col === c.name}<Icon
                      name={sort.desc ? 'arrowDown' : 'arrowUp'}
                      size={11}
                    />{/if}
                </button>
              </th>
            {/each}
          </tr>
        </thead>
        <tbody>
          {#each page.rows as row, r (offset + r)}
            <tr>
              <td class="num">{offset + r + 1}</td>
              {#each row as c, i (i)}
                <td
                  class:null={c.k === 'null' || c.k === 'blob'}
                  class:right={c.k === 'num'}
                  title={c.k === 'text' ? c.v + (c.cut ? '…' : '') : undefined}>{show(c)}</td
                >
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  <!-- The table's name is in the app's toolbar; paging stays at the bottom, as in a list view. -->
  <div class="foot">
    <small class="muted" title={file}>{d.readOnly}</small>
    <span class="spacer"></span>
    {#if page}
      <small class="muted range">
        {page.rows.length === 0
          ? d.noRows
          : filtered
            ? d.rangeFiltered(offset + 1, offset + page.rows.length)
            : d.range(
                offset + 1,
                offset + page.rows.length,
                Math.max(total, offset + page.rows.length),
              )}
      </small>
    {/if}
    <button
      class="page"
      aria-label={d.prev}
      title={d.prev}
      disabled={loading || offset === 0}
      onclick={() => void load(Math.max(0, offset - 100))}
    >
      <Icon name="chevronLeft" size={13} />
    </button>
    <button
      class="page"
      aria-label={d.next}
      title={d.next}
      disabled={loading || !page?.more}
      onclick={() => void load(offset + 100)}
    >
      <Icon name="chevronRight" size={13} />
    </button>
  </div>
</div>

<style>
  .view {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--content-bg);
  }

  .spacer {
    flex: 1;
  }

  .muted {
    color: var(--fg-muted);
  }

  .small {
    font-size: var(--text-sm);
  }

  .pad {
    margin: 6px 12px;
  }

  .error {
    margin: 12px;
    color: var(--danger);
  }

  .filter {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 6px 12px;
    color: var(--fg-muted);
    border-bottom: 1px solid var(--divider-soft);
  }

  .filter select {
    max-width: 160px;
  }

  .filter input {
    flex: 1;
    min-width: 0;
    max-width: 320px;
  }

  .sort {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }

  .sort:hover {
    color: var(--fg);
  }

  .grid {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }

  .grid.dim {
    opacity: 0.6;
  }

  /* "Danh sách và bảng" in DESIGN.md: an 11px bold header, rows about 28px,
     striped like Finder's list view, a hover tint; NULL is set apart. */
  table {
    border-collapse: collapse;
    min-width: 100%;
    font-family: var(--font-mono);
    font-size: var(--text-sm);
  }

  th,
  td {
    height: 28px;
    padding: 0 10px;
    text-align: left;
    white-space: nowrap;
    max-width: 320px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  td {
    -webkit-user-select: text;
    user-select: text;
    border-right: 1px solid var(--divider-soft);
  }

  td:last-child {
    border-right: 0;
  }

  tbody tr:nth-child(even) td {
    background: var(--row-stripe);
  }

  tbody tr:hover td {
    background: var(--row-hover);
  }

  th {
    position: sticky;
    top: 0;
    z-index: 1;
    background: var(--content-bg);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-muted);
    border-bottom: 1px solid var(--divider);
  }

  th small {
    font-family: var(--font-mono);
    font-weight: 400;
    color: var(--fg-subtle);
    margin-left: 4px;
  }

  th :global(svg) {
    color: var(--warn);
    vertical-align: -1px;
  }

  .num {
    color: var(--fg-subtle);
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .right {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .null {
    color: var(--fg-subtle);
    font-style: italic;
  }

  .foot {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 32px;
    padding: 0 10px 0 16px;
    border-top: 1px solid var(--divider-soft);
    font-size: var(--text-xs);
  }

  .range {
    flex-shrink: 0;
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }

  .foot small {
    min-width: 0;
    font-size: var(--text-xs);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .page {
    display: flex;
    padding: 3px;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--fg-muted);
  }

  .page:hover:not(:disabled) {
    background: var(--row-hover);
  }

  .page:disabled {
    opacity: 0.4;
  }
</style>
