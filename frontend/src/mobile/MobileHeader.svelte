<script lang="ts">
  import { displayOrder } from '../lib/shell/groups'
  import { isSwipe, swipeTarget } from './home'
  import { t } from '../lib/i18n'
  import { railDot } from '../lib/servers/rail'
  import NotificationMenu from '../lib/shell/NotificationMenu.svelte'
  import { statView } from '../lib/shell/menuStats'
  import { metrics } from '../lib/stores/metrics.svelte'
  import { servers } from '../lib/stores/servers.svelte'
  import Icon from '../lib/ui/Icon.svelte'

  interface Props {
    serverID: string
    /** Opens the server list. */
    onservers: () => void
  }

  let { serverID, onservers }: Props = $props()

  let swipeFrom: { x: number; y: number } | null = null
  // The click a swipe ends with must not open the drawer.
  let swallow = false

  const server = $derived(servers.list.find((s) => s.id === serverID))
  const name = $derived(server?.name ?? '')
  const dot = $derived(server ? railDot(server, serverID, new Set()).tone : 'idle')

  // The desktop menu bar's readings, three of them: what fits a phone.
  $effect(() => metrics.watch(serverID))
  const sample = $derived(metrics.latest(serverID))
  const stats = $derived(
    sample ? (['cpu', 'mem', 'disk'] as const).flatMap((id) => statView(id, sample) ?? []) : [],
  )
</script>

<!-- The desktop menu bar, cut down for a phone: the server, three readings, the bell. -->
<!-- A sideways swipe along the bar goes to the next or previous server,
     in the drawer's order; the home screen's own sideways swipe turns its
     pages. Pointer handlers only add the swipe; the bar's buttons stay
     its controls. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
  class="bar glass"
  onpointerdown={(e) => (swipeFrom = e.isPrimary ? { x: e.clientX, y: e.clientY } : null)}
  onpointerup={(e) => {
    if (!swipeFrom) return
    const dx = e.clientX - swipeFrom.x
    const dy = e.clientY - swipeFrom.y
    swipeFrom = null
    if (!isSwipe(dx, dy)) return
    swallow = true
    const order = displayOrder(servers.list).map((s) => s.id)
    const next = swipeTarget(order, serverID, dx < 0 ? 1 : -1)
    if (next) servers.select(next)
  }}
  onpointercancel={() => (swipeFrom = null)}
  onclickcapture={(e) => {
    if (!swallow) return
    swallow = false
    e.stopPropagation()
  }}
>
  <button class="server" aria-label={t.mobile.switchServer(name)} onclick={onservers}>
    <span class="dot {dot}"></span>
    <span class="name">{name}</span>
    <Icon name="chevronDown" size={12} />
  </button>
  <span class="grow"></span>
  {#each stats as s (s.id)}
    <span class="stat {s.level}"><b>{s.text}</b>{s.label}</span>
  {/each}
  <NotificationMenu />
</header>

<style>
  .bar {
    position: absolute;
    top: calc(var(--sat) + 10px);
    left: 10px;
    right: 10px;
    height: 44px;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 6px;
    border-radius: 16px;
    z-index: 10;
    color: var(--fg);
  }

  .server {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
    height: 32px;
    padding: 0 10px;
    border: 0;
    border-radius: 11px;
    background: var(--glass-bg);
    color: inherit;
    font: 600 var(--text-lg) var(--font-ui);
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--offline);
  }

  .dot.ok {
    background: var(--ok);
  }

  .dot.bad {
    background: var(--danger);
  }

  .dot.busy {
    background: var(--warn);
  }

  .grow {
    flex: 1;
  }

  /* The bell is the menu bar's (NotificationMenu), drawn for a finger. */
  .bar :global(.mbtn) {
    display: flex;
    align-items: center;
    height: 34px;
    padding: 0 9px;
    border: 0;
    border-radius: 11px;
    background: transparent;
    color: inherit;
  }

  .bar :global(.mbtn:active) {
    background: var(--glass-hover);
  }

  /* A reading keeps its size and one line ("3,8 GB" wrapped and pushed its
     label below the others); the server's name gives way with its ellipsis. */
  .stat {
    flex: none;
    display: flex;
    flex-direction: column;
    align-items: center;
    font-size: 10px;
    line-height: 1.15;
    color: var(--fg-muted);
  }

  .stat b {
    white-space: nowrap;
    font-size: var(--text-sm);
    color: var(--fg);
  }

  .stat.warn b {
    color: var(--warn);
  }

  .stat.danger b {
    color: var(--danger);
  }
</style>
