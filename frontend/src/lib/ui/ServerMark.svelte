<script lang="ts">
  import type { IconDef } from './icons'
  import Icon from './Icon.svelte'
  import { osLogos } from './osIcons.svelte'

  interface Props {
    /** The server shown; none draws the plain server artwork. */
    server?: { id: string; name: string; distro?: string } | null
    size?: number
    /** Adds a small corner label with the beginning of the name, as the Dock's tile does. */
    named?: boolean
  }

  let { server = null, size = 56, named = false }: Props = $props()

  // Gradient ids must be unique per instance, as in AppIcon.
  const uid = $props.id()
  const ref = (name: string) => `${uid}-${name}`
  const url = (name: string) => `url(#${ref(name)})`

  $effect(() => {
    if (server?.distro) osLogos.load()
  })
  const logo = $derived(
    server?.distro && osLogos.defs
      ? ((osLogos.defs as Record<string, IconDef & { color: string | null }>)[server.distro] ??
          null)
      : null,
  )

  // The corner label used to stop at two letters, from when the letters were
  // drawn across the whole tile. They are small now, and servers often begin
  // with the same letters, so the beginning of the name fits instead: "mozg"
  // whole, "simserv" of simserv1.
  const LABEL_MAX = 6
  const label = $derived(
    Array.from(server?.name.trim() ?? '')
      .slice(0, LABEL_MAX)
      .join('')
      .toUpperCase(),
  )
  /** The pill wider than two letters, and the type a little smaller for them. */
  const badge = $derived(
    label.length > 2 ? { w: Math.min(46, 8 + 6.2 * label.length), fs: 8 } : { w: 24, fs: 10 },
  )
  const glyph = 44
</script>

<!--
  The server tile's artwork, on AppIcon's 64×64 grid: the logo of the system
  the server runs (a plain server glyph until it is known), with a small
  corner label of its name's first two letters on the Dock; before a server
  is picked, two rack units.
  The tile around it (squircle, sheen, shadow) is the Dock's.
-->
<svg viewBox="0 0 64 64" width={size} height={size} aria-hidden="true">
  {#if server}
    <defs>
      <linearGradient id={ref('bg')} x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" stop-color="#ffffff" />
        <stop offset="1" stop-color="#dfe4ec" />
      </linearGradient>
    </defs>
    <rect width="64" height="64" fill={url('bg')} />
    <g
      transform="translate({(64 - glyph) / 2} {(64 - glyph) / 2})"
      style:color={logo?.color ?? '#3d4452'}
    >
      {#if logo}
        <Icon def={logo} size={glyph} />
      {:else}
        <Icon name="server" size={glyph} strokeWidth={2.2} />
      {/if}
    </g>
    {#if named && label}
      <rect x={61 - badge.w} y="45" width={badge.w} height="16" rx="8" fill="#2b303b" />
      <text
        x={61 - badge.w / 2}
        y="56.5"
        text-anchor="middle"
        font-size={badge.fs}
        font-weight="700"
        fill="#ffffff">{label}</text
      >
    {/if}
  {:else}
    <defs>
      <linearGradient id={ref('bg')} x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" stop-color="#4a5060" />
        <stop offset="1" stop-color="#16181e" />
      </linearGradient>
    </defs>
    <rect width="64" height="64" fill={url('bg')} />
    {#each [[13, '#5ef0a0', 18], [35, '#ffd166', 12]] as const as [y, led, bar] (y)}
      <rect x="10" y={y + 1.5} width="44" height="16" rx="5" fill="#000" opacity="0.3" />
      <rect x="10" {y} width="44" height="16" rx="5" fill="#fff" />
      <circle cx="18" cy={y + 8} r="2.8" fill={led} />
      <rect x="25" y={y + 6.5} width="22" height="3" rx="1.5" fill="#e3e6ee" />
      <rect x="25" y={y + 6.5} width={bar} height="3" rx="1.5" fill="#6b7386" />
    {/each}
  {/if}
</svg>

<style>
  text {
    font-family: var(--font-ui);
  }
</style>
