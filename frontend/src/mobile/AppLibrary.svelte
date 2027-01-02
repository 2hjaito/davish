<script lang="ts">
  // Every app the phone has, as an iPhone's App Library or an Android app
  // drawer: the home screen holds one page and does not scroll. Opens with
  // a swipe up on the home screen; Back, a swipe down or an app closes it.
  import { apps } from '../apps/registry'
  import type { AppId } from '../apps/types'
  import { t } from '../lib/i18n'
  import { servers } from '../lib/stores/servers.svelte'
  import { claimBack } from '../lib/ui/backStack'
  import Icon from '../lib/ui/Icon.svelte'
  import AppTile from './AppTile.svelte'
  import { appsFor, PHONE_APP_IDS } from './home'
  import { wm } from '../lib/wm/windowManager.svelte'

  interface Props {
    serverID: string
    onopen: (id: AppId) => void
    onclose: () => void
    /** A touch and hold on an app puts it on the home screen. */
    onadd: (id: AppId) => void
  }

  let { serverID, onopen, onclose, onadd }: Props = $props()

  // A touch and hold takes the app out to the home screen, as an iPhone's
  // App Library does; the click after it must not open the app.
  let hold: { x: number; y: number; timer: ReturnType<typeof setTimeout> } | null = null
  let held = false
  function holdDown(e: PointerEvent, id: AppId) {
    if (!e.isPrimary) return
    held = false
    hold = {
      x: e.clientX,
      y: e.clientY,
      timer: setTimeout(() => {
        hold = null
        held = true
        onadd(id)
      }, 450),
    }
  }
  function holdMove(e: PointerEvent) {
    if (hold && Math.hypot(e.clientX - hold.x, e.clientY - hold.y) > 10) {
      clearTimeout(hold.timer)
      hold = null
    }
  }
  function holdEnd() {
    if (hold) clearTimeout(hold.timer)
    hold = null
  }

  let query = $state('')
  let sheet = $state<HTMLElement>()

  const fold = (s: string) =>
    s
      .normalize('NFD')
      .replace(/\p{Diacritic}/gu, '')
      .toLowerCase()
  const all = $derived(
    appsFor(
      apps,
      PHONE_APP_IDS,
      servers.platformOf(serverID),
      servers.protocolOf(serverID),
      servers.kindOf(serverID),
    ).toSorted((a, b) => a.label.localeCompare(b.label)),
  )
  // The apps running on this server, the last used first: one tap goes
  // back to one, as a phone's app switcher does.
  const running = $derived(
    wm
      .visible(serverID)
      .toSorted((a, b) => b.z - a.z)
      .flatMap((w) => all.find((a) => a.id === w.appId) ?? [])
      .filter((a, i, list) => list.findIndex((x) => x.id === a.id) === i),
  )
  const shown = $derived(
    query.trim() ? all.filter((a) => fold(a.label).includes(fold(query.trim()))) : all,
  )

  $effect(() => {
    if (sheet) return claimBack(sheet, onclose)
  })

  // A swipe down from the top of the list closes it, as it opened.
  let start: { y: number; top: boolean } | null = null
  function down(e: PointerEvent) {
    const list = sheet?.querySelector('.grid')
    start = e.isPrimary ? { y: e.clientY, top: !list || list.scrollTop <= 0 } : null
  }
  function up(e: PointerEvent) {
    if (start?.top && e.clientY - start.y > 80) onclose()
    start = null
  }
</script>

<section
  class="library glass"
  aria-label={t.mobile.allApps}
  bind:this={sheet}
  onpointerdown={down}
  onpointerup={up}
  onpointercancel={() => (start = null)}
>
  <span class="grabber" aria-hidden="true"></span>
  <label class="search">
    <Icon name="search" size={16} />
    <input
      type="text"
      placeholder={t.launchpad.search}
      aria-label={t.launchpad.search}
      spellcheck="false"
      autocomplete="off"
      bind:value={query}
    />
  </label>
  {#if running.length > 0 && !query.trim()}
    <h3 class="head">{t.mobile.running}</h3>
    <div class="running">
      {#each running as app (app.id)}
        <button
          class="app"
          onclick={() => {
            onclose()
            onopen(app.id)
          }}
        >
          <span class="icon"><AppTile id={app.id} size={52} /></span>
          <span class="label">{app.label}</span>
        </button>
      {/each}
    </div>
    <h3 class="head">{t.mobile.allApps}</h3>
  {/if}
  <div class="grid">
    {#each shown as app (app.id)}
      <button
        class="app"
        onpointerdown={(e) => holdDown(e, app.id)}
        onpointermove={holdMove}
        onpointerup={holdEnd}
        onpointercancel={holdEnd}
        oncontextmenu={(e) => e.preventDefault()}
        onclick={() => {
          if (held) return
          onclose()
          onopen(app.id)
        }}
      >
        <span class="icon"><AppTile id={app.id} /></span>
        <span class="label">{app.label}</span>
      </button>
    {:else}
      <p class="none">{t.launchpad.none}</p>
    {/each}
  </div>
</section>

<style>
  .library {
    position: absolute;
    inset: calc(var(--sat) + 8px) 0 0;
    z-index: 30;
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 8px 16px calc(var(--sab) + 12px);
    border-radius: 24px 24px 0 0;
    animation: rise var(--dur) var(--ease-out);
  }

  @keyframes rise {
    from {
      translate: 0 12%;
      opacity: 0;
    }
  }

  .grabber {
    align-self: center;
    width: 40px;
    height: 5px;
    border-radius: 3px;
    background: var(--fill-track);
  }

  .search {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 40px;
    padding: 0 12px;
    border-radius: 12px;
    background: var(--fill-soft);
    color: var(--fg-muted);
  }

  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    outline: none;
    color: var(--fg);
    font: inherit;
  }

  .grid {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    align-content: start;
    row-gap: 18px;
    padding-top: 4px;
  }

  :global([data-wide]) .grid {
    grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
  }

  .app {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    color: var(--fg);
    font: 500 var(--text-xs) var(--font-ui);
    -webkit-tap-highlight-color: transparent;
  }

  .icon {
    line-height: 0;
  }

  .app:active .icon {
    transform: scale(0.95);
  }

  .label {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .none {
    grid-column: 1 / -1;
    text-align: center;
    color: var(--fg-muted);
  }

  .head {
    margin: 0;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--fg-muted);
  }

  .running {
    flex: none;
    display: flex;
    gap: 14px;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .running .app {
    flex: none;
    width: 68px;
  }
</style>
