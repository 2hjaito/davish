<script lang="ts">
  import { tick, untrack } from 'svelte'

  import { CATEGORY, CATEGORIES, gridMove, grouped, type Category } from '../../apps/categories'
  import { launcherApps as apps, isAvailable, platformName } from '../../apps/registry'
  import type { Platform, ServerProtocol } from '../api/servers'
  import type { AppDef } from '../../apps/types'
  import { lang, t } from '../i18n'
  import { score } from '../spotlight/search'
  import { dockPins } from '../stores/dock.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Icon from '../ui/Icon.svelte'
  import PopupMenu, { type Action as MenuAction } from '../ui/PopupMenu.svelte'
  import { portal } from '../ui/portal'
  import { recentApps } from '../stores/recentApps.svelte'
  import { caps } from '../stores/caps.svelte'
  import { servers } from '../stores/servers.svelte'
  import { rightsReason } from './rights'
  import { isUnpin } from './dockPins'
  import { choiceLabel } from './pinLabels'

  interface Props {
    open: boolean
    /** The open server, whose pins the + and − buttons change; '' when there is none. */
    serverID: string
    /** Its name, for the "only on" choices. */
    serverName: string
    /** The active server's OS; apps that do not run there are shown disabled. */
    platform?: Platform
    /** SFTP-only greys out every app that needs a shell. */
    protocol?: ServerProtocol
    onclose: () => void
    onlaunch: (app: AppDef) => void
  }

  let { open, serverID, serverName, platform, protocol, onclose, onlaunch }: Props = $props()

  /** Tiles per row; arrow keys move by this much up and down. */
  const COLS = 5

  let query = $state('')
  let index = $state(0)
  let tab = $state<'all' | Category>('all')
  /** The pin or reset button's menu: where to pin, remove or reset. Above Launchpad's backdrop. */
  let menu = $state<{
    x: number
    y: number
    label: string
    actions: MenuAction[]
    anchor: HTMLElement
    below: boolean
  } | null>(null)
  let input = $state<HTMLInputElement>()
  let panel = $state<HTMLElement>()
  const gridId = $props.id()

  // A search looks in every group, best match first. Otherwise "All"
  // shows each group under its name, and a group tab shows only it.
  const sections = $derived.by(
    (): { category: Category | null; label?: string; apps: AppDef[] }[] => {
      if (query.trim()) {
        const found = apps
          .map((a) => ({ a, s: score(query, a.label) }))
          .filter((x) => x.s > 0)
          .sort((x, y) => y.s - x.s)
          .map((x) => x.a)
        return found.length ? [{ category: null, apps: found }] : []
      }
      if (tab === 'all') {
        // The apps opened last come first, once there are any.
        const recent = recentApps.ids
          .map((id) => apps.find((a) => a.id === id))
          .filter((a) => a !== undefined)
        const all = grouped(apps)
        return recent.length
          ? [{ category: null, label: t.launchpad.recent, apps: recent }, ...all]
          : all
      }
      return [{ category: null, apps: apps.filter((a) => CATEGORY[a.id] === tab) }]
    },
  )
  const shown = $derived(sections.flatMap((x) => x.apps))
  // Where each section starts in shown.
  const starts = $derived.by(() => {
    let n = 0
    return sections.map((x) => (n += x.apps.length) - x.apps.length)
  })

  $effect(() => {
    if (!open) return
    untrack(() => {
      query = ''
      index = 0
      menu = null
      requestAnimationFrame(() => input?.focus())
    })
  })

  $effect(() => {
    void shown.length
    untrack(() => (index = Math.min(index, Math.max(0, shown.length - 1))))
  })

  // Keep the selected tile in view when the arrows move past the edge.
  $effect(() => {
    void index
    void tick().then(() =>
      panel?.querySelector('.cell.active')?.scrollIntoView({ block: 'nearest' }),
    )
  })

  function pickTab(next: 'all' | Category) {
    tab = next
    query = ''
    index = 0
    input?.focus()
  }

  // Another server's pins: the menu's choices and names were for the last one.
  $effect(() => {
    void serverID
    untrack(() => {
      if (menu) closeMenu()
    })
  })

  // A press on the dim area that only closes an open menu: the click that
  // follows it must not close Launchpad too.
  let dismissing = false

  // The keyboard goes back to the search box, where the arrows and Escape work.
  function closeMenu() {
    menu = null
    input?.focus()
  }

  // + pins and − removes. Where is asked in a menu by the button, unless
  // there is one answer: no server open, or a pin of this server alone.
  function pinPressed(e: MouseEvent, app: AppDef, pinned: boolean) {
    const choices = dockPins.choices(app.id, serverID).filter((c) => isUnpin(c) === pinned)
    const [only] = choices
    if (choices.length === 1 && only) {
      dockPins.apply(only, app.id, serverID)
      return
    }
    const anchor = e.currentTarget as HTMLElement
    if (menu?.anchor === anchor) return closeMenu()
    const r = anchor.getBoundingClientRect()
    menu = {
      x: r.left,
      y: r.bottom + 4,
      label: app.label,
      anchor,
      below: true,
      actions: choices.map((c) => ({
        label: choiceLabel(c, serverName),
        run: () => dockPins.apply(c, app.id, serverID),
      })),
    }
  }

  // The menu's choice is the confirmation that clicking twice used to be.
  function resetPressed(e: MouseEvent) {
    const anchor = e.currentTarget as HTMLElement
    if (menu?.anchor === anchor) return closeMenu()
    const r = anchor.getBoundingClientRect()
    const actions: MenuAction[] = [{ label: t.launchpad.resetAll, run: () => dockPins.resetAll() }]
    if (serverID) {
      actions.push({
        label: t.launchpad.resetOn(serverName),
        run: () => dockPins.resetOn(serverID),
        disabled: !dockPins.hasOwn(serverID),
      })
    }
    menu = { x: r.right, y: r.top - 4, label: t.launchpad.resetDock, anchor, below: false, actions }
  }

  // What the login account may do here (ADR 0057, step 5b).
  const accountCaps = $derived(
    caps.of(serverID, servers.list.find((s) => s.id === serverID)?.state === 'connected'),
  )

  // A WSL distribution has no sshd, so the apps that need SFTP, a tunnel or
  // a terminal are not offered there.
  const kind = $derived(servers.kindOf(serverID))

  /** Why an app that is not usable cannot run here, for its tooltip. */
  function whyNot(app: AppDef): string {
    const rights = rightsReason(app.id, accountCaps)
    if (rights) return rights
    if (protocol === 'sftp') return t.launchpad.unavailableSFTP
    if (protocol === 'rdp') return t.launchpad.unavailableRDP
    if (kind === 'wsl') return t.launchpad.unavailableWSL
    return t.launchpad.unavailable(platformName[platform ?? 'unknown'])
  }

  function choose(app: AppDef | undefined) {
    if (!app || !isAvailable(app, platform, protocol, kind) || rightsReason(app.id, accountCaps))
      return
    onclose()
    onlaunch(app)
  }

  const arrows = ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'] as const
  type Arrow = (typeof arrows)[number]
  const isArrow = (k: string): k is Arrow => (arrows as readonly string[]).includes(k)

  function onkeydown(e: KeyboardEvent) {
    if (isArrow(e.key)) {
      // Left and right stay in the text while there is a query to edit.
      if ((e.key === 'ArrowLeft' || e.key === 'ArrowRight') && query) return
      e.preventDefault()
      const key =
        lang === 'ar' && e.key === 'ArrowLeft'
          ? 'ArrowRight'
          : lang === 'ar' && e.key === 'ArrowRight'
            ? 'ArrowLeft'
            : e.key
      if (shown.length)
        index = gridMove(
          sections.map((x) => x.apps.length),
          index,
          key,
          COLS,
        )
    } else if (e.key === 'Enter') {
      e.preventDefault()
      choose(shown[index])
    } else if (e.key === 'Escape') {
      e.preventDefault()
      if (query) query = ''
      else onclose()
    }
  }
