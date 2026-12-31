<script lang="ts">
  import { untrack } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import { lang, type Lang, LANGS, locale, switchLang, t } from '../../lib/i18n'
  import { appLock, LOCK_AFTER, MIN_LOCK_PASSWORD } from '../../lib/stores/lock.svelte'
  import { load, save } from '../../lib/stores/persist'
  import {
    ALERTS,
    type BackupMode,
    cleanFontName,
    DOCK_POSITIONS,
    STARTUP_VIEWS,
    DOCK_SIZES,
    type DockSize,
    EDITOR_FONT,
    EDITOR_INDENTS,
    MONO_FAMILIES,
    type MonoFont,
    settings,
    SUDO_FORGET_AFTER,
    TERMINAL_FONT,
    TERMINAL_CURSORS,
    TERMINAL_SCHEMES,
    TERMINAL_SCROLLBACK,
    THEMES,
    WALLPAPER_ACCENTS,
    WALLPAPER_DIM,
    WINDOW_DRAGS,
  } from '../../lib/stores/settings.svelte'
  import DavishMark from '../../lib/ui/DavishMark.svelte'
  import ProfileAvatar from '../../lib/ui/ProfileAvatar.svelte'
  import type { ProfileError } from '../../lib/api/sync'
  import { account, editProfile } from '../../lib/stores/accountProfile.svelte'
  import { MAX_NAME, profile } from '../../lib/stores/profile.svelte'
  import { avatarImage, IMAGE_ACCEPT } from '../../lib/shell/shortcutLook'
  import { wallpaperImage } from '../../lib/stores/wallpaperImage.svelte'
  import { WALLPAPER_ACCEPT, wallpaperFromFile } from '../../lib/wallpaperFile'
  import { claimBack } from '../../lib/ui/backStack'
  import Icon from '../../lib/ui/Icon.svelte'
  import PopupMenu from '../../lib/ui/PopupMenu.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import { isMascotStat, MASCOTS, mascotSrc } from '../../lib/mascot/mood'
  import { moveItem } from '../../lib/shell/dockItems'
  import { type StatId } from '../../lib/shell/statIds'
  import { relaunch } from '../../lib/api/update'
  import { hasRuntime, openURL } from '../../lib/api/runtime'
  import { sudoForget } from '../../lib/api/sudo'
  import { servers } from '../../lib/stores/servers.svelte'
  import { NAMED_PRESETS, type NamedPreset } from '../../lib/perf'
  import { isLinux, isMac } from '../../lib/shell/platform'
  import {
    type McpSnippet,
    type McpStatus,
    mcpSetEnabled,
    mcpSetServers,
    mcpSnippets,
    mcpStatus,
  } from '../../lib/api/mcp'
  import { copyText } from '../../lib/api/clipboard'
  import { type DataFolder, dataFolder, dataFolderReveal } from '../../lib/api/datafolder'
  import { perfCheck } from '../../lib/shell/perfCheck.svelte'
  import { syncDot } from '../../lib/stores/syncDot.svelte'
  import { ui } from '../../lib/stores/ui.svelte'
  import { updates } from '../../lib/stores/updates.svelte'
  import { swatch } from '../terminal/schemes'
  import KeyboardPane from './KeyboardPane.svelte'
  import PaneIcon from './PaneIcon.svelte'
  import SavedLogins from './SavedLogins.svelte'
  import { type Pane, PANES, paneLabel, searchPanes } from './panes'
  import { readingSlots, readingTarget } from './reorder'
  import ThemePreview from './ThemePreview.svelte'
  import type { AppProps } from '../types'

  // GitHub Sponsors, from .github/FUNDING.yml; opened in the system browser.
  const SPONSOR_URL = 'https://github.com/sponsors/2hjaito'

  let { win }: AppProps = $props()
  const ctx = getWindowContext()

  // A color picked outside the swatches. Dragging in the picker fires input
  // on every move; only the color it rests on is applied and saved.
  const customAccent = $derived(
    !(WALLPAPER_ACCENTS as readonly string[]).includes(settings.wallpaperAccent),
  )
  let accentTimer: ReturnType<typeof setTimeout> | undefined
  function pickAccent(color: string) {
    clearTimeout(accentTimer)
    accentTimer = setTimeout(() => settings.set('wallpaperAccent', color.toLowerCase()), 120)
  }
  $effect(() => () => clearTimeout(accentTimer))
  let colorInput = $state<HTMLInputElement>()
  function openPicker() {
    const input = colorInput
    if (!input) return
    // click, not showPicker: WebKit's showPicker loses the anchor and opens
    // the panel in a screen corner; a click opens it under the wheel.
    input.click()
  }

  // Like System Settings: a sidebar of panes, back and forward between the
  // ones visited, and the last one shown again next time.
  const saved = load<Pane>('settingsPane', 'general')
  let history = $state<Pane[]>([PANES.includes(saved) ? saved : 'general'])
  let at = $state(0)
  const pane = $derived(history[at] ?? 'general')

  // Off, Davish never asks for a sudo password (#284), so it also lets go of
  // the ones it holds.
  function setSudoPrompt(on: boolean) {
    settings.set('sudoPrompt', on)
    if (!on) for (const srv of servers.list) void sudoForget(srv.id).catch(() => {})
  }

  function go(p: Pane) {
    if (p === pane) return
    history = [...history.slice(0, at + 1), p]
    at = history.length - 1
    save('settingsPane', p)
  }

  // Another app's "Settings…" link (Saved commands → Terminal).
  $effect(() => {
    const asked = ui.settingsPane as Pane
    if (!asked) return
    untrack(() => {
      ui.settingsPane = ''
      if (PANES.includes(asked)) show(asked)
    })
  })

  function step(dir: 1 | -1) {
    const next = at + dir
    if (next < 0 || next >= history.length) return
    at = next
    save('settingsPane', history[at])
  }

  let query = $state('')
  // The phone app's build (ADR 0050), written out so the desktop folds it.
  // A phone has no menu bar or desktop Dock to set up (its Dock is in
  // Appearance), and no Claude Code beside it for MCP. Keyboard (a hardware
  // keyboard's shortcuts), Performance (the glass costs battery), Editor and
  // Files do apply.
  const isPhone = import.meta.env.MODE === 'mobile'

  /** On a phone, marks a segmented choice "menu" when a segment's label is
   *  cut, so its pop-up menu shows instead; measured again on resize. */
  function fitSegments(node: HTMLElement, on: boolean) {
    if (!on) return
    const seg = node.querySelector<HTMLElement>('.segmented')
    if (!seg) return
    const check = () => {
      node.classList.remove('menu')
      const cut = [...seg.querySelectorAll('button')].some((b) => b.scrollWidth > b.clientWidth + 1)
      node.classList.toggle('menu', cut)
    }
    const ro = new ResizeObserver(check)
    ro.observe(node)
    check()
    return { destroy: () => ro.disconnect() }
  }
  const found = $derived(
    isPhone ? searchPanes(query).filter((p) => !['dock', 'mcp'].includes(p)) : searchPanes(query),
  )

  // On a phone the list of panes takes the screen and a tapped pane covers
  // it, as in a phone's own settings; Back returns to the list.
  let paneOpen = $state(false)
  let mainEl = $state<HTMLElement>()
  function show(p: Pane) {
    go(p)
    if (isPhone) paneOpen = true
  }
  $effect(() => {
    if (isPhone && paneOpen && mainEl && !document.documentElement.hasAttribute('data-wide'))
      return claimBack(mainEl, () => (paneOpen = false))
  })

  // As a phone's own settings: one bar, whose title names the open pane and
  // whose back button returns to the list (AppScreen serves Back first).
  const appTitle = t.apps.settings
  $effect(() => {
    if (!isPhone) return
    win.title =
      paneOpen && !document.documentElement.hasAttribute('data-wide') ? paneLabel(pane) : appTitle
  })

  // Typing shows the first pane that matches unless the current one does.
  function onSearch() {
    const hits = searchPanes(query)
    const first = hits[0]
    if (first && !hits.includes(pane)) go(first)
  }

  function stepEditorFont(dir: 1 | -1) {
    settings.set('editorFontSize', settings.editorFontSize + dir * EDITOR_FONT.step)
  }
  function stepFont(dir: 1 | -1) {
    settings.set('terminalFontSize', settings.terminalFontSize + dir * TERMINAL_FONT.step)
  }

  // A language change needs a restart, so it waits for a confirming click.
  let pickedLang = $state<Lang>(lang)

  const fonts = Object.keys(MONO_FAMILIES) as MonoFont[]
  const dockSizes = Object.keys(DOCK_SIZES) as DockSize[]

  // The menu bar list: drag a row by its handle. The row follows the
  // pointer and the ones it passes slide aside (transforms only, the order
  // is saved on release), or focus the handle and press the arrow keys.
  interface Drag {
    id: StatId
    from: number
    to: number
    /** Where the dragged row is, relative to where it sits in the list. */
    dy: number
    /** The other rows slide by the height of the dragged row. */
    h: number
    slots: ReturnType<typeof readingSlots>
    startY: number
    pointerY: number
    settling: boolean
  }
  let content: HTMLDivElement
  let drag = $state.raw<Drag | null>(null)
  const order = $derived(settings.menubarOrder)

  function dragStart(e: PointerEvent, id: StatId) {
    if (e.button !== 0 || drag) return
    const grip = e.currentTarget
    const row = grip instanceof HTMLElement ? grip.closest('[data-stat]') : null
    if (!(grip instanceof HTMLElement) || !row?.parentElement) return
    grip.setPointerCapture(e.pointerId)
    const from = order.indexOf(id)
    const rows = Array.from(row.parentElement.children, (el) => el.getBoundingClientRect())
    drag = {
      id,
      from,
      to: from,
      dy: 0,
      h: rows[from]!.height,
      slots: readingSlots(rows, from),
      startY: e.clientY + content.scrollTop,
      pointerY: e.clientY,
      settling: false,
    }
  }

  function dragMove(pointerY = drag?.pointerY) {
    if (!drag || drag.settling || pointerY === undefined) return
    const { slots } = drag
    const delta = pointerY + content.scrollTop - drag.startY
    const dy = Math.min(Math.max(delta, slots[0]!.offset), slots[slots.length - 1]!.offset)
    drag = { ...drag, pointerY, dy, to: readingTarget(slots, delta) }
  }

  function dragEnd(save: boolean) {
    const d = drag
    if (!d || d.settling) return
    const to = save ? d.to : d.from
    // The row glides into its slot, then the order is saved.
    drag = { ...d, to, dy: d.slots[to]!.offset, settling: true }
    setTimeout(() => {
      if (to !== d.from) settings.set('menubarOrder', moveItem(order, d.from, to))
      drag = null
    }, 150)
  }

  /** How far a row is drawn from where it sits: the dragged one follows the pointer, the ones it passes move a row. */
  function shift(id: StatId, i: number): number {
    if (!drag) return 0
    if (id === drag.id) return drag.dy
    if (drag.from < drag.to && i > drag.from && i <= drag.to) return -drag.h
    if (drag.from > drag.to && i >= drag.to && i < drag.from) return drag.h
    return 0
  }

  function nudge(e: KeyboardEvent, id: StatId) {
    const d = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0
    if (!d) return
    e.preventDefault()
    const from = order.indexOf(id)
    const to = from + d
    if (to >= 0 && to < order.length) settings.set('menubarOrder', moveItem(order, from, to))
  }

  function toggleStat(id: StatId, on: boolean) {
    const now = settings.menubarStats
    settings.set(
      'menubarStats',
      on ? [...now.filter((s) => s !== id), id] : now.filter((s) => s !== id),
    )
  }
  const backups: BackupMode[] = ['etc', 'always', 'never']

  // The account picture: a file from this computer, cropped square and
  // shrunk (as a shortcut icon), kept only in settings.json.
  let avatarMsg = $state('')
  // The davish.app card (sync beta), once the switch above it is on. Before
  // that nothing is asked: no keychain, no network, and the card's code is
  // never loaded.
  async function loadSyncCard() {
    if (!settings.syncBeta) return null
    const sync = await import('../../lib/api/sync')
    // The pane can be restored while the app is still starting; a failed
    // first ask is retried instead of hiding the card for good.
    let status = null
    for (let i = 0; i < 4 && !status; i++) {
      if (i > 0) await new Promise((r) => setTimeout(r, 400 * i))
      status = await sync.syncStatus().catch((e: unknown) => {
        console.warn('sync status', e)
        return null
      })
    }
    if (!status || status.state === 'off') return null
    try {
      const m = await import('./SyncAccount.svelte')
      return { Card: m.default, status }
    } catch (e) {
      console.warn('sync card', e)
      return null
    }
  }
  const syncCard = $derived(pane === 'account' && settings.syncBeta ? loadSyncCard() : null)

  // The switch for the account features shows only where the build and the
  // run offer them; asking reads the environment, not the keychain.
  let accountsOffered = $state(false)
  $effect(() => {
    if (pane !== 'account') return
    void import('../../lib/api/sync').then(async (s) => {
      accountsOffered = await s.syncAvailable().catch(() => false)
    })
  })

  async function setAccountFeatures(on: boolean) {
    settings.set('syncBeta', on)
    const s = await import('../../lib/api/sync')
    if (on) {
      await s.syncStart().catch(() => {})
      return
    }
    await s.syncStop().catch(() => {})
    syncDot.state = ''
  }

  // Where servers and settings live, in About: the config folder or a
  // portable davish-data folder next to the app (#562).
  let folder = $state<DataFolder | null>(null)
  $effect(() => {
    if (pane !== 'about' || !hasRuntime) return
    void dataFolder()
      .then((f) => (folder = f))
      .catch(() => (folder = null))
  })

  // Settings → MCP (ADR 0048): the switch, the servers an agent may read and
  // the text to add Davish to an agent. Go keeps the choice in mcp.json.
  let mcp = $state<McpStatus | null>(null)
  let mcpMsg = $state('')
  let copied = $state('')
  $effect(() => {
    if (pane !== 'mcp' || !hasRuntime) return
    void mcpStatus()
      .then((s) => (mcp = s))
      .catch((err) => (mcpMsg = toUserError(err).message))
  })

  async function mcpChange(work: () => Promise<McpStatus>) {
    mcpMsg = ''
    try {
      mcp = await work()
    } catch (err) {
      mcpMsg = toUserError(err).message
    }
  }

  function mcpServer(id: string, on: boolean) {
    const now = mcp?.servers ?? []
    void mcpChange(() => mcpSetServers(on ? [...now, id] : now.filter((x) => x !== id)))
  }

  async function copySnippet(sn: McpSnippet) {
    if (!(await copyText(sn.text))) return
    copied = sn.id
    setTimeout(() => (copied = ''), 1500)
  }

  const snippetName = (id: McpSnippet['id']) =>
    id === 'claude'
      ? 'Claude Code'
      : id === 'codex'
        ? 'Codex (~/.codex/config.toml)'
        : t.settings.mcpJson

  let editingName = $state(false)
  // The picture's menu (Choose…, Remove), under the picture like macOS.
  let avatarMenu = $state<{ x: number; y: number } | null>(null)
  let avatarButton = $state<HTMLButtonElement>()
  let avatarInput = $state<HTMLInputElement>()
  function openAvatarMenu() {
    if (!profile.avatar) {
      avatarInput?.click()
      return
    }
    const r = avatarButton?.getBoundingClientRect()
    if (r) avatarMenu = { x: r.left + r.width / 2 - 100, y: r.bottom + 6 }
  }
  // Signed in, a change here goes up to the davish.app account; what went
  // wrong up there shows under the name (the change here stays).
  function upMessage(code: ProfileError | '') {
    if (!code) return
    avatarMsg =
      code === 'email_not_verified'
        ? t.settings.profileUpVerify
        : code === 'uploads_off'
          ? t.settings.profileUpOff
          : t.settings.profileUpFailed
  }
  async function editName(name: string) {
    if (name === profile.name) return
    avatarMsg = ''
    upMessage(await editProfile({ name }))
  }
  async function pickAvatar(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = '' // so the same file can be picked again
    if (!file) return
    try {
      avatarMsg = ''
      upMessage(await editProfile({ avatar: await avatarImage(file) }))
    } catch {
      avatarMsg = t.settings.avatarBad
    }
  }
  // The wallpaper picture: scaled in the browser, kept by Go in a file of its own.
  let pictureMsg = $state('')
  let pictureBusy = $state(false)
  let pictureInput = $state<HTMLInputElement>()
  $effect(() => {
    void wallpaperImage.ensure()
  })
  async function pickPicture(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    pictureBusy = true
    try {
      await wallpaperImage.set(await wallpaperFromFile(file))
      pictureMsg = ''
    } catch {
      pictureMsg = t.settings.wallpaperBad
    } finally {
      pictureBusy = false
    }
  }
  async function removePicture() {
    pictureBusy = true
    try {
      await wallpaperImage.clear()
      pictureMsg = ''
    } catch {
      pictureMsg = t.settings.wallpaperBad
    } finally {
      pictureBusy = false
    }
  }
  // Lock password forms: one at a time (set, change or turn off).
  let lockForm = $state<'change' | 'disable' | null>(null)
  let current = $state('')
  let next = $state('')
  let again = $state('')
  let lockMsg = $state('')
  let lockBusy = $state(false)

  const lockProblem = $derived(
    lockForm === 'disable'
      ? null
      : next.length < MIN_LOCK_PASSWORD
        ? t.settings.lockShort(MIN_LOCK_PASSWORD)
        : next !== again
          ? t.settings.lockMismatch
          : null,
  )

  function closeLockForm() {
    lockForm = null
    current = next = again = ''
  }

  async function saveLock(e: SubmitEvent) {
    e.preventDefault()
    if (lockBusy || (lockForm !== 'disable' && lockProblem)) return
    lockBusy = true
    lockMsg = ''
    try {
      if (lockForm === 'disable') await appLock.disable(current)
      else await appLock.setPassword(current, next)
      closeLockForm()
      lockMsg = t.settings.lockSaved
    } catch (err) {
      lockMsg = toUserError(err).message
    } finally {
      lockBusy = false
    }
  }

  const pctRows = [
    { key: 'alertMem', label: t.settings.alertMem, hint: t.settings.alertMemHint },
    { key: 'alertDisk', label: t.settings.alertDisk, hint: t.settings.alertDiskHint },
  ] as const

  type BoolKnob =
    | 'blur'
    | 'opaque'
    | 'wallpaper'
    | 'wallpaperImage'
    | 'motion'
    | 'widgets'
    | 'noDmabuf'
    | 'noCompositing'
  const perfKnobs: { key: BoolKnob; label: string; hint: string }[] = [
    { key: 'blur', label: t.settings.perfBlur, hint: t.settings.perfBlurHint },
    { key: 'opaque', label: t.settings.perfOpaque, hint: t.settings.perfOpaqueHint },
    { key: 'wallpaper', label: t.settings.perfWallpaper, hint: t.settings.perfWallpaperHint },
    {
      key: 'wallpaperImage',
      label: t.settings.perfWallpaperImage,
      hint: t.settings.perfWallpaperImageHint,
    },
    { key: 'motion', label: t.settings.perfMotion, hint: t.settings.perfMotionHint },
    { key: 'widgets', label: t.settings.perfWidgets, hint: t.settings.perfWidgetsHint },
  ]
  // WebKitGTK workarounds, only on Linux.
  if (isLinux)
    perfKnobs.push(
      { key: 'noDmabuf', label: t.settings.perfNoDmabuf, hint: t.settings.perfNoDmabufHint },
      {
        key: 'noCompositing',
        label: t.settings.perfNoCompositing,
        hint: t.settings.perfNoCompositingHint,
      },
    )
