<script lang="ts">
  // The details pane beside the list, as in Finder and Explorer: what the
  // selected row is, from what the listing already holds. Its buttons open
  // the row or its right-click menu, so no action has a second way in.
  import type { Entry } from '../../lib/api/files'
  import { type Accounts, filesAccounts } from '../../lib/api/perm'
  import { hasRuntime } from '../../lib/api/runtime'
  import { formatBytes } from '../../lib/format'
  import { locale, t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { accountName, fullDate, kindOf, permText } from './details'
  import type { SizeCell } from './folderSizes'
  import { baseName } from './listing'

  interface Props {
    serverID: string
    /** The folder on screen, described when nothing is selected. */
    folder: string
    /** How many rows the folder shows. */
    count: number
    /** The selected rows. */
    picked: Entry[]
    /** What several selected rows weigh, as the path bar says it. */
    pickedSize: string
    cell: (e: Entry) => SizeCell
    onopen: (e: Entry) => void
    onmenu: (e: Entry, x: number, y: number) => void
    oncopy: (path: string) => void
  }

  let { serverID, folder, count, picked, pickedSize, cell, onopen, onmenu, oncopy }: Props =
    $props()

  const one = $derived(picked.length === 1 ? picked[0] : null)

  // Names for uid and gid, read once per server from /etc/passwd and
  // /etc/group over SFTP; numbers until then, or for good if that fails.
  let accounts = $state.raw<Accounts | null>(null)
  let askedFor = ''
  $effect(() => {
    if (!hasRuntime || !one || askedFor === serverID) return
    askedFor = serverID
    const id = serverID
    filesAccounts(id).then(
      (a) => {
        if (id === serverID) accounts = a
      },
      () => {},
    )
  })

  function sizeText(e: Entry): string {
    const c = cell(e)
    if (c.kind === 'pending') return '…'
    if (c.kind === 'none') return '--'
    return c.atLeast ? t.files.folderSize.atLeast(formatBytes(c.bytes)) : formatBytes(c.bytes)
  }

  function icon(e: Entry) {
    if (e.dir) return 'folder'
    return e.kind === 'link' ? 'link' : 'file'
  }

  function openMenu(ev: MouseEvent, e: Entry) {
    const r = (ev.currentTarget as HTMLElement).getBoundingClientRect()
    onmenu(e, r.left, r.bottom + 4)
  }
</script>

<aside class="details" aria-label={t.files.details.toggle}>
  {#if one}
    {@const p = permText(one)}
    <div class="head">
      <Icon name={icon(one)} size={44} strokeWidth={1.2} />
      <span class="name">{one.name}</span>
      <span class="sub">{t.files.details[kindOf(one)]}</span>
    </div>
    <dl>
      <dt>{t.files.size}</dt>
      <dd>{sizeText(one)}</dd>
      <dt>{t.files.modified}</dt>
      <dd>{fullDate(one.modTime, locale)}</dd>
      {#if one.mode}
        <dt>{t.files.details.permissions}</dt>
        <dd class="mono">{p.symbolic} <span class="muted">{p.octal}</span></dd>
      {/if}
      <dt>{t.files.details.owner}</dt>
      <dd class="mono">
        {accountName(accounts?.users, one.uid)}:{accountName(accounts?.groups, one.gid)}
      </dd>
      {#if one.kind === 'link' && one.target}
        <dt>{t.files.details.target}</dt>
        <dd class="mono wrap">{one.target}</dd>
      {/if}
      <dt>{t.files.details.path}</dt>
      <dd class="mono wrap">{one.path}</dd>
    </dl>
    <div class="actions">
      <button type="button" class="btn" onclick={() => onopen(one)}>{t.files.open}</button>
      <button
        type="button"
        class="icon-btn"
        aria-label={t.files.actions.copyPath}
        title={t.files.actions.copyPath}
        onclick={() => oncopy(one.path)}
      >
        <Icon name="copy" size={14} />
      </button>
      <button
        type="button"
        class="icon-btn"
        aria-label={t.files.details.more}
        title={t.files.details.more}
        onclick={(ev) => openMenu(ev, one)}
      >
        <Icon name="more" size={14} />
      </button>
    </div>
  {:else if picked.length > 1}
    <div class="head">
      <Icon name="files" size={44} strokeWidth={1.2} />
      <span class="name">{t.files.selectedCount(picked.length, pickedSize)}</span>
    </div>
  {:else}
    <div class="head">
      <Icon name="folder" size={44} strokeWidth={1.2} />
      <span class="name">{folder === '/' ? '/' : baseName(folder)}</span>
      <span class="sub">{t.files.count(count)}</span>
    </div>
    <dl>
      <dt>{t.files.details.path}</dt>
      <dd class="mono wrap">{folder}</dd>
    </dl>
    <div class="actions">
      <button
        type="button"
        class="icon-btn"
        aria-label={t.files.actions.copyPath}
        title={t.files.actions.copyPath}
        onclick={() => oncopy(folder)}
      >
        <Icon name="copy" size={14} />
      </button>
    </div>
  {/if}
</aside>

<style>
  .details {
    width: 248px;
    flex-shrink: 0;
    overflow-y: auto;
    padding: 18px 14px;
    border-inline-start: 1px solid var(--divider-soft);
    display: flex;
    flex-direction: column;
    gap: 14px;
    font-size: var(--text-sm);
  }

  .head {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    text-align: center;
    color: var(--fg-muted);
  }

  .name {
    color: var(--fg);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .sub {
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 6px 10px;
  }

  dt {
    color: var(--fg-subtle);
  }

  dd {
    margin: 0;
    min-width: 0;
    color: var(--fg);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  dd.wrap {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .mono {
    font-family: var(--font-mono);
    font-size: var(--text-xs);
  }

  .muted {
    color: var(--fg-subtle);
  }

  .actions {
    display: flex;
    gap: 6px;
    justify-content: center;
  }
</style>
