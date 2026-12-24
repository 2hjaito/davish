<script lang="ts">
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import {
    type ArchiveFormat,
    type CompressPlan,
    type Entry,
    filesCompressMany,
    filesPlanCompressMany,
  } from '../../lib/api/files'
  import { t } from '../../lib/i18n'
  import { addShortcut, onSurface } from '../../lib/shell/shortcutActions'
  import { notifications } from '../../lib/stores/notifications.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import PopupMenu, { type Action } from '../../lib/ui/PopupMenu.svelte'
  import { portal } from '../../lib/ui/portal'
  import { hitTest, type Hit, NO_HIT } from '../../lib/ui/radial/radial'
  import RadialMenu, { type RadialItem } from '../../lib/ui/radial/RadialMenu.svelte'
  import { openFileInEditor, openSQLite, openTerminalAt } from '../../lib/wm/intents.svelte'
  import {
    ACTIONS,
    type ActionId,
    blankMenu,
    folderMenu,
    FORMATS,
    menuFor,
    needsShell,
    type MenuId,
    petalsFor,
    runLine,
  } from './actions'
  import CompressDialog from './CompressDialog.svelte'
  import DeleteDialog from './DeleteDialog.svelte'
  import DeleteManyDialog from './DeleteManyDialog.svelte'
  import MoveDialog from './MoveDialog.svelte'
  import PermDialog from './PermDialog.svelte'
  import type { DragPhase } from './FileList.svelte'
  import { baseName, parentPath } from './listing'
  import NewEntryDialog from './NewEntryDialog.svelte'
  import type { DropTarget } from './remotes.svelte'
  import RenameDialog from './RenameDialog.svelte'

  interface Props {
    serverID: string
    /** The folder on screen, for "Open Terminal here" with nothing selected. */
    cwd: string | null
    /** The window: dragging out of it cancels the menu. */
    bounds: () => DOMRect | undefined
    /** Something changed on the server; reload and select path if given. */
    onchanged: (select: string | null) => void
    /** A short confirmation for the path bar. */
    onflash: (text: string) => void
    /** Another server's folder under the pointer, where a drag can copy to. */
    dropAt?: (x: number, y: number) => DropTarget | null
    /** The drop target the drag is over, to highlight; null when none. */
    onhover?: (target: DropTarget | null) => void
    /** Entries were dropped on another server's folder. */
    ondropcopy?: (entries: Entry[], target: DropTarget) => void
    /** Asks which server to copy entries to. */
    oncopyto?: (entries: Entry[]) => void
    /** The folder row of this server under the pointer, for a drag of several. */
    folderAt?: (x: number, y: number) => Entry | null
    /** The folder row a drag of several is over, to highlight; null when none. */
    onhoverfolder?: (path: string | null) => void
    /** Opens the entry, as a double-click does. */
    onopen: (entry: Entry) => void
    /** Opens a folder in a new tab of this window. */
    onopentab?: (entry: Entry) => void
    /** Opens the entry through sudo, after showing the command. */
    onopensudo: (entry: Entry) => void
    /** Downloads the selection, which the right-click menu just set. */
    ondownload: () => void
    /** False on an SFTP-only server: no terminal, compress, or sudo. */
    shell?: boolean
  }

  let {
    serverID,
    cwd,
    bounds,
    onchanged,
    onflash,
    dropAt,
    onhover,
    ondropcopy,
    oncopyto,
    folderAt,
    onhoverfolder,
    onopen,
    onopentab,
    onopensudo,
    ondownload,
    shell = true,
  }: Props = $props()

  let dialog = $state<
    { kind: 'rename' | 'delete'; entry: Entry } | { kind: 'compress'; entries: Entry[] } | null
  >(null)
  let menu = $state<{
    entry: Entry
    x: number
    y: number
    hit: Hit
    /** Over another server's folder: the menu steps aside for the drop. */
    target: DropTarget | null
    /** Out of the window: the file follows the pointer, to the wallpaper. */
    away: { x: number; y: number; over: boolean } | null
    /** Several rows dragged: no menu, only a drop on another server's folder. */
    many?: Entry[]
    /** Where the pointer is, for the label that follows a drag of several. */
    at?: { x: number; y: number }
    /** A folder of this list a drag of several is over: dropping there moves. */
    folder?: Entry | null
  } | null>(null)

  const shellTip = t.files.sftpOnlyNeedsShell
  const locked = (id: MenuId) => !shell && needsShell(id)

  const items = $derived<RadialItem[]>(
    menu
      ? petalsFor(menu.entry).map((id) => ({
          id,
          label: t.files.actions[id],
          icon: ACTIONS[id].icon,
          disabled: locked(id),
          title: locked(id) ? shellTip : undefined,
          children:
            id === 'compress' && !locked(id)
              ? FORMATS.map((f) => ({ id: f.id, label: f.label }))
              : undefined,
        }))
      : [],
  )

  /** entry is null for empty space, which stands for the folder on screen. */
  /** A folder named in the sidebar or the path bar, maybe of another server. */
  interface Folder {
    path: string
    serverID: string
    open: () => void
    /** Opens it in a new tab of this window; only for this server's folders. */
    openTab?: () => void
  }

  let context = $state<{
    entry: Entry | null
    folder?: Folder
    /** Several rows selected: the menu acts on all of them. */
    many?: Entry[]
    x: number
    y: number
  } | null>(null)
  let removing = $state<Entry[] | null>(null)
  /** The permissions dialog: the entries it changes and the links left out. */
  let perms = $state<{ entries: Entry[]; links: number } | null>(null)
  /** The move dialog: what moves and the folder offered first. */
  let moving = $state<{ entries: Entry[]; dest: string } | null>(null)
  let creating = $state<'file' | 'folder' | null>(null)

  /** Opens the right-click menu of entry, or of the folder when null. */
  export function showMenu(entry: Entry | null, x: number, y: number) {
    context = { entry, x, y }
  }

  /** Opens the right-click menu of several selected rows. */
  export function showManyMenu(entries: Entry[], x: number, y: number) {
    context = { entry: null, many: entries, x, y }
  }

  /** Asks how to archive entries, all in one folder, into one file. */
  export function compressMany(entries: Entry[]) {
    if (shell && entries.length > 0) dialog = { kind: 'compress', entries }
  }

  /** Asks where to move entries, offering dest (the folder on screen by default). */
  export function moveTo(entries: Entry[], dest = cwd ?? '/') {
    if (entries.length > 0) moving = { entries, dest }
  }

  /** Opens the permissions of entries; links are left out and counted. */
  export function permissions(entries: Entry[]) {
    if (!shell) return
    const kept = entries.filter((e) => e.kind !== 'link')
    if (kept.length > 0) perms = { entries: kept, links: entries.length - kept.length }
  }

  /** Asks to delete every entry, listing each one first. */
  export function removeMany(entries: Entry[]) {
    if (entries.length > 0) removing = entries
  }

  /** Opens the right-click menu of a folder in the sidebar or the path bar. */
  export function showFolderMenu(folder: Folder, x: number, y: number) {
    context = { entry: null, folder, x, y }
  }

  /** Asks for the name of a new file or folder in the folder on screen. */
  export function create(kind: 'file' | 'folder') {
    creating = kind
  }

  function blankAction(id: MenuId): Action {
    const here = cwd ?? ''
    const run: Partial<Record<MenuId, () => void>> = {
      newFile: () => create('file'),
      newFolder: () => create('folder'),
      terminal: () => act('terminal', null),
      desktop: () => void pin(here),
      copyPath: () => copyPath(here),
      refresh: () => onchanged(null),
    }
    const label =
      id === 'newFile' || id === 'newFolder' || id === 'refresh'
        ? t.files[id]
        : id === 'terminal' || id === 'desktop' || id === 'copyPath'
          ? t.files.actions[id]
          : ''
    return { label, run: run[id] ?? (() => {}) }
  }

  function folderAction(id: MenuId, f: Folder): Action {
    const run: Partial<Record<MenuId, () => void>> = {
      open: f.open,
      openTab: f.openTab,
      terminal: () => openTerminalAt(f.serverID, f.path),
      desktop: () => void pin(f.path),
      copyPath: () => copyPath(f.path),
    }
    const label =
      id === 'openTab'
        ? t.files.tabs.open
        : id === 'open'
          ? t.files.open
          : id === 'terminal' || id === 'desktop' || id === 'copyPath'
            ? t.files.actions[id]
            : ''
    return { label, run: run[id] ?? (() => {}) }
  }

  function hold(id: MenuId, action: Action): Action {
    if (!locked(id)) return action
    return { ...action, disabled: true, title: shellTip, run: () => {} }
  }

  function menuAction(id: MenuId, entry: Entry): Action {
    if (id === 'open') return { label: t.files.open, run: () => onopen(entry) }
    if (id === 'openTab') return { label: t.files.tabs.open, run: () => onopentab?.(entry) }
    if (id === 'sudoOpen') return { label: t.files.openWithSudo, run: () => onopensudo(entry) }
    if (id === 'download') return { label: t.files.download, run: ondownload }
    if (id === 'permissions') return { label: t.files.perm.menu, run: () => permissions([entry]) }
    if (id === 'move') return { label: t.files.move.menu, run: () => moveTo([entry]) }
    if (id === 'database')
      return { label: t.files.openInDatabase, run: () => openSQLite(serverID, entry.path) }
    if (id === 'run')
      return {
        label: t.common.runInTerminal,
        run: () => openTerminalAt(serverID, parentPath(entry.path), runLine(entry)),
      }
    if (id === 'newFile' || id === 'newFolder' || id === 'refresh') return blankAction(id)
    return {
      label: t.files.actions[id],
      run: () => act(id, entry),
      danger: id === 'delete',
    }
  }

  const contextActions = $derived.by(() => {
    if (!context) return []
    const { entry, folder, many } = context
    if (many)
      return [
        { label: t.files.downloadMany(many.length), run: ondownload },
        { label: t.files.copyToManyAction(many.length), run: () => oncopyto?.(many) },
        hold('compress', {
          label: t.files.compressManyAction(many.length),
          run: () => compressMany(many),
        }),
        { label: t.files.move.menu, run: () => moveTo(many) },
        hold('permissions', { label: t.files.perm.menu, run: () => permissions(many) }),
        null,
        { label: t.files.deleteManyAction(many.length), run: () => removeMany(many), danger: true },
      ]
    if (folder)
      return folderMenu(folder.serverID === serverID).map((id) =>
        id === null ? null : hold(id, folderAction(id, folder)),
      )
    return entry
      ? menuFor(entry).map((id) => (id === null ? null : hold(id, menuAction(id, entry))))
      : blankMenu().map((id) => (id === null ? null : hold(id, blankAction(id))))
  })

  /** Follows a drag from the file list (FileList's ondrag). */
  export function drag(entry: Entry, phase: DragPhase, x: number, y: number, many?: Entry[]) {
    if (phase === 'start') {
      menu = { entry, x, y, hit: NO_HIT, target: null, away: null, many, at: { x, y } }
      return
    }
    if (!menu) return
    if (phase === 'cancel') {
      menu = null
      onhover?.(null)
      onhoverfolder?.(null)
      return
    }
    const target = dropAt?.(x, y) ?? null
    menu.at = { x, y }
    if (phase === 'move' && target) {
      if (menu.target?.serverID !== target.serverID || menu.target.path !== target.path) {
        menu.target = target
        onhover?.(target)
      }
      return
    }
    if (menu.target && !target) {
      menu.target = null
      onhover?.(null)
    }
    if (phase === 'end' && target) {
      const dropped = menu.many ?? [entry]
      menu = null
      onhover?.(null)
      ondropcopy?.(dropped, target)
      return
    }
    // Several rows go to another server's folder (copy) or to a folder of
    // this list (move, asked first); anywhere else is a cancel.
    if (menu.many) {
      const dragged = menu.many
      const over = target ? null : (folderAt?.(x, y) ?? null)
      const folder = over && !dragged.some((e) => e.path === over.path) ? over : null
      if (folder?.path !== menu.folder?.path) {
        menu.folder = folder
        onhoverfolder?.(folder?.path ?? null)
      }
      if (phase === 'end') {
        menu = null
        onhoverfolder?.(null)
        if (folder) moveTo(dragged, folder.path)
      }
      return
    }
    if (phase === 'move') {
      const b = bounds()
      // Out of the window is the way to the wallpaper; other servers are
      // reached through the sidebar.
      if (b && (x < b.left || x > b.right || y < b.top || y > b.bottom)) {
        menu.hit = NO_HIT
        menu.away = { x, y, over: onSurface(x, y) }
        return
      }
      menu.away = null
      menu.hit = hitTest(
        x - menu.x,
        y - menu.y,
        items.length,
        (i) => items[i]?.children?.length ?? 0,
      )
      return
    }
    if (menu.away) {
      menu = null
      if (onSurface(x, y)) void pin(entry.path, { x, y })
      return
    }
    // Released: run what is under the pointer; the center or nothing cancels.
    const { hit } = menu
    const item = hit.petal === null ? undefined : items[hit.petal]
    menu = null
    if (!item || item.disabled) return
    const sub = hit.sub === null ? undefined : item.children?.[hit.sub]
    act(item.id as ActionId, entry, sub?.id as ArchiveFormat | undefined)
  }

  /** Puts entry on the desktop, at the drop point when dragged there. */
  async function pin(path: string, at?: { x: number; y: number }) {
    try {
      const added = await addShortcut(serverID, path, at)
      onflash(added ? t.files.pinned : t.files.alreadyPinned)
    } catch (e) {
      notifications.add({
        id: `pin-${path}`,
        level: 'error',
        title: t.shortcuts.addFailed,
        body: toUserError(e).message,
        serverID,
        at: Date.now(),
      })
    }
  }

  /**
   * Runs an action on entry, from the menu or a shortcut. Destructive ones
   * open their confirmation dialog first.
   */
  export function act(id: ActionId, entry: Entry | null, format?: ArchiveFormat) {
    if (!shell && needsShell(id)) return
    if (id === 'editor') {
      if (entry && !entry.dir) openFileInEditor(serverID, entry.path)
      return
    }
    if (id === 'desktop') {
      if (entry) void pin(entry.path)
      return
    }
    if (id === 'terminal') {
      const dir = entry?.dir ? entry.path : cwd
      if (dir) openTerminalAt(serverID, dir)
      return
    }
    if (!entry) return
    switch (id) {
      case 'copyPath':
        copyPath(entry.path)
        return
      case 'compress':
        if (format) void compressNow([entry], format)
        else dialog = { kind: 'compress', entries: [entry] }
        return
      case 'rename':
      case 'delete':
        dialog = { kind: id, entry }
    }
  }

  function copyPath(path: string) {
    void copyText(path).then((ok) => onflash(ok ? t.files.copied : t.files.copyFailed))
  }

  async function compressNow(entries: Entry[], format: ArchiveFormat) {
    try {
      const plan = await filesPlanCompressMany(serverID, paths(entries), format)
      await runCompress(entries, format, plan)
    } catch (e) {
      failed(entries, e)
    }
  }

  const paths = (entries: Entry[]) => entries.map((e) => e.path)
  /** One entry by name, several by count. */
  const named = (entries: Entry[]) =>
    entries.length === 1 ? (entries[0]?.name ?? '') : t.files.count(entries.length)

  async function runCompress(entries: Entry[], format: ArchiveFormat, plan: CompressPlan) {
    dialog = null
    const id = `compress-${serverID}-${entries[0]?.path ?? ''}`
    const note = { id, serverID, at: Date.now() }
    notifications.add({
      ...note,
      level: 'info',
      title: t.files.compressing,
      body: baseName(plan.output),
    })
    try {
      const done = await filesCompressMany(serverID, paths(entries), format, plan)
      notifications.add({
        ...note,
        level: 'info',
        title: t.files.compressed(baseName(done.output)),
        body: '',
        at: Date.now(),
      })
      onchanged(done.output)
    } catch (e) {
      failed(entries, e, plan)
    }
  }

  function failed(entries: Entry[], e: unknown, plan?: CompressPlan) {
    const ue = toUserError(e)
    // A folder we may not write to: offer the same archiver with sudo.
    const sudo = ue.code === 'FS_PERMISSION_DENIED' ? plan?.sudo : undefined
    notifications.add({
      id: `compress-${serverID}-${entries[0]?.path ?? ''}`,
      level: 'error',
      title: t.files.compressFailed(named(entries)),
      body: ue.message,
      serverID,
      at: Date.now(),
      action: sudo
        ? { label: t.common.runInTerminal, run: () => openTerminalAt(serverID, undefined, sudo) }
        : undefined,
    })
  }