</script>

{#if open}
  <!-- The backdrop only closes; every action has a key. -->
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    class="backdrop"
    use:portal
    onpointerdown={() => (dismissing = menu !== null)}
    onclick={() => {
      if (!dismissing) onclose()
      dismissing = false
    }}
  >
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      bind:this={panel}
      class="panel glass glass-strong"
      role="dialog"
      aria-label={t.launchpad.label}
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
    >
      <div class="searchbox">
        <Icon name="search" size={14} strokeWidth={2.2} />
        <input
          bind:this={input}
          bind:value={query}
          {onkeydown}
          type="text"
          placeholder={t.launchpad.search}
          aria-label={t.launchpad.search}
          aria-controls={gridId}
          spellcheck="false"
          autocomplete="off"
        />
      </div>

      <div class="tabs" role="tablist" aria-label={t.launchpad.groups}>
        {#each ['all', ...CATEGORIES] as const as c (c)}
          <button
            role="tab"
            aria-selected={tab === c && !query}
            class:on={tab === c && !query}
            onclick={() => pickTab(c)}
            >{c === 'all' ? t.launchpad.all : t.launchpad.categories[c]}</button
          >
        {/each}
      </div>

      {#if shown.length > 0}
        <div class="scroll" id={gridId}>
          {#each sections as sec, k (sec.category ?? k)}
            {#if sec.label}<h4>{sec.label}</h4>
            {:else if sec.category}<h4>{t.launchpad.categories[sec.category]}</h4>{/if}
            <ul class="grid" style:--cols={COLS}>
              {#each sec.apps as app, j (app.id)}
                {@const i = (starts[k] ?? 0) + j}
                {@const pinScope = dockPins.scope(app.id, serverID)}
                {@const pinned = pinScope !== 'off'}
                {@const pinLabel =
                  pinScope === 'some'
                    ? t.launchpad.unpinHere(app.label, serverName)
                    : pinned
                      ? t.launchpad.unpin(app.label)
                      : t.launchpad.pin(app.label)}
                {@const rights = rightsReason(app.id, accountCaps)}
                {@const usable = isAvailable(app, platform, protocol, kind) && !rights}
                <li class="cell" class:active={i === index}>
                  <button
                    class="app"
                    class:unavailable={!usable}
                    aria-disabled={!usable}
                    title={usable ? undefined : whyNot(app)}
                    data-launchpad-app={app.id}
                    onclick={() => choose(app)}
                    onpointerenter={() => (index = i)}
                  >
                    <span class="art"><AppIcon id={app.id} size={60} /></span>
                    <span class="name">{app.label}</span>
                  </button>
                  <button
                    class="pin"
                    class:pinned
                    class:some={pinScope === 'some'}
                    aria-label={pinLabel}
                    title={pinLabel}
                    aria-pressed={pinned}
                    aria-haspopup="menu"
                    onclick={(e) => pinPressed(e, app, pinned)}
                  >
                    <Icon name={pinned ? 'minus' : 'plus'} size={11} strokeWidth={2.8} />
                  </button>
                </li>
              {/each}
            </ul>
          {/each}
        </div>
      {:else}
        <p class="none">{t.launchpad.none}</p>
      {/if}
      <div class="foot">
        <p class="hint">{t.launchpad.hint}</p>
        <button
          class="reset"
          disabled={dockPins.isDefault}
          aria-haspopup="menu"
          onclick={resetPressed}>{t.launchpad.resetDock}</button
        >
      </div>
    </div>
  </div>
  {#if menu}
    <PopupMenu
      x={menu.x}
      y={menu.y}
      label={menu.label}
      actions={menu.actions}
      anchor={menu.anchor}
      alignRight={!menu.below}
      up={!menu.below}
      zIndex={9100}
      onclose={closeMenu}
    />
  {/if}
{/if}

<style>
  .app.unavailable {
    opacity: 0.38;
    filter: grayscale(1);
    cursor: not-allowed;
  }

  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 9000;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding-top: 12vh;
    background: var(--overlay);
  }

  .panel {
    width: min(720px, calc(100vw - 40px));
    max-height: 76vh;
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 18px 18px 10px;
    border-radius: var(--menu-radius);
    overflow: hidden;
    animation: pop var(--dur) var(--ease-out);
  }

  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.97) translateY(-4px);
    }
  }

  .searchbox {
    width: 240px;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    color: var(--fg-muted);
  }

  .searchbox input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: none;
    background: transparent;
    font-size: var(--text-sm);
    color: var(--fg);
  }

  .tabs {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 2px;
    margin-top: 12px;
    padding: 2px;
    border-radius: 8px;
    background: var(--fill-soft);
  }

  .tabs button {
    padding: 2px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    white-space: nowrap;
    transition: background var(--dur-fast) var(--ease-out);
  }

  .tabs button.on {
    background: var(--chart-surface);
    color: var(--fg);
    font-weight: 600;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.12);
  }

  .scroll {
    width: 100%;
    margin-top: 10px;
    overflow-y: auto;
  }

  h4 {
    margin: 10px 6px 2px;
    font-size: var(--text-xs);
    font-weight: 600;
    text-transform: uppercase;
    color: var(--fg-label);
  }

  .grid {
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
    gap: 6px;
  }

  .cell {
    position: relative;
  }

  .app {
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 10px 4px 8px;
    border: 0;
    border-radius: var(--item-radius);
    background: none;
    color: var(--fg);
  }

  .active .app {
    background: var(--accent-soft);
  }

  .art {
    display: flex;
    border-radius: var(--dock-tile-radius);
    overflow: hidden;
    box-shadow: var(--tile-shadow);
  }

  .name {
    max-width: 100%;
    font-size: var(--text-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* Pin toggle: shows on hover or focus, like the jiggle badge on macOS. */
  .pin {
    position: absolute;
    top: 4px;
    right: calc(50% - 40px);
    display: flex;
    padding: 3px;
    border: 0;
    border-radius: 50%;
    background: var(--fg-muted);
    color: var(--fg-on-accent);
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .cell:hover .pin,
  .cell.active .pin,
  .pin:focus-visible {
    opacity: 1;
  }

  /* A pinned app shows its mark all the time, so the Dock's apps stand out. */
  .pin.pinned {
    opacity: 1;
    background: var(--accent);
  }

  /* Outlined: a pin of this server alone, not of every server. */
  .pin.pinned.some {
    background: transparent;
    color: var(--accent);
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }

  .none {
    margin: 28px 0 22px;
    color: var(--fg-subtle);
  }

  .foot {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-top: 10px;
    padding: 0 6px;
  }

  .hint {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .reset {
    padding: 3px 10px;
    border: 0;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-xs);
    color: var(--fg);
  }

  .reset:disabled {
    opacity: 0.5;
  }
</style>
