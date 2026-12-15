<script lang="ts">
  // "Show what will be sent" (spec 8.6): the next batch exactly as the
  // server gets it, and the last one it accepted. The plain column is this
  // computer's own item, shown to compare, and is never sent. Opening this
  // sends nothing and changes nothing.
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import { syncOutbox, type Outbox } from '../../lib/api/sync'
  import { formatBytes } from '../../lib/format'
  import { locale, t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { stampDate } from './linkView'

  let { onclose }: { onclose: () => void } = $props()
  const l = t.sync.link
  let box = $state.raw<Outbox | null>(null)
  let error = $state('')
  let copied = $state(false)

  $effect(() => {
    syncOutbox()
      .then((b) => (box = b))
      .catch((e: unknown) => (error = toUserError(e).message))
  })

  const short = (id: string) => id.slice(0, 8)
  const when = (at: string) => stampDate(at.replace(/[-:]/g, ''), locale)

  async function copy() {
    if (box) copied = await copyText(box.batch)
  }
</script>

<Dialog open title={l.outboxTitle} {onclose} width={760}>
  <p class="hint">{l.outboxHint}</p>
  {#if error}
    <p class="warn" role="alert">{error}</p>
  {:else if !box}
    <p class="hint">{l.checking}</p>
  {:else}
    <h4>{l.outboxNext(box.pending.length)}</h4>
    {#if box.pending.length === 0}
      <p class="hint">{l.outboxNothing}</p>
    {:else}
      <div class="grid">
        <table>
          <thead>
            <tr>
              <th>{l.outboxRecord}</th>
              <th>{l.outboxVersion}</th>
              <th>{l.outboxSize}</th>
              <th>{l.outboxCiphertext}</th>
              <th>{l.outboxPlain}</th>
            </tr>
          </thead>
          <tbody>
            {#each box.pending as r (r.id)}
              <tr>
                <td class="mono" title={r.id}>{short(r.id)}</td>
                <td>{r.baseVersion}</td>
                <td>{formatBytes(r.size)}</td>
                <td class="mono cipher" title={r.ciphertext}>
                  {r.deleted ? l.outboxDeletion + ' · ' : ''}{r.ciphertext}
                </td>
                <td>{l.types[r.plain.type] ?? r.plain.type}: {r.plain.name}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="actions">
        <button class="btn" onclick={() => void copy()}
          >{copied ? l.outboxCopied : l.outboxCopy}</button
        >
      </div>
    {/if}
    {#if box.last}
      <h4>{l.outboxLast(when(box.last.at))}</h4>
      <div class="grid">
        <table>
          <thead>
            <tr>
              <th>{l.outboxRecord}</th>
              <th>{l.outboxVersion}</th>
              <th>{l.outboxSize}</th>
              <th>{l.outboxCiphertext}</th>
            </tr>
          </thead>
          <tbody>
            {#each box.last.records as r (r.id)}
              <tr>
                <td class="mono" title={r.id}>{short(r.id)}</td>
                <td>{r.version}</td>
                <td>{formatBytes(r.size)}</td>
                <td class="mono cipher" title={r.ciphertext}>
                  {r.deleted ? l.outboxDeletion + ' · ' : ''}{r.ciphertext}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  {/if}
</Dialog>

<style>
  .hint {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    margin: 0 0 8px;
  }

  .warn {
    color: var(--warn);
    font-size: var(--text-sm);
  }

  h4 {
    margin: 12px 0 6px;
    font-size: var(--text-sm);
  }

  .grid {
    max-height: 240px;
    overflow: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--text-xs);
  }

  th,
  td {
    text-align: start;
    padding: 4px 6px;
    border-bottom: 1px solid var(--divider-soft);
    vertical-align: top;
  }

  .mono {
    font-family: var(--font-mono);
  }

  .cipher {
    max-width: 260px;
    overflow-wrap: anywhere;
    color: var(--fg-muted);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    margin-top: 8px;
  }
</style>