</script>

{#if context}
  <PopupMenu
    x={context.x}
    y={context.y}
    label={context.many
      ? t.files.nSelected(context.many.length)
      : (context.folder?.path ?? context.entry?.name ?? cwd ?? '')}
    actions={contextActions}
    onclose={() => (context = null)}
  />
{/if}

{#if menu?.away}
  <div
    use:portal
    class="away glass glass-strong"
    class:over={menu.away.over}
    style:transform="translate({menu.away.x + 14}px, {menu.away.y + 14}px)"
  >
    <Icon name={menu.entry.dir ? 'folder' : 'file'} size={14} />
    <span class="name">{menu.entry.name}</span>
    <span class="hint">{menu.away.over ? t.files.dropDesktopHere : t.files.dropDesktop}</span>
  </div>
{/if}

{#if menu?.many && menu.at && !menu.target}
  <div
    use:portal
    class="away glass glass-strong"
    style:transform="translate({menu.at.x + 14}px, {menu.at.y + 14}px)"
  >
    <Icon name="file" size={14} />
    <span class="name">{t.files.count(menu.many.length)}</span>
    <span class="hint"
      >{menu.folder ? t.files.move.dropHere(menu.folder.name) : t.files.dragManyHint}</span
    >
  </div>
{/if}
{#if menu && !menu.many && !menu.target && !menu.away}
  <RadialMenu
    x={menu.x}
    y={menu.y}
    {items}
    hit={menu.hit}
    title={menu.entry.name}
    icon={menu.entry.dir ? 'folder' : 'file'}
    hint={t.files.dragHint}
  />
{/if}

<NewEntryDialog
  {serverID}
  dir={cwd}
  kind={creating}
  onclose={() => (creating = null)}
  ondone={(path) => {
    creating = null
    onchanged(path)
  }}
/>
<DeleteDialog
  {serverID}
  entry={dialog?.kind === 'delete' ? dialog.entry : null}
  onclose={() => (dialog = null)}
  ondone={() => {
    dialog = null
    onchanged(null)
  }}
/>
<DeleteManyDialog
  {serverID}
  entries={removing}
  onclose={(removed) => {
    removing = null
    if (removed > 0) onchanged(null)
  }}
/>
<MoveDialog
  {serverID}
  entries={moving?.entries ?? null}
  dest={moving?.dest ?? ''}
  onclose={(moved, all) => {
    const n = moving?.entries.length ?? 0
    moving = null
    if (!moved) return
    onchanged(null)
    if (all) onflash(t.files.move.done(n))
  }}
/>
<PermDialog
  {serverID}
  entries={perms?.entries ?? null}
  links={perms?.links ?? 0}
  onclose={(changed) => {
    perms = null
    if (changed) onchanged(null)
  }}
/>
<RenameDialog
  {serverID}
  entry={dialog?.kind === 'rename' ? dialog.entry : null}
  onclose={() => (dialog = null)}
  ondone={(path) => {
    dialog = null
    onchanged(path)
  }}
/>
<CompressDialog
  {serverID}
  entries={dialog?.kind === 'compress' ? dialog.entries : null}
  onclose={() => (dialog = null)}
  onconfirm={(es, format, plan) => void runCompress(es, format, plan)}
/>

<style>
  /* Above every window, dialogs aside; the wallpaper must stay hit-testable. */
  .away {
    position: fixed;
    top: 0;
    left: 0;
    z-index: 9000;
    display: flex;
    align-items: center;
    gap: 6px;
    max-width: 320px;
    padding: 6px 10px;
    border-radius: var(--control-radius);
    font-size: var(--text-sm);
    white-space: nowrap;
    pointer-events: none;
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    font-weight: 600;
  }

  .hint {
    color: var(--fg-muted);
  }

  .over .hint {
    color: var(--accent);
  }
</style>
