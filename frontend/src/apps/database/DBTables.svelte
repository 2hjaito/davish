<script lang="ts">
  // The tables and views of a MySQL or PostgreSQL database, read-only (M71).
  // Davish reads them with the server's admin access, so every table shows.
  import type { DBKind, DBTable } from '../../lib/api/database'
  import { toUserError } from '../../lib/api/errors'
  import { formatBytes } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { backend } from './backend'

  interface Props {
    serverID: string
    kind: DBKind
    db: string
    onopen: (table: DBTable) => void
    onback: () => void
  }

  let { serverID, kind, db, onopen, onback }: Props = $props()
  const d = t.database.tables

  let tables = $state.raw<DBTable[] | null>(null)
  let error = $state('')

  $effect(() => {
    void load(serverID, kind, db)
  })

  async function load(id: string, k: DBKind, name: string) {
    tables = null
    error = ''
    try {
      tables = await backend.tables(id, k, name)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  const label = (x: DBTable) =>
    x.schema && x.schema !== 'public' ? `${x.schema}.${x.name}` : x.name
</script>

<div class="bar">
  <button class="btn" onclick={onback}>
    <Icon name="chevronLeft" size={13} />
    {t.database.sqlite.back}
  </button>
  <span class="name mono">{db}</span>
</div>
<p class="muted note">
  {d.adminNote(kind === 'postgres' ? 'sudo -u postgres psql' : 'sudo mysql')}
</p>

{#if error}
  <p class="error" role="alert">{error}</p>
{:else if tables === null}
  <p class="muted pad">{t.database.loading}</p>
{:else if tables.length === 0}
  <p class="muted pad">{d.none}</p>
{:else}
  <table>
    <tbody>
      {#each tables as x (`${x.schema ?? ''}.${x.name}`)}
        <tr>
          <td>
            <button class="link mono" onclick={() => onopen(x)}>{label(x)}</button>
            {#if x.view}<span class="muted small">{d.view}</span>{/if}
          </td>
          <td class="num muted">{x.rows < 0 ? '' : d.rows(x.rows)}</td>
          <td class="num muted">{x.view ? '' : formatBytes(x.size)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .bar {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 14px 4px;
  }

  .name {
    font-weight: 600;
  }

  .note {
    margin: 0;
    padding: 0 14px 8px;
    font-size: var(--text-sm);
  }

  .pad {
    padding: 14px;
  }

  .error {
    padding: 14px;
    color: var(--danger);
  }

  table {
    width: 100%;
    border-collapse: collapse;
  }

  td {
    padding: 6px 14px;
    border-top: 1px solid var(--divider-soft);
  }

  .num {
    text-align: right;
    white-space: nowrap;
  }

  .small {
    margin-left: 6px;
    font-size: var(--text-xs);
  }

  .link {
    background: none;
    border: none;
    padding: 0;
    color: var(--accent);
    cursor: pointer;
  }
</style>