</script>

{#snippet head(label: string, hint?: string)}
  <span class="head">
    <span class="label">{label}</span>
    {#if hint}<small>{hint}</small>{/if}
  </span>
{/snippet}

{#snippet toggle(label: string, hint: string, checked: boolean, set: (on: boolean) => void)}
  <label class="row">
    {@render head(label, hint)}
    <input
      type="checkbox"
      class="switch"
      role="switch"
      {checked}
      onchange={(e) => set(e.currentTarget.checked)}
    />
  </label>
{/snippet}

{#snippet stepper(
  value: number,
  atMin: boolean,
  atMax: boolean,
  smaller: string,
  larger: string,
  step: (dir: 1 | -1) => void,
)}
  <div class="stepper">
    <button aria-label={smaller} disabled={atMin} onclick={() => step(-1)}>
      <Icon name="minus" size={12} strokeWidth={2.2} />
    </button>
    <output aria-live="polite">{value.toLocaleString(locale)}</output>
    <button aria-label={larger} disabled={atMax} onclick={() => step(1)}>
      <Icon name="plus" size={12} strokeWidth={2.2} />
    </button>
  </div>
{/snippet}

{#snippet segmented<T extends string | number>(
  label: string,
  options: readonly T[],
  value: T,
  name: (v: T) => string,
  pick: (v: T) => void,
)}
  <!-- A segmented choice never wraps. On a phone, when a label would not fit
       its segment, the choice becomes a pop-up menu instead, as iOS does. -->
  <div class="seg-wrap" use:fitSegments={isPhone}>
    <div class="segmented" role="radiogroup" aria-label={label}>
      {#each options as o (o)}
        <button role="radio" aria-checked={value === o} onclick={() => pick(o)}>{name(o)}</button>
      {/each}
    </div>
    {#if isPhone}
      <select
        class="input seg-menu"
        aria-label={label}
        value={String(value)}
        onchange={(e) => {
          const v = options.find((o) => String(o) === e.currentTarget.value)
          if (v !== undefined) pick(v)
        }}
      >
        {#each options as o (o)}
          <option value={String(o)}>{name(o)}</option>
        {/each}
      </select>
    {/if}
  </div>
{/snippet}

<!-- The app lock: in Account on the desktop, in Security on a phone. -->
{#snippet lockSection()}
  <h3>{t.settings.lock}</h3>
  <div class="card">
    {#if !appLock.state.enabled}
      <form class="row lockform" onsubmit={saveLock}>
        <small>{t.settings.lockIntro}</small>
        <label class="field">
          <span>{t.settings.lockNew}</span>
          <input class="input" type="password" autocomplete="new-password" bind:value={next} />
        </label>
        <label class="field">
          <span>{t.settings.lockConfirm}</span>
          <input class="input" type="password" autocomplete="new-password" bind:value={again} />
        </label>
        <div class="formfoot">
          <small class="msg">{next ? (lockProblem ?? '') : lockMsg}</small>
          <button class="btn btn-primary" disabled={lockBusy || lockProblem !== null}
            >{t.settings.lockEnable}</button
          >
        </div>
      </form>
    {:else}
      <div class="row">
        {#if isPhone && appLock.state.biometric}
          <span class="head">
            <span class="label">{t.settings.lockOn}</span>
            {#await import('../../mobile/BiometryText.svelte') then m}
              <small><m.default part="hint" /></small>
            {/await}
          </span>
        {:else}
          {@render head(
            t.settings.lockOn,
            appLock.state.biometric ? t.settings.lockOnTouchID : t.settings.lockOnPassword,
          )}
        {/if}
        <button class="btn" onclick={() => appLock.lock()}>{t.settings.lockNow}</button>
      </div>
      <div class="row" class:stack={isPhone}>
        {@render head(t.settings.lockAfter, t.settings.lockAfterHint)}
        {@render segmented(
          t.settings.lockAfter,
          LOCK_AFTER,
          settings.lockAfter,
          (m) => t.settings.lockAfters[m as keyof typeof t.settings.lockAfters],
          (m) => settings.set('lockAfter', m),
        )}
      </div>
      {#if lockForm}
        <form class="row lockform" onsubmit={saveLock}>
          <label class="field">
            <span>{t.settings.lockCurrent}</span>
            <input
              class="input"
              type="password"
              autocomplete="current-password"
              bind:value={current}
            />
            {#if lockForm === 'disable'}<small>{t.settings.lockDisableHint}</small>{/if}
          </label>
          {#if lockForm === 'change'}
            <label class="field">
              <span>{t.settings.lockNew}</span>
              <input class="input" type="password" autocomplete="new-password" bind:value={next} />
            </label>
            <label class="field">
              <span>{t.settings.lockConfirm}</span>
              <input class="input" type="password" autocomplete="new-password" bind:value={again} />
            </label>
          {/if}
          <div class="formfoot">
            <small class="msg"
              >{lockForm === 'change' && next ? (lockProblem ?? '') : lockMsg}</small
            >
            <button type="button" class="btn" onclick={closeLockForm}>{t.lock.cancel}</button>
            <button
              class="btn {lockForm === 'disable' ? 'btn-danger' : 'btn-primary'}"
              disabled={lockBusy || !current || (lockForm === 'change' && lockProblem !== null)}
              >{lockForm === 'disable' ? t.settings.lockDisable : t.settings.lockSave}</button
            >
          </div>
        </form>
      {:else}
        <div class="row lockactions">
          {#if lockMsg}<small class="msg">{lockMsg}</small>{/if}
          <button class="btn" onclick={() => ((lockForm = 'change'), (lockMsg = ''))}
            >{t.settings.lockChange}</button
          >
          <button class="btn" onclick={() => ((lockForm = 'disable'), (lockMsg = ''))}
            >{t.settings.lockDisable}</button
          >
        </div>
      {/if}
    {/if}
  </div>
{/snippet}

<div class="settings">
  <nav class="sidebar" aria-label={t.settings.panes}>
    <TitleBar bare />
    <div class="search">
      <Icon name="search" size={13} />
      <input
        type="search"
        placeholder={t.settings.search}
        aria-label={t.settings.search}
        spellcheck="false"
        bind:value={query}
        oninput={onSearch}
        onkeydown={(e) => {
          if (e.key === 'Escape' && query) {
            e.stopPropagation()
            query = ''
          }
        }}
      />
    </div>
    <div class="items">
      {#each found as p (p)}
        {#if p === 'account' && !query}
          <button
            class="about"
            class:active={pane === 'account'}
            aria-current={pane === 'account' ? 'page' : undefined}
            title={paneLabel('account')}
            onclick={() => show('account')}
          >
            <ProfileAvatar size={36} />
            <span class="about-text">
              <strong>{profile.name || t.settings.account}</strong>
              <small>{t.settings.accountHint}</small>
            </span>
          </button>
        {:else}
          <button
            class="item"
            class:last={p === 'about'}
            class:active={pane === p}
            aria-current={pane === p ? 'page' : undefined}
            aria-label={paneLabel(p)}
            title={paneLabel(p)}
            onclick={() => show(p)}
          >
            <PaneIcon pane={p} />
            <span class="name">{paneLabel(p)}</span>
          </button>
        {/if}
      {/each}
      {#if found.length === 0}
        <p class="none">{t.settings.noResults}</p>
      {/if}
    </div>
  </nav>

  <div class="main" class:open={paneOpen} bind:this={mainEl}>
    <!-- Pointer handlers here only add window dragging, as on the title bar. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="toolbar" onpointerdown={ctx.startDrag} ondblclick={ctx.toggleMaximize}>
      {#if isPhone}
        <button class="back" aria-label={t.settings.back} onclick={() => (paneOpen = false)}>
          <Icon name="chevronLeft" size={18} strokeWidth={2.2} />
        </button>
      {:else}
        <div class="history">
          <button
            aria-label={t.settings.back}
            title={t.settings.back}
            disabled={at === 0}
            onclick={() => step(-1)}
          >
            <Icon name="chevronLeft" size={14} strokeWidth={2.2} />
          </button>
          <span class="sep"></span>
          <button
            aria-label={t.settings.forward}
            title={t.settings.forward}
            disabled={at >= history.length - 1}
            onclick={() => step(1)}
          >
            <Icon name="chevronRight" size={14} strokeWidth={2.2} />
          </button>
        </div>
      {/if}
      <h2 class="title">{paneLabel(pane)}</h2>
    </div>

    <div class="content" bind:this={content} onscroll={() => dragMove()}>
      {#if pane === 'general'}
        <div class="card">
          <div class="row">
            {@render head(t.settings.language, t.settings.languageHint)}
            <!-- A list rather than a segmented control: languages keep being added. -->
            <select class="input pick" aria-label={t.settings.language} bind:value={pickedLang}>
              {#each LANGS as l (l)}
                <option value={l}>{t.settings.langs[l]}</option>
              {/each}
            </select>
          </div>
          {#if pickedLang !== lang}
            <div class="row">
              <small>{t.settings.langRestart}</small>
              <button type="button" class="btn" onclick={() => switchLang(pickedLang)}
                >{t.settings.langApply}</button
              >
            </div>
          {/if}
          {#if isPhone}
            <!-- Servers, with their keys, from the computer by a code (#706). -->
            <div class="row">
              {@render head(t.mobile.scanTitle, t.mobile.scanHint)}
              <button type="button" class="btn" onclick={() => (ui.scanServers = true)}>
                {t.mobile.scanTitle}
              </button>
            </div>
          {/if}
          <!-- A phone opens on the last server; it has no server list to start on. -->
          {#if !isPhone}
            <div class="row stack">
              {@render head(t.settings.startup, t.settings.startupHint)}
              <div class="preset-line">
                {@render segmented(
                  t.settings.startup,
                  STARTUP_VIEWS,
                  settings.startup ?? 'last',
                  (v) => t.settings.startups[v],
                  (v) => settings.set('startup', v),
                )}
              </div>
            </div>
          {/if}
        </div>
      {:else if pane === 'keyboard'}
        <KeyboardPane />
      {:else if pane === 'account'}
        <div class="profile">
          <button
            class="avatar-edit"
            bind:this={avatarButton}
            aria-label={t.settings.avatarPick}
            title={t.settings.avatarPick}
            aria-haspopup={profile.avatar ? 'menu' : undefined}
            onclick={openAvatarMenu}
          >
            <ProfileAvatar size={88} />
            <span class="avatar-cover" aria-hidden="true"><Icon name="camera" size={24} /></span>
          </button>
          <input
            class="file"
            type="file"
            accept={IMAGE_ACCEPT}
            tabindex="-1"
            aria-hidden="true"
            bind:this={avatarInput}
            onchange={pickAvatar}
          />
          {#if editingName}
            <!-- svelte-ignore a11y_autofocus -->
            <input
              class="name-field"
              type="text"
              maxlength={MAX_NAME}
              placeholder={t.settings.profileNamePlaceholder}
              aria-label={t.settings.profileName}
              spellcheck="false"
              autofocus
              value={profile.name}
              onfocus={(e) => e.currentTarget.select()}
              onkeydown={(e) => {
                if (e.key === 'Enter') e.currentTarget.blur()
                if (e.key === 'Escape') {
                  e.currentTarget.value = profile.name
                  editingName = false
                }
              }}
              onblur={(e) => {
                if (editingName) void editName(e.currentTarget.value.trim())
                editingName = false
              }}
            />
          {:else}
            <button
              class="name-field"
              class:empty={!profile.name}
              title={t.settings.profileNameEdit}
              onclick={() => (editingName = true)}
            >
              {profile.name || t.settings.profileNamePlaceholder}
            </button>
          {/if}
          {#if avatarMsg}<small class="msg">{avatarMsg}</small>{/if}
        </div>
        {#if avatarMenu}
          <PopupMenu
            x={avatarMenu.x}
            y={avatarMenu.y}
            label={t.settings.avatarPick}
            anchor={avatarButton}
            actions={[
              { label: t.settings.avatarPick, run: () => avatarInput?.click() },
              {
                label: t.settings.avatarRemove,
                danger: true,
                run: () => void editProfile({ avatar: '' }).then(upMessage),
              },
            ]}
            onclose={() => (avatarMenu = null)}
          />
        {/if}
        <p class="intro">
          {account.follows ? t.settings.profileHintAccount : t.settings.profileHint}
        </p>
        {#if accountsOffered}
          <h3 class="titled">{t.sync.title} <span class="badge">{t.sync.beta}</span></h3>
          <div class="card">
            {@render toggle(
              t.settings.accountFeatures,
              t.settings.accountFeaturesHint,
              settings.syncBeta,
              (on) => void setAccountFeatures(on),
            )}
          </div>
        {/if}
        {#await syncCard then card}
          {#if card}
            {@const Card = card.Card}
            <div class="sync-card">
              <div>
                <Card initial={card.status} />
              </div>
            </div>
          {/if}
        {/await}

        {#if !isPhone}{@render lockSection()}{/if}
      {:else if pane === 'about'}
        <div class="aboutpane">
          <DavishMark size={72} />
          <strong>Davish</strong>
          <small>{t.settings.version(__APP_VERSION__)}</small>
          <p>{t.help.aboutBody}</p>
          <small>{t.settings.license}</small>
        </div>

        <div class="card">
          <div class="row">
            {@render head(t.settings.support, t.settings.supportHint)}
            <button class="btn" onclick={() => openURL(SPONSOR_URL)}
              >{t.settings.supportButton}</button
            >
          </div>
        </div>

        <!-- A phone has no folder to open and no portable copy. -->
        {#if folder && !isPhone}
          <div class="card">
            <div class="row">
              <span class="head">
                <span class="label">{t.settings.dataFolder}</span>
                <small
                  >{folder.portable
                    ? t.settings.dataFolderPortable
                    : t.settings.dataFolderLocal}</small
                >
                <small class="folder-path" dir="ltr">{folder.dir}</small>
              </span>
              <button class="btn" onclick={() => void dataFolderReveal().catch(() => {})}
                >{t.transfers.reveal}</button
              >
            </div>
            {#if !folder.portable && !isMac}
              <p class="intro folder-how">{t.settings.dataFolderHow}</p>
            {/if}
          </div>
        {/if}

        {#if __SELF_UPDATE__}
          <h3>{t.settings.updates}</h3>
          <div class="card">
            {@render toggle(
              t.settings.autoUpdate,
              t.settings.autoUpdateHint,
              settings.autoUpdate,
              (on) => settings.set('autoUpdate', on),
            )}
            <div class="row">
              {@render head(t.settings.version(__APP_VERSION__))}
              <button class="btn" disabled={!hasRuntime} onclick={() => void updates.check(true)}
                >{t.settings.checkNow}</button
              >
            </div>
          </div>
        {:else}
          <p class="intro">{t.settings.version(__APP_VERSION__)}</p>
        {/if}
      {:else if pane === 'appearance'}
        <div class="card">
          <div class="row stack">
            {@render head(t.settings.theme, t.settings.themeHint)}
            <div class="themes" role="radiogroup" aria-label={t.settings.theme}>
              {#each THEMES as th (th)}
                <button
                  class="theme"
                  role="radio"
                  aria-checked={settings.theme === th}
                  onclick={() => settings.set('theme', th)}
                >
                  <span class="preview"><ThemePreview theme={th} /></span>
                  <span>{t.settings.themes[th]}</span>
                </button>
              {/each}
            </div>
          </div>
        </div>

        <h3>{t.settings.wallpaper}</h3>
        <div class="card">
          <div class="row">
            <div class="swatches" role="radiogroup" aria-label={t.settings.wallpaper}>
              <span class="custom-slot">
                <button
                  class="swatch custom"
                  role="radio"
                  aria-checked={customAccent}
                  aria-label={t.settings.wallpaperCustom}
                  title={t.settings.wallpaperCustom}
                  style:--picked={customAccent ? settings.wallpaperAccent : undefined}
                  onclick={openPicker}
                ></button>
                <!-- The native well hides behind the wheel: WebKit draws it square, whatever its opacity. -->
                <input
                  bind:this={colorInput}
                  type="color"
                  tabindex="-1"
                  aria-hidden="true"
                  value={settings.wallpaperAccent}
                  oninput={(e) => pickAccent(e.currentTarget.value)}
                />
              </span>
              {#each WALLPAPER_ACCENTS as c (c)}
                <button
                  class="swatch"
                  role="radio"
                  aria-checked={settings.wallpaperAccent === c}
                  aria-label={t.settings.wallpaperColor(c)}
                  style:background={c}
                  onclick={() => settings.set('wallpaperAccent', c)}
                ></button>
              {/each}
            </div>
          </div>
          <div class="row">
            {@render head(t.settings.wallpaperPicture, t.settings.wallpaperPictureHint)}
            <div class="actions">
              <input
                bind:this={pictureInput}
                type="file"
                accept={WALLPAPER_ACCEPT}
                hidden
                onchange={pickPicture}
              />
              <button
                type="button"
                class="btn"
                disabled={pictureBusy}
                onclick={() => pictureInput?.click()}
                >{wallpaperImage.has
                  ? t.settings.wallpaperChange
                  : t.settings.wallpaperChoose}</button
              >
              {#if wallpaperImage.has}
                <button type="button" class="btn" disabled={pictureBusy} onclick={removePicture}
                  >{t.settings.wallpaperRemove}</button
                >
              {/if}
            </div>
          </div>
          {#if wallpaperImage.has}
            <div class="row">
              {@render head(t.settings.wallpaperDim, t.settings.wallpaperDimHint)}
              <div class="stepper">
                <button
                  aria-label="{t.settings.lower} {t.settings.wallpaperDim}"
                  disabled={settings.wallpaperDim <= WALLPAPER_DIM.min}
                  onclick={() =>
                    settings.set(
                      'wallpaperDim',
                      Math.max(WALLPAPER_DIM.min, settings.wallpaperDim - WALLPAPER_DIM.step),
                    )}
                >
                  <Icon name="minus" size={12} strokeWidth={2.2} />
                </button>
                <output aria-live="polite">{settings.wallpaperDim}%</output>
                <button
                  aria-label="{t.settings.higher} {t.settings.wallpaperDim}"
                  disabled={settings.wallpaperDim >= WALLPAPER_DIM.max}
                  onclick={() =>
                    settings.set(
                      'wallpaperDim',
                      Math.min(WALLPAPER_DIM.max, settings.wallpaperDim + WALLPAPER_DIM.step),
                    )}
                >
                  <Icon name="plus" size={12} strokeWidth={2.2} />
                </button>
              </div>
            </div>
            {#if !settings.knobs.wallpaperImage}
              <div class="row"><small class="msg">{t.settings.wallpaperHidden}</small></div>
            {/if}
          {/if}
          {#if pictureMsg}<div class="row"><small class="msg">{pictureMsg}</small></div>{/if}
        </div>

        <h3>{t.settings.monoFont}</h3>
        <div class="card">
          <div class="row">
            {@render head(t.settings.monoFont, t.settings.monoFontHint)}
            <div class="segmented" role="radiogroup" aria-label={t.settings.monoFont}>
              {#each fonts as f (f)}
                <button
                  role="radio"
                  aria-checked={settings.monoFont === f}
                  style:font-family={MONO_FAMILIES[f]}
                  onclick={() => settings.set('monoFont', f)}>{t.settings.monoFonts[f]}</button
                >
              {/each}
            </div>
          </div>
          {#if settings.monoFont === 'system'}
            <label class="row">
              {@render head(t.settings.systemFont, t.settings.systemFontHint)}
              <input
                class="input fontname"
                type="text"
                spellcheck="false"
                autocomplete="off"
                maxlength="60"
                placeholder={t.settings.systemFontPlaceholder}
                value={settings.systemMonoFont}
                onchange={(e) => {
                  settings.set('systemMonoFont', cleanFontName(e.currentTarget.value))
                  e.currentTarget.value = settings.systemMonoFont
                }}
              />
            </label>
          {/if}
        </div>
      {:else if pane === 'performance'}
        <div class="card">
          <div class="row stack">
            {@render head(t.settings.perfPreset, t.settings.perfPresetHint)}
            <div class="preset-line">
              {@render segmented(
                t.settings.perfPreset,
                NAMED_PRESETS,
                settings.perfPreset as NamedPreset,
                (p) => t.settings.perfPresets[p],
                (p) => settings.usePreset(p),
              )}
              <button
                type="button"
                class="btn"
                disabled={perfCheck.running}
                onclick={() => void perfCheck.start(true)}
              >
                {perfCheck.running ? t.settings.perfChecking : t.settings.perfCheck}
              </button>
            </div>
            {#if settings.perfPreset === 'custom'}
              <small>{t.settings.perfCustom}</small>
            {/if}
            {#if perfCheck.running && perfCheck.probing}
              <small>{t.settings.perfProbing}</small>
            {:else if perfCheck.pick}
              {@const pick = perfCheck.pick}
              <div class="perf-result">
                <small>
                  {t.settings.perfResult(perfCheck.fps, t.settings.perfPresets[pick])}
                  {#if settings.perfPreset === pick}{t.settings.perfOnIt}{/if}
                </small>
                {#if settings.perfPreset !== pick}
                  <button
                    type="button"
                    class="btn btn-primary"
                    onclick={() => settings.usePreset(pick)}
                  >
                    {t.settings.perfUse(t.settings.perfPresets[pick])}
                  </button>
                {/if}
              </div>
            {:else if perfCheck.last === 'slow'}
              <small>{t.settings.perfSlow}</small>
            {:else if perfCheck.last === 'fine'}
              <small>{t.settings.perfFine}</small>
            {/if}
          </div>
        </div>

        <h3>{t.settings.dragTitle}</h3>
        <div class="card">
          <div class="row stack">
            {@render head(t.settings.dragLabel, t.settings.dragHint)}
            <div class="preset-line">
              {@render segmented(
                t.settings.dragLabel,
                WINDOW_DRAGS,
                settings.windowDrag,
                (m) => t.settings.dragModes[m],
                (m) => settings.set('windowDrag', m),
              )}
            </div>
          </div>
          {#if settings.windowDrag === 'outline'}
            {@render toggle(
              t.settings.dragFill,
              t.settings.dragFillHint,
              settings.outlineFill,
              (on) => settings.set('outlineFill', on),
            )}
          {/if}
        </div>

        <h3>{t.settings.perfAdvanced}</h3>
        <div class="card">
          {@render toggle(
            t.settings.perfShadow,
            t.settings.perfShadowHint,
            settings.knobs.shadow === 'short',
            (on) => settings.setKnob('shadow', on ? 'short' : 'deep'),
          )}
          {#each perfKnobs as k (k.key)}
            {@render toggle(k.label, k.hint, settings.knobs[k.key], (on) =>
              settings.setKnob(k.key, on),
            )}
          {/each}
          {#if settings.perfNeedsRestart}
            <div class="row">
              <small>{t.settings.perfRestartHint}</small>
              <button
                type="button"
                class="btn"
                disabled={!hasRuntime}
                onclick={() => void relaunch()}
              >
                {t.settings.perfRestart}
              </button>
            </div>
          {/if}
        </div>
      {:else if pane === 'menubar'}
        <!-- A phone's top bar shows CPU, RAM and Disk, always: only their
             mascots are picked here, with no order or switches. -->
        {#if !isPhone}<p class="intro">{t.settings.menubarStatsHint}</p>{/if}
        <p class="intro">{t.settings.mascotHint}</p>
        <h3>{t.settings.menubarStats}</h3>
        <div class="card readings">
          {#each isPhone ? order.filter((x) => x === 'cpu' || x === 'mem' || x === 'disk') : order as id, i (id)}
            <div
              class="reading"
              class:dragging={drag?.id === id}
              class:settling={drag?.settling}
              data-stat={id}
              style:transform={drag ? `translateY(${shift(id, i)}px)` : undefined}
            >
              {#if !isPhone}
                <button
                  class="grip"
                  aria-label={t.settings.reorder}
                  title={t.settings.reorder}
                  onpointerdown={(e) => dragStart(e, id)}
                  onpointermove={(e) => dragMove(e.clientY)}
                  onpointerup={() => dragEnd(true)}
                  onpointercancel={() => dragEnd(false)}
                  onkeydown={(e) => nudge(e, id)}
                >
                  <svg width="10" height="14" viewBox="0 0 10 14" aria-hidden="true">
                    {#each [2, 7, 12] as y (y)}
                      <circle cx="2.5" cy={y} r="1.3" />
                      <circle cx="7.5" cy={y} r="1.3" />
                    {/each}
                  </svg>
                </button>
              {/if}
              <span class="name">{t.menubar.stats.names[id]}</span>
              {#if isMascotStat(id)}
                {@const choice = settings.menubarMascots[id]}
                <div
                  class="mascot-pick"
                  role="radiogroup"
                  aria-label={t.menubar.stats.names[id]}
                  style:--cols={Math.ceil((MASCOTS.length + 1) / 2)}
                >
                  <button
                    class="mascot-mini"
                    role="radio"
                    aria-checked={choice === 'off'}
                    aria-label={t.settings.mascotOff}
                    title={t.settings.mascotOff}
                    onclick={() => settings.setMascot(id, 'off')}
                  >
                    <span class="mascot-ring"></span>
                  </button>
                  {#each MASCOTS as m (m)}
                    <button
                      class="mascot-mini"
                      role="radio"
                      aria-checked={choice === m}
                      aria-label={t.settings.mascotNames[m]}
                      title={t.settings.mascotNames[m]}
                      onclick={() => settings.setMascot(id, m)}
                    >
                      <img src={mascotSrc(m, 'normal')} alt="" draggable="false" />
                    </button>
                  {/each}
                </div>
              {/if}
              {#if !isPhone}
                <input
                  type="checkbox"
                  class="switch"
                  role="switch"
                  aria-label={t.menubar.stats.names[id]}
                  checked={settings.menubarStats.includes(id)}
                  onchange={(e) => toggleStat(id, e.currentTarget.checked)}
                />
              {/if}
            </div>
          {/each}
        </div>
      {:else if pane === 'dock'}
        <div class="card">
          <div class="row">
            {@render head(t.settings.dockSize, t.settings.dockSizeHint)}
            {@render segmented(
              t.settings.dockSize,
              dockSizes,
              settings.dockSize,
              (s) => t.settings.dockSizes[s],
              (s) => settings.set('dockSize', s),
            )}
          </div>
          <div class="row">
            {@render head(t.settings.dockPosition, t.settings.dockPositionHint)}
            {@render segmented(
              t.settings.dockPosition,
              DOCK_POSITIONS,
              settings.dockPosition,
              (p) => t.settings.dockPositions[p],
              (p) => settings.set('dockPosition', p),
            )}
          </div>
        </div>
        <div class="card">
          {@render toggle(
            t.settings.dockTransparent,
            t.settings.dockTransparentHint,
            settings.dockTransparent,
            (on) => settings.set('dockTransparent', on),
          )}
          {@render toggle(
            t.settings.dockAutohide,
            t.settings.dockAutohideHint,
            settings.dockAutohide,
            (on) => settings.set('dockAutohide', on),
          )}
          {@render toggle(
            t.settings.serverRail,
            t.settings.serverRailHint,
            settings.serverRail,
            (on) => settings.set('serverRail', on),
          )}
          {@render toggle(
            t.settings.dockServerTile,
            t.settings.dockServerTileHint,
            settings.dockServerTile,
            (on) => settings.set('dockServerTile', on),
          )}
        </div>
      {:else if pane === 'terminal'}
        {#if isPhone}
          <!-- The phone's tabs in tmux (mobile/tmux.ts); only the phone loads it. -->
          {#await Promise.all( [import('../../mobile/tmux'), import('../../mobile/keys')] ) then [m, k]}
            <div class="card">
              {@render toggle(t.mobile.tmux, t.mobile.tmuxHint, m.tmuxOn(), m.setTmuxOn)}
              <div class="row stack">
                {@render head(t.mobile.keys, t.mobile.keysHint)}
                <input
                  class="input phone-keys"
                  aria-label={t.mobile.keys}
                  spellcheck="false"
                  autocapitalize="off"
                  autocomplete="off"
                  value={k.keysSpec()}
                  onchange={(e) => k.setKeysSpec(e.currentTarget.value)}
                />
              </div>
            </div>
          {/await}
        {/if}
        <div class="card">
          <div class="row">
            {@render head(t.settings.fontSize, t.settings.fontSizeHint)}
            {@render stepper(
              settings.terminalFontSize,
              settings.terminalFontSize <= TERMINAL_FONT.min,
              settings.terminalFontSize >= TERMINAL_FONT.max,
              t.settings.fontSmaller,
              t.settings.fontLarger,
              stepFont,
            )}
          </div>
          <div class="row stack">
            {@render head(
              t.settings.termScheme,
              settings.terminalScheme === 'davish' && settings.terminalOpaque
                ? `${t.settings.termSchemeHint} ${t.settings.termSchemeSolid}`
                : t.settings.termSchemeHint,
            )}
            <div class="themes" role="radiogroup" aria-label={t.settings.termScheme}>
              {#each TERMINAL_SCHEMES as id (id)}
                {@const sw = swatch(id)}
                <button
                  class="theme"
                  role="radio"
                  aria-checked={settings.terminalScheme === id}
                  onclick={() => settings.set('terminalScheme', id)}
                >
                  <span class="preview">
                    <span class="scheme" style:background={sw.bg} style:color={sw.fg}>
                      <span>
                        <span style:color={sw.accents[0]}>~</span>
                        <span style:color={sw.accents[1]}>$</span> ls
                      </span>
                      <span class="dots">
                        {#each sw.accents as c (c)}<i style:background={c}></i>{/each}
                      </span>
                    </span>
                  </span>
                  <span>{t.settings.termSchemes[id]}</span>
                </button>
              {/each}
            </div>
          </div>
          <label class="row">
            {@render head(t.settings.termFont, t.settings.termFontHint)}
            <input
              class="input fontname"
              type="text"
              spellcheck="false"
              autocomplete="off"
              maxlength="60"
              placeholder={t.settings.termFontPlaceholder}
              value={settings.terminalFont}
              onchange={(e) => {
                settings.set('terminalFont', cleanFontName(e.currentTarget.value))
                e.currentTarget.value = settings.terminalFont
              }}
            />
          </label>
          <div class="row">
            {@render head(t.settings.termCursor)}
            {@render segmented(
              t.settings.termCursor,
              TERMINAL_CURSORS,
              settings.terminalCursor,
              (c) => t.settings.termCursors[c],
              (c) => settings.set('terminalCursor', c),
            )}
          </div>
          {@render toggle(
            t.settings.termBlink,
            t.settings.termBlinkHint,
            settings.terminalBlink,
            (on) => settings.set('terminalBlink', on),
          )}
          {@render toggle(t.settings.prompt, t.settings.promptHint, settings.terminalPrompt, (on) =>
            settings.set('terminalPrompt', on),
          )}
          {@render toggle(t.settings.abbrev, t.settings.abbrevHint, settings.terminalAbbrev, (on) =>
            settings.set('terminalAbbrev', on),
          )}
          {@render toggle(
            t.settings.rightClickActs,
            t.settings.rightClickActsHint,
            settings.terminalRightClickActs,
            (on) => settings.set('terminalRightClickActs', on),
          )}
          {#if isMac}
            {@render toggle(
              t.settings.optionMeta,
              t.settings.optionMetaHint,
              settings.terminalOptionMeta,
              (on) => settings.set('terminalOptionMeta', on),
            )}
          {/if}
          {@render toggle(t.settings.gpu, t.settings.gpuHint, settings.terminalGpu, (on) =>
            settings.set('terminalGpu', on),
          )}
          {@render toggle(
            t.settings.termSolid,
            t.settings.termSolidHint,
            settings.terminalOpaque,
            (on) => settings.set('terminalSolid', on),
          )}
          <div class="row stack">
            {@render head(t.settings.scrollback, t.settings.scrollbackHint)}
            <div class="preset-line">
              {@render segmented(
                t.settings.scrollback,
                TERMINAL_SCROLLBACK,
                settings.terminalScrollback,
                (n) => n.toLocaleString(locale),
                (n) => settings.set('terminalScrollback', n),
              )}
            </div>
          </div>
        </div>
      {:else if pane === 'editor'}
        <div class="card">
          <div class="row">
            {@render head(t.settings.editorFont, t.settings.editorFontHint)}
            {@render stepper(
              settings.editorFontSize,
              settings.editorFontSize <= EDITOR_FONT.min,
              settings.editorFontSize >= EDITOR_FONT.max,
              t.settings.fontSmaller,
              t.settings.fontLarger,
              stepEditorFont,
            )}
          </div>
          {@render toggle(
            t.settings.editorWrap,
            t.settings.editorWrapHint,
            settings.editorWrap,
            (on) => settings.set('editorWrap', on),
          )}
          {@render toggle(
            t.settings.editorLineNumbers,
            t.settings.editorLineNumbersHint,
            settings.editorLineNumbers,
            (on) => settings.set('editorLineNumbers', on),
          )}
          {@render toggle(
            t.settings.editorWhitespace,
            t.settings.editorWhitespaceHint,
            settings.editorWhitespace,
            (on) => settings.set('editorWhitespace', on),
          )}
          <div class="row">
            {@render head(t.settings.editorIndent, t.settings.editorIndentHint)}
            {@render segmented(
              t.settings.editorIndent,
              EDITOR_INDENTS,
              settings.editorIndent,
              (i) => t.settings.editorIndents[i],
              (i) => settings.set('editorIndent', i),
            )}
          </div>
          <div class="row">
            {@render head(t.settings.backup, t.settings.backupHint)}
            {@render segmented(
              t.settings.backup,
              backups,
              settings.editorBackup,
              (b) => t.settings.backups[b],
              (b) => settings.set('editorBackup', b),
            )}
          </div>
        </div>
      {:else if pane === 'files'}
        <div class="card">
          {@render toggle(
            t.settings.filesHidden,
            t.settings.filesHiddenHint,
            settings.filesShowHidden,
            (on) => settings.set('filesShowHidden', on),
          )}
          {@render toggle(
            t.settings.filesFolderSizes,
            t.settings.filesFolderSizesHint,
            settings.filesFolderSizes,
            (on) => settings.set('filesFolderSizes', on),
          )}
        </div>
      {:else if pane === 'alerts'}
        {#if isPhone}
          <!-- Android freezes a background app: keep watching (mobile/watch.svelte.ts). -->
          {#await import('../../mobile/watch.svelte') then w}
            <div class="card">
              {@render toggle(t.mobile.watch, t.mobile.watchHint, w.watch.on, (on) =>
                w.watch.set(on),
              )}
            </div>
          {/await}
        {/if}
        <div class="card">
          {#each pctRows as r (r.key)}
            <div class="row">
              {@render head(r.label, r.hint)}
              <div class="stepper">
                <button
                  aria-label="{t.settings.lower} {r.label}"
                  disabled={settings[r.key] <= ALERTS.pct.min}
                  onclick={() =>
                    settings.set(
                      r.key,
                      Math.max(ALERTS.pct.min, settings[r.key] - ALERTS.pct.step),
                    )}
                >
                  <Icon name="minus" size={12} strokeWidth={2.2} />
                </button>
                <output aria-live="polite">{settings[r.key]}%</output>
                <button
                  aria-label="{t.settings.higher} {r.label}"
                  disabled={settings[r.key] >= ALERTS.pct.max}
                  onclick={() =>
                    settings.set(
                      r.key,
                      Math.min(ALERTS.pct.max, settings[r.key] + ALERTS.pct.step),
                    )}
                >
                  <Icon name="plus" size={12} strokeWidth={2.2} />
                </button>
              </div>
            </div>
          {/each}
          <div class="row stack">
            {@render head(t.settings.alertHold, t.settings.alertHoldHint)}
            <div class="preset-line">
              {@render segmented(
                t.settings.alertHold,
                ALERTS.holds,
                settings.alertHold,
                (h) => t.settings.holds[h] ?? '',
                (h) => settings.set('alertHold', h),
              )}
            </div>
          </div>
        </div>
      {:else if pane === 'security'}
        {#if isPhone}
          <!-- Biometrics before destructive actions (mobile/guard.ts); phone only. -->
          {#await import('../../mobile/guard') then g}
            <div class="card">
              {@render toggle(t.mobile.guard, t.mobile.guardHint, g.guardOn(), g.setGuardOn)}
            </div>
          {/await}
        {/if}
        {#if isPhone}
          {@render lockSection()}
        {:else}
          <div class="card">
            <div class="row">
              {@render head(t.settings.lock, t.settings.lockMoved)}
              <button class="btn" onclick={() => go('account')}>{t.settings.openAccount}</button>
            </div>
          </div>
        {/if}

        <div class="card">
          {@render toggle(
            t.settings.sudoPrompt,
            t.settings.sudoPromptHint,
            settings.sudoPrompt,
            setSudoPrompt,
          )}
          {#if settings.sudoPrompt}
            <div class="row stack">
              {@render head(t.settings.sudoForget, t.settings.sudoForgetHint)}
              <div class="preset-line">
                {@render segmented(
                  t.settings.sudoForget,
                  SUDO_FORGET_AFTER,
                  settings.sudoForgetAfter,
                  (m) => t.settings.sudoForgets[m] ?? '',
                  (m) => settings.set('sudoForgetAfter', m),
                )}
              </div>
            </div>
          {/if}
        </div>

        <div class="card">
          {@render toggle(
            t.settings.gitAvatars,
            t.settings.gitAvatarsHint,
            settings.gitAvatars,
            (on) => settings.set('gitAvatars', on),
          )}
        </div>
        <SavedLogins />
      {:else if pane === 'mcp'}
        <p class="intro">{t.settings.mcpIntro}</p>
        <div class="card">
          {@render toggle(
            t.settings.mcpEnable,
            t.settings.mcpEnableHint,
            mcp?.enabled ?? false,
            (on) => mcpChange(() => mcpSetEnabled(on)),
          )}
          {#if mcp?.busy}<div class="row"><small class="msg">{t.settings.mcpBusy}</small></div>{/if}
          {#if mcpMsg}<div class="row"><small class="msg">{mcpMsg}</small></div>{/if}
        </div>

        {#if mcp?.enabled}
          <h3>{t.settings.mcpServers}</h3>
          <div class="card">
            {#each servers.list as srv (srv.id)}
              {@render toggle(
                srv.name,
                `${srv.user}@${srv.host}`,
                mcp.servers.includes(srv.id),
                (on) => mcpServer(srv.id, on),
              )}
            {:else}
              <div class="row"><small class="msg">{t.settings.mcpNoServers}</small></div>
            {/each}
          </div>
          <p class="intro">{t.settings.mcpServersHint}</p>

          <h3>{t.settings.mcpSetup}</h3>
          <p class="intro">{t.settings.mcpSetupHint}</p>
          <div class="card">
            {#each mcpSnippets(mcp.command) as sn (sn.id)}
              <div class="row stack">
                <span class="snippet-head">
                  <span class="label">{snippetName(sn.id)}</span>
                  <button class="btn" onclick={() => void copySnippet(sn)}
                    >{copied === sn.id ? t.settings.mcpCopied : t.settings.mcpCopy}</button
                  >
                </span>
                <pre class="snippet" dir="ltr">{sn.text}</pre>
              </div>
            {/each}
          </div>
          <p class="intro">{t.settings.mcpWarn}</p>
        {/if}
      {/if}
    </div>
  </div>
</div>

<style>
  /* System Settings: a translucent sidebar of colored tiles beside an
     almost opaque pane of grouped cards. */
  .settings {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .sidebar {
    width: 210px;
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
  }

  .search {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 10px 8px;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    color: var(--fg-subtle);
    transition: box-shadow var(--dur-fast) var(--ease-out);
  }

  .search:focus-within {
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    padding: 0;
    background: none;
    outline: none;
    color: var(--fg);
  }

  .search input::-webkit-search-cancel-button {
    cursor: pointer;
  }

  .items {
    flex: 1;
    min-height: 0;
    padding: 0 10px 10px;
    display: flex;
    flex-direction: column;
    gap: 1px;
    overflow-y: auto;
  }

  .item,
  .about {
    display: flex;
    align-items: center;
    gap: 9px;
    text-align: start;
    border: 0;
    background: none;
    color: inherit;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .about {
    margin-bottom: 8px;
    padding: 6px 8px;
  }

  .about-text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .about-text strong,
  .about-text small {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .about-text strong {
    font-weight: 600;
  }

  .item:hover:not(.active),
  .about:hover:not(.active) {
    background: var(--row-hover);
  }

  .item.active {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .about.active {
    background: var(--sidebar-active);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .none {
    margin: 12px 8px;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--content-bg);
    border-left: 1px solid var(--divider-soft);
  }

  .toolbar {
    height: var(--window-titlebar-h);
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 0 16px;
  }

  .history {
    display: flex;
    align-items: center;
    border-radius: 8px;
    background: var(--fill-soft);
  }

  .history button {
    display: flex;
    padding: 4px 7px;
    border: 0;
    border-radius: 8px;
    background: none;
    color: inherit;
    transition: background var(--dur-fast) var(--ease-out);
  }

  .history button:hover:not(:disabled) {
    background: var(--fill-track);
  }

  .history button:disabled {
    opacity: 0.3;
  }

  .sep {
    width: 1px;
    height: 14px;
    background: var(--divider);
  }

  .title {
    min-width: 0;
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .content {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 6px 20px 20px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  h3 {
    margin: 6px 0 -4px 12px;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--fg-muted);
  }
  /* The account card slides down under its switch, its row growing from
     nothing to its own height; in CSS so it costs no script, and --dur-slow
     is 0 with reduced motion. */
  .sync-card {
    display: grid;
    flex-shrink: 0;
    animation: sync-slide var(--dur-slow) var(--ease-out);
  }
  /* The pane's spacing between the card's parts; hidden overflow so the row
     can be shorter than what it holds while it grows. */
  .sync-card > div {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-height: 0;
    overflow: hidden;
  }
  @keyframes sync-slide {
    from {
      grid-template-rows: 0fr;
      opacity: 0;
    }
    to {
      grid-template-rows: 1fr;
      opacity: 1;
    }
  }
  /* The davish.app heading: its name and a Beta badge, as the card drew it. */
  h3.titled {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .badge {
    padding: 0 6px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: var(--text-xxs);
  }

  /* The account pane opens with the picture, as in System Settings. */
  .profile {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    padding: 8px 0 4px;
  }

  .profile .msg {
    text-align: center;
  }

  /* The picture: hover dims it under a camera; a click changes or removes it. */
  .avatar-edit {
    position: relative;
    display: block;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    cursor: pointer;
  }

  .avatar-cover {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: rgba(0, 0, 0, 0.4);
    color: #fff;
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
    /* A layer of its own from the start: WebKit otherwise moves the camera by a
       half pixel when the fade begins and ends. */
    will-change: opacity;
  }

  .avatar-edit:hover .avatar-cover,
  .avatar-edit:focus-visible .avatar-cover {
    opacity: 1;
  }

  /* A phone has no hover to show the camera: a badge says the photo can be
     changed, as iOS and Android contact cards do. */
  :global([data-phone]) .avatar-cover {
    inset: auto -2px -2px auto;
    width: 32px;
    height: 32px;
    border: 2px solid var(--content-bg);
    background: var(--accent);
    opacity: 1;
  }

  :global([data-phone]) .avatar-cover :global(svg) {
    width: 16px;
    height: 16px;
  }

  .avatar-edit:focus-visible {
    outline: none;
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  /* The name and its field share one box, so editing does not move anything. */
  .name-field {
    box-sizing: border-box;
    width: min(300px, 100%);
    height: 34px;
    padding: 0 10px;
    border: 1px solid transparent;
    border-radius: 8px;
    background: transparent;
    color: var(--fg);
    font: inherit;
    font-size: 18px;
    font-weight: 600;
    text-align: center;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  button.name-field {
    cursor: text;
  }

  button.name-field:hover {
    background: var(--fill-soft);
  }

  button.name-field.empty {
    color: var(--fg-muted);
    font-weight: 500;
  }

  input.name-field {
    border-color: var(--accent);
    background: var(--content-bg);
    box-shadow: 0 0 0 3px var(--accent-soft);
    outline: none;
  }

  .file {
    display: none;
  }

  .aboutpane {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    padding: 12px 24px 4px;
    text-align: center;
  }

  .aboutpane strong {
    margin-top: 6px;
    font-size: var(--text-lg);
    font-weight: 600;
  }

  .aboutpane p {
    max-width: 420px;
    margin: 8px 0 4px;
    font-size: var(--text-sm);
  }

  .item.last {
    margin-top: 10px;
  }

  .intro {
    margin: 0 12px;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .snippet-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .snippet {
    margin: 0;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
  }

  .folder-path {
    font-family: var(--font-mono);
    overflow-wrap: anywhere;
    user-select: text;
  }

  .folder-how {
    margin: 0 0 9px;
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

  .row.stack {
    flex-direction: column;
    align-items: stretch;
    gap: 12px;
  }

  .head {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  small {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .pick {
    flex: none;
    width: auto;
    min-width: 160px;
  }

  .themes {
    display: flex;
    justify-content: space-around;
    gap: 12px;
    flex-wrap: wrap;
  }

  .theme {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    border: 0;
    padding: 0;
    background: none;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .preview {
    padding: 2px;
    border: 2px solid transparent;
    border-radius: 10px;
    transition: border-color var(--dur-fast) var(--ease-out);
  }

  .theme[aria-checked='true'] {
    color: var(--fg);
    font-weight: 600;
  }

  .theme[aria-checked='true'] .preview {
    border-color: var(--accent);
  }

  .theme:hover:not([aria-checked='true']) .preview {
    border-color: var(--divider);
  }

  .fontname {
    flex-shrink: 0;
    width: 200px;
  }

  /* A tile of a terminal scheme: its background, a prompt and three accent dots. */
  .scheme {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    box-sizing: border-box;
    width: 88px;
    height: 56px;
    padding: 8px 9px;
    border-radius: 7px;
    font: 600 11px/1.2 var(--font-mono, monospace);
    text-align: left;
  }

  .scheme .dots {
    display: flex;
    gap: 4px;
  }

  .scheme .dots i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
  }

  /* A choice of a few, like macOS segmented controls. */
  .segmented {
    flex-shrink: 0;
    display: flex;
    flex-wrap: wrap;
    padding: 2px;
    border-radius: 8px;
    background: var(--fill-soft);
  }

  .perf-result {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }

  .preset-line {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }

  .segmented button {
    padding: 3px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    white-space: nowrap;
    transition: background var(--dur-fast) var(--ease-out);
  }

  /* On a phone the segments share one row evenly; never two rows. */
  :global(:root[data-phone]) .segmented {
    flex-wrap: nowrap;
    width: 100%;
  }

  :global(:root[data-phone]) .segmented button {
    flex: 1 1 0;
    min-width: 0;
  }

  .seg-wrap {
    display: contents;
  }

  :global(:root[data-phone]) .seg-wrap {
    display: block;
    width: 100%;
  }

  .seg-menu,
  .seg-wrap:global(.menu) .segmented {
    display: none;
  }

  .seg-wrap:global(.menu) .seg-menu {
    display: block;
    width: 100%;
  }

  .segmented button[aria-checked='true'] {
    background: var(--chart-surface);
    color: var(--fg);
    font-weight: 600;
    box-shadow: var(--switch-knob-shadow);
  }

  .lockform {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
  }

  .formfoot,
  .lockactions {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
  }

  .msg {
    flex: 1;
  }

  /* Segmented − value + control, like the macOS font size stepper. */
  .actions {
    display: flex;
    gap: 8px;
    flex-shrink: 0;
  }

  .stepper {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .stepper button {
    display: flex;
    align-items: center;
    justify-content: center;
    border: 0;
    padding: 6px 8px;
    border-radius: var(--control-radius);
    background: none;
    color: inherit;
    transition: background var(--dur-fast) var(--ease-out);
  }

  .stepper button:hover:not(:disabled) {
    background: var(--fill-track);
  }

  .stepper button:disabled {
    opacity: 0.35;
  }

  .stepper output {
    min-width: 36px;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }

  .reading {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 48px;
    padding: 5px 0;
  }

  .reading + .reading {
    border-top: 1px solid var(--divider-soft);
  }

  /* A narrow phone: the reading's name above, its mascots in a full row
     under it, so eleven choices make two even rows instead of three. */
  :global([data-phone]:not([data-wide])) .reading {
    flex-wrap: wrap;
  }

  :global([data-phone]:not([data-wide])) .reading .name {
    flex-basis: 100%;
  }

  :global([data-phone]:not([data-wide])) .mascot-pick {
    max-width: none;
    justify-content: flex-start;
  }

  /* Rows slide aside while one is dragged; the dragged one has no delay,
     it is held by the pointer. */
  .readings .reading {
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .readings .reading.dragging {
    position: relative;
    z-index: 2;
    transition: none;
    border-radius: 8px;
    background: var(--fill-soft);
    box-shadow: 0 6px 18px rgb(0 0 0 / 0.18);
  }

  .readings .reading.dragging.settling {
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .readings .reading.dragging :global(*) {
    cursor: grabbing;
  }

  .name {
    flex: 1;
    min-width: 0;
  }

  .grip {
    display: grid;
    place-items: center;
    width: 22px;
    height: 32px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--fg-muted);
    cursor: grab;
    touch-action: none;
  }

  .grip:hover {
    background: var(--fill-soft-hover, var(--fill-track));
  }

  .grip:active {
    cursor: grabbing;
  }

  .grip circle {
    fill: currentColor;
  }

  /* Two even rows: Off and the mascots split in half, the longer row on top. */
  .mascot-pick {
    display: flex;
    flex-wrap: wrap;
    width: calc(var(--cols) * 34px + (var(--cols) - 1) * 4px);
    max-width: 60%;
    gap: 4px;
    justify-content: flex-end;
  }

  .mascot-mini {
    display: grid;
    place-items: center;
    width: 34px;
    height: 34px;
    padding: 0;
    border: 2px solid transparent;
    border-radius: 9px;
    background: var(--fill-soft);
    transition: border-color var(--dur-fast) var(--ease-out);
  }

  .mascot-mini[aria-checked='true'] {
    border-color: var(--accent);
  }

  .mascot-mini img {
    width: 100%;
    height: 100%;
  }

  /* The ring, drawn in CSS: the reading's own gauge. */
  .mascot-ring {
    width: 18px;
    height: 18px;
    border-radius: 50%;
    border: 2.5px solid var(--ok);
    border-bottom-color: var(--fill-track);
  }

  .swatches {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }

  .swatch {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: 2px solid var(--glass-border);
    padding: 0;
    transition:
      transform var(--dur-fast) var(--ease-spring),
      box-shadow var(--dur-fast) var(--ease-out);
  }

  .swatch:hover {
    transform: scale(1.12);
  }

  .swatch[aria-checked='true'] {
    border-color: var(--content-bg);
    box-shadow: 0 0 0 2px var(--accent);
  }

  /* Any color: a color wheel, showing the picked color in its middle once chosen. */
  .swatch.custom {
    position: relative;
    cursor: pointer;
    background:
      radial-gradient(circle, var(--picked, transparent) 0 38%, transparent 40%),
      conic-gradient(#ff6b6b, #ffd93d, #6bcb77, #4dd4e6, #4d96ff, #b06bff, #ff6bb5, #ff6b6b);
    /* Inside the border only: under the see-through border the wheel's corners showed as a square. */
    background-clip: padding-box;
  }

  .custom-slot {
    position: relative;
    display: inline-flex;
    isolation: isolate;
  }

  /* Small and centered behind the wheel, so it never shows and the picker opens under the wheel. */
  .custom-slot input {
    position: absolute;
    left: 50%;
    top: 50%;
    z-index: -1;
    width: 12px;
    height: 12px;
    margin: -6px 0 0 -6px;
    padding: 0;
    border: 0;
    opacity: 0;
    pointer-events: none;
  }

  /* A narrow window keeps only the tiles, as in Files and Monitor. */
  @container window (max-width: 560px) {
    .sidebar {
      width: var(--sidebar-rail-w);
    }

    .search,
    .about,
    .name,
    .none {
      display: none;
    }

    .item {
      justify-content: center;
    }

    .row:not(.stack) {
      flex-wrap: wrap;
    }
  }

  /* A phone (ADR 0050): the panes as a full-width list, a pane over it. */
  :global([data-phone]:not([data-wide])) .settings {
    position: relative;
    overflow: hidden;
  }

  :global([data-phone]:not([data-wide])) .sidebar {
    flex: 1;
    width: auto;
  }

  :global([data-phone]:not([data-wide])) .sidebar :global(.titlebar) {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .search {
    margin: 10px 14px;
    padding: 8px 10px;
  }

  /* As a phone's own settings: grouped rows on rounded cards, a hairline
     between rows from the text on, a chevron at the end. The account, the
     panes and About are three groups. */
  :global([data-phone]:not([data-wide])) .items {
    padding: 0 16px 16px;
    gap: 0;
  }

  :global([data-phone]:not([data-wide])) .item,
  :global([data-phone]:not([data-wide])) .about {
    position: relative;
    min-height: 46px;
    padding: 8px 14px;
    border-radius: 0;
    background: var(--fill-soft);
  }

  :global([data-phone]:not([data-wide])) .about {
    margin-bottom: 22px;
    padding-block: 10px;
    border-radius: 12px;
  }

  :global([data-phone]:not([data-wide])) .items > .item:first-child,
  :global([data-phone]:not([data-wide])) .about + .item {
    border-top-left-radius: 12px;
    border-top-right-radius: 12px;
  }

  :global([data-phone]:not([data-wide])) .item:has(+ .item.last),
  :global([data-phone]:not([data-wide])) .item:last-child {
    border-bottom-left-radius: 12px;
    border-bottom-right-radius: 12px;
  }

  :global([data-phone]:not([data-wide])) .item.last {
    margin-top: 22px;
    border-radius: 12px;
  }

  :global([data-phone]:not([data-wide])) .item + .item:not(.last)::before {
    content: '';
    position: absolute;
    top: 0;
    left: 52px;
    right: 0;
    height: 1px;
    background: var(--divider-soft);
  }

  :global([data-phone]:not([data-wide])) .item::after,
  :global([data-phone]:not([data-wide])) .about::after {
    content: '';
    flex: none;
    margin-inline-start: auto;
    width: 8px;
    height: 8px;
    border-top: 2px solid var(--fg-subtle);
    border-right: 2px solid var(--fg-subtle);
    rotate: 45deg;
  }

  :global([data-phone]:not([data-wide])[dir='rtl']) .item::after,
  :global([data-phone]:not([data-wide])[dir='rtl']) .about::after {
    rotate: -135deg;
  }

  /* Nothing is "current" in a list that only opens panes. */
  :global([data-phone]:not([data-wide])) .item.active,
  :global([data-phone]:not([data-wide])) .about.active {
    background: var(--fill-soft);
    color: inherit;
  }

  :global([data-phone]:not([data-wide])) .main {
    position: absolute;
    inset: 0;
    z-index: 2;
    border-left: 0;
    /* Opaque: the list must not show through the pane that covers it. */
    background: linear-gradient(var(--content-bg), var(--content-bg)), var(--wallpaper-base);
    visibility: hidden;
    translate: 100% 0;
    transition:
      translate var(--dur) var(--ease-out),
      visibility 0s var(--dur);
  }

  :global([data-phone]:not([data-wide])) .main.open {
    visibility: visible;
    translate: 0 0;
    transition: translate var(--dur) var(--ease-out);
  }

  :global([data-phone]:not([data-wide])) .toolbar {
    gap: 6px;
    padding: 0 12px 0 6px;
  }

  :global([data-phone]:not([data-wide])) .content {
    padding: 6px 14px 24px;
  }

  /* A tablet shows the panes beside their list: no way back to show. */
  :global([data-wide]) .back {
    display: none;
  }

  .back {
    display: flex;
    padding: 6px;
    border: 0;
    border-radius: 8px;
    background: none;
    color: var(--accent);
  }

  .phone-keys {
    font-family: var(--font-mono);
  }

  /* A phone: the choices and the steppers grow towards a finger's target. */
  :global([data-phone]) .segmented button {
    min-height: 34px;
    padding: 6px 14px;
  }

  :global([data-phone]) .stepper button {
    min-width: 40px;
    min-height: 38px;
  }

  /* A row with a text field put its name and hint in a narrow column beside
     the field on a narrow phone. As a phone's own settings do, the name and
     hint take the width and the field goes under them, as wide. */
  :global([data-phone]:not([data-wide]))
    .row:has(
      input:is([type='text'], [type='password'], [type='number'], [type='url'], :not([type])),
      .segmented
    ) {
    flex-direction: column;
    align-items: stretch;
    gap: 10px;
  }

  /* A row of choices (font, cursor, scrollback…) did the same: the choices
     go under the name and share the width. */
  :global([data-phone]:not([data-wide])) .row > .segmented {
    display: flex;
    width: 100%;
  }

  :global([data-phone]:not([data-wide])) .row > .segmented > button {
    flex: 1;
  }

  :global([data-phone]:not([data-wide]))
    .row:has(input:not([type='checkbox']))
    :is(input:not([type='checkbox']), label:has(input)) {
    width: 100%;
    max-width: none;
  }

  /* The phone's header above has the back button and the pane's name. */
  :global([data-phone]:not([data-wide])) .main > .toolbar {
    display: none;
  }
</style>
