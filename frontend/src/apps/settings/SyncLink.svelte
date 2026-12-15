<script lang="ts">
  // Linking this computer with the account the first time (spec 3.2), and
  // putting back a backup taken before a link wrote. Part of the lazily
  // loaded davish.app card. Every change is listed before anything is
  // written; the backend refuses a merge whose preview moved (fingerprint).
  import { toUserError } from '../../lib/api/errors'
  import {
    syncDecide,
    syncHeld,
    syncHistory,
    syncHistoryRestore,
    syncLinkCancel,
    syncLinkMerge,
    syncLinkPreview,
    syncLinkResume,
    syncLinkState,
    syncRestore,
    syncRestorePlan,
    type HeldDeletions,
    type HistoryItem,
    type LinkAnswer,
    type LinkEntry,
    type LinkPreview,
    type LinkResult,
    type LinkState,
    type RestorePlan,
  } from '../../lib/api/sync'
  import { relaunch } from '../../lib/api/update'
  import { locale, t } from '../../lib/i18n'
  import { flushPersist } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import { settings } from '../../lib/stores/settings.svelte'
  import { allDecided, entryLabel, stampDate } from './linkView'

  const l = t.sync.link
  let linkState = $state.raw<LinkState | null>(null)
  let preview = $state.raw<LinkPreview | null>(null)
  let joins = $state<Record<string, boolean>>({})
  let otherOK = $state(false)
  let result = $state.raw<LinkResult | null>(null)
  let restore = $state.raw<RestorePlan | null>(null)
  let busy = $state(false)
  let error = $state('')
  let note = $state('')

  $effect(() => {
    void refresh()
  })

  function message(code: string): string {
    if (code in l.errors) return l.errors[code as keyof typeof l.errors]
    if (code in t.sync.errors) return t.sync.errors[code as keyof typeof t.sync.errors]
    return l.errors.failed
  }

  /** Runs f; on a failure shows its words and returns null. */
  async function call(f: () => Promise<LinkAnswer>): Promise<LinkAnswer | null> {
    busy = true
    error = ''
    try {
      const a = await f()
      if (a.error) {
        error = message(a.error)
        return null
      }
      return a
    } catch (e) {
      error = toUserError(e).message
      return null
    } finally {
      busy = false
    }
  }

  async function refresh() {
    const a = await call(syncLinkState)
    if (a?.state) linkState = a.state
    if (a?.state?.linked) {
      history = await syncHistory().catch(() => [])
      held = await syncHeld().catch(() => ({}))
    }
  }

  // Deletions waiting for the person (spec 8.7): each list names exactly
  // what the button acts on.
  let held = $state.raw<HeldDeletions>({})

  // "Show what will be sent": loaded on first use.
  type OutboxDialog = typeof import('./SyncOutbox.svelte').default
  let outbox = $state.raw<OutboxDialog | null>(null)
  async function showOutbox() {
    outbox = (await import('./SyncOutbox.svelte')).default
  }

  async function decide(deleteThem: boolean) {
    busy = true
    error = ''
    try {
      await flushPersist()
      const code = await syncDecide(deleteThem, held.fingerprint ?? '')
      if (code === 'held_changed') {
        // More arrived since the list was shown: show the new one, do nothing.
        error = l.heldChanged
        await refresh()
        return
      }
      note = deleteThem ? l.heldDeleted : l.heldKept
      await refresh()
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  // Copies that lost a conflict here (spec 8.4). Restoring one replaces the
  // current item on this computer, so the row asks first and says so.
  let history = $state.raw<HistoryItem[]>([])
  let confirming = $state('')
  const key = (h: HistoryItem) => h.id + '|' + h.lostAt

  async function restoreCopy(h: HistoryItem) {
    busy = true
    error = ''
    try {
      await flushPersist()
      await syncHistoryRestore(h.id, h.lostAt)
      await servers.reload()
      await settings.reload()
      confirming = ''
      note = l.historyRestored
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  async function showPreview() {
    note = ''
    result = null
    const a = await call(syncLinkPreview)
    if (!a?.preview) return
    preview = a.preview
    otherOK = false
    // Every pair needs an answer; none is chosen for the person.
    joins = {}
  }

  const decided = $derived(!!preview && allDecided(preview, joins))
  const canMerge = $derived(!!preview && decided && (!preview.previousAccount || otherOK) && !busy)

  /** Go writes servers.json and settings.json: what the page still has on
   * its way goes first, and the stores read the files again after. */
  async function afterWrite(r: LinkResult) {
    await servers.reload()
    await settings.reload()
    result = r
    preview = null
    await refresh()
  }

  async function merge() {
    if (!preview) return
    await flushPersist()
    const fp = preview.fingerprint
    const a = await call(() => syncLinkMerge(fp, { ...joins }, otherOK))
    if (a?.result) {
      await afterWrite(a.result)
      return
    }
    // The account or this computer moved since the preview: show the new one.
    if (error === l.errors.changed) {
      const keep = error
      await showPreview()
      error = keep
    }
  }

  async function resume() {
    await flushPersist()
    const a = await call(syncLinkResume)
    if (a?.result) await afterWrite(a.result)
  }

  async function cancel() {
    if (await call(syncLinkCancel)) await refresh()
  }

  const when = (stamp: string): string => stampDate(stamp, locale)

  async function planRestore(stamp: string) {
    note = ''
    const a = await call(() => syncRestorePlan(stamp))
    if (a?.restore) restore = a.restore
  }

  const restoreEmpty = $derived(
    !!restore &&
      restore.remove.length +
        restore.add.length +
        restore.change.length +
        restore.settings.length ===
        0,
  )

  async function applyRestore() {
    if (!restore) return
    await flushPersist()
    const { stamp, fingerprint } = restore
    const a = await call(() => syncRestore(stamp, fingerprint))
    if (a?.restore) {
      await servers.reload()
      await settings.reload()
      restore = null
      note = l.restored
      await refresh()
    } else if (error === l.errors.changed) {
      const keep = error
      await planRestore(stamp)
      error = keep
    }
  }

  const label = (e: LinkEntry): string => entryLabel(e, l)

  const groups = $derived(
    preview
      ? [
          { title: l.upload, list: preview.upload, open: true },
          { title: l.add, list: preview.add, open: true },
          { title: l.differ, list: preview.differ, open: true },
          { title: l.kept, list: preview.kept, open: false },
          { title: l.same, list: preview.same, open: false },
        ].filter((g) => g.list.length > 0)
      : [],
  )
</script>

<h3>{l.title}</h3>
<div class="card">
  {#if preview}
    <div class="row column">
      <strong>{l.previewTitle}</strong>
      {#if preview.previousAccount}
        <small class="warn">
          {l.otherAccount(
            preview.previousEmail || preview.previousAccount,
            preview.email || preview.account,
          )}
        </small>
        <label class="check">
          <input type="checkbox" bind:checked={otherOK} />
          <span>{l.otherAccountConfirm}</span>
        </label>
      {/if}
      {#if groups.length === 0 && preview.pairs.length === 0}
        <small>{l.nothing}</small>
      {/if}
      {#each groups as g (g.title)}
        <details open={g.open}>
          <summary>{g.title} ({g.list.length})</summary>
          <ul>
            {#each g.list as e (e.type + e.localId)}
              <li>{label(e)}</li>
            {/each}
          </ul>
        </details>
      {/each}
      {#if preview.pairs.length > 0}
        <strong class="sub">{l.pairsTitle}</strong>
        <small>{l.pairsHint}</small>
        <ul class="pairs">
          {#each preview.pairs as p (p.here.localId)}
            <li>
              <span class="pair-name">
                {p.here.name} ↔ {p.account.name}{p.here.host ? ` · ${p.here.host}` : ''}
              </span>
              <span class="choice" role="radiogroup" aria-label={p.here.name}>
                <label>
                  <input
                    type="radio"
                    name={'pair-' + p.here.localId}
                    checked={joins[p.here.localId] === true}
                    onchange={() => (joins[p.here.localId] = true)}
                  />
                  {l.join}
                </label>
                <label>
                  <input
                    type="radio"
                    name={'pair-' + p.here.localId}
                    checked={joins[p.here.localId] === false}
                    onchange={() => (joins[p.here.localId] = false)}
                  />
                  {l.keepBoth}
                </label>
              </span>
            </li>
          {/each}
        </ul>
      {/if}
      {#if preview.unreadable > 0}
        <small>{l.unreadable(preview.unreadable)}</small>
      {/if}
      <div class="actions">
        <button class="btn" disabled={busy} onclick={() => (preview = null)}>
          {t.common.cancel}
        </button>
        <button class="btn btn-primary" disabled={!canMerge} onclick={() => void merge()}>
          {busy ? l.working : l.merge}
        </button>
      </div>
    </div>
  {:else if restore}
    <div class="row column">
      <strong>{l.restoreTitle(when(restore.stamp))}</strong>
      <small>{l.restoreHint}</small>
      {#if restoreEmpty}
        <small>{l.restoreNothing}</small>
      {/if}
      {#each [{ title: l.restoreRemove, list: restore.remove }, { title: l.restoreAdd, list: restore.add }, { title: l.restoreChange, list: restore.change }] as g (g.title)}
        {#if g.list.length > 0}
          <details open>
            <summary>{g.title} ({g.list.length})</summary>
            <ul>
              {#each g.list as it (it.id)}
                <li>
                  {it.name}{it.host ? ` · ${it.host}` : ''}{it.hasSecrets
                    ? ` (${l.restoreSecrets})`
                    : ''}
                </li>
              {/each}
            </ul>
          </details>
        {/if}
      {/each}
      {#if restore.settings.length > 0}
        <small>{l.restoreSettings(restore.settings.length)}</small>
      {/if}
      <div class="actions">
        <button class="btn" disabled={busy} onclick={() => (restore = null)}>
          {t.common.cancel}
        </button>
        <button
          class="btn btn-primary"
          disabled={busy || restoreEmpty}
          onclick={() => void applyRestore()}
        >
          {l.restoreApply}
        </button>
      </div>
    </div>
  {:else if linkState}
    {#if linkState.inProgress}
      <div class="row column">
        <strong>{l.unfinished(linkState.email ?? '')}</strong>
        <small>{l.unfinishedHint}</small>
        <div class="actions">
          <button class="btn" disabled={busy} onclick={() => void cancel()}>{l.cancelLink}</button>
          <button class="btn btn-primary" disabled={busy} onclick={() => void resume()}>
            {busy ? l.working : l.resume}
          </button>
        </div>
      </div>
    {:else if linkState.linked}
      <div class="row column">
        <strong>{l.linkedTo(linkState.lastEmail ?? '')}</strong>
        <small>{l.linkedHint}</small>
        <div class="actions">
          <button class="btn" onclick={() => void showOutbox()}>{l.outboxOpen}</button>
        </div>
      </div>
    {:else}
      <div class="row column">
        <small>{l.intro}</small>
        <div class="actions">
          <button class="btn btn-primary" disabled={busy} onclick={() => void showPreview()}>
            {busy ? l.checking : l.start}
          </button>
        </div>
      </div>
    {/if}
    {#if result}
      <div class="row column">
        <small>{l.result(result.uploaded, result.added, result.updated, result.joined)}</small>
        {#if result.notJoined.length > 0}
          <small class="warn">{l.notJoined}</small>
          <ul>
            {#each result.notJoined as p (p.here.localId)}
              <li>{p.here.name} ↔ {p.account.name}</li>
            {/each}
          </ul>
        {/if}
        {#if result.joined > 0}
          <small>{l.restart}</small>
          <div class="actions">
            <button class="btn" onclick={() => void relaunch()}>{l.restartNow}</button>
          </div>
        {/if}
      </div>
    {/if}
    {#if linkState.linked && held.incoming?.length}
      <div class="row column">
        <strong class="sub">{l.heldIncomingTitle(held.incoming.length)}</strong>
        <small>{l.heldIncomingHint}</small>
        <ul>
          {#each held.incoming as d (d.id)}
            <li>{l.types[d.type] ?? d.type}: {d.name || d.localId}</li>
          {/each}
        </ul>
        <div class="actions">
          <button class="btn" disabled={busy} onclick={() => void decide(false)}
            >{l.keepThem}</button
          >
          <button class="btn btn-danger" disabled={busy} onclick={() => void decide(true)}>
            {l.deleteHere(held.incoming.length)}
          </button>
        </div>
      </div>
    {/if}
    {#if linkState.linked && held.outgoing?.length}
      <div class="row column">
        <strong class="sub">{l.heldOutgoingTitle(held.outgoing.length)}</strong>
        <small>{l.heldOutgoingHint}</small>
        <ul>
          {#each held.outgoing as d (d.id)}
            <li>{l.types[d.type] ?? d.type}: {d.name || d.localId}</li>
          {/each}
        </ul>
        <div class="actions">
          <button class="btn" disabled={busy} onclick={() => void decide(false)}>{l.putBack}</button
          >
          <button class="btn btn-danger" disabled={busy} onclick={() => void decide(true)}>
            {l.deleteEverywhere(held.outgoing.length)}
          </button>
        </div>
      </div>
    {/if}
    {#if linkState.linked && history.length > 0}
      <div class="row column">
        <strong class="sub">{l.historyTitle}</strong>
        <small>{l.historyHint}</small>
        <ul class="backups">
          {#each history.slice(0, 20) as h (key(h))}
            <li>
              <span>
                {l.types[h.type] ?? h.type}: {h.name}
                <small>
                  ({h.side === 'account' ? l.historyAccount : l.historyHere}, {when(
                    h.lostAt.replace(/[-:]/g, ''),
                  )})
                </small>
              </span>
              {#if confirming === key(h)}
                <span class="actions">
                  <button class="btn" disabled={busy} onclick={() => (confirming = '')}>
                    {t.common.cancel}
                  </button>
                  <button
                    class="btn btn-primary"
                    disabled={busy}
                    onclick={() => void restoreCopy(h)}
                  >
                    {l.restoreApply}
                  </button>
                </span>
              {:else}
                <button class="btn" disabled={busy} onclick={() => (confirming = key(h))}>
                  {l.restore}
                </button>
              {/if}
            </li>
            {#if confirming === key(h)}
              <li><small class="warn">{l.historyConfirm(h.name)}</small></li>
            {/if}
          {/each}
        </ul>
      </div>
    {/if}
    {#if linkState.backups.length > 0}
      <div class="row column">
        <strong class="sub">{l.backups}</strong>
        <ul class="backups">
          {#each linkState.backups as stamp (stamp)}
            <li>
              <span>{when(stamp)}</span>
              <button class="btn" disabled={busy} onclick={() => void planRestore(stamp)}>
                {l.restore}
              </button>
            </li>
          {/each}
        </ul>
      </div>
    {/if}
  {/if}
  {#if note}
    <div class="row"><small>{note}</small></div>
  {/if}
  {#if outbox}
    {@const Box = outbox}
    <Box onclose={() => (outbox = null)} />
  {/if}
  {#if error}
    <div class="row"><small class="warn" role="alert">{error}</small></div>
  {/if}
</div>

<style>
  h3 {
    margin: 6px 0 -4px 12px;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--fg-muted);
  }

  .card {
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    padding: 0 14px;
    border-radius: 10px;
    background: var(--fill-soft);
  }

  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: 40px;
    padding: 9px 0;
  }

  .row + .row {
    border-top: 1px solid var(--divider-soft);
  }

  .row.column {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .warn {
    color: var(--warn);
  }

  .sub {
    font-size: var(--text-sm);
  }

  details summary {
    cursor: default;
    font-size: var(--text-sm);
  }

  ul {
    margin: 4px 0 0;
    padding-inline-start: 18px;
    font-size: var(--text-sm);
    max-height: 160px;
    overflow: auto;
  }

  .pairs,
  .backups {
    list-style: none;
    padding: 0;
    max-height: none;
  }

  .pairs li,
  .backups li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 4px 0;
  }

  .pair-name {
    overflow-wrap: anywhere;
  }

  .choice {
    display: flex;
    gap: 12px;
    flex-shrink: 0;
  }

  .choice label,
  .check {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-sm);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 8px;
  }
</style>
