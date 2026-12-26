<script lang="ts">
  import type { IconDef } from './icons'
  import Icon from './Icon.svelte'
  import { osLogos } from './osIcons.svelte'

  interface Props {
    /** The server shown; none draws the plain server artwork. */
    server?: { id: string; name: string; distro?: string } | null
    size?: number
    /** Writes the server's name small under the logo, as the Dock's tile does. */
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

  /** The name, cut to what fits the tile's width at its small size. */
  const MAX = 10
  const label = $derived.by(() => {
    const chars = Array.from(server?.name ?? '')
    return chars.length > MAX ? chars.slice(0, MAX - 1).join('') + '…' : chars.join('')
  })
  // The logo sits higher to leave the name its line.
  const glyph = $derived(named ? 34 : 40)
  const top = $derived(named ? 8 : 12)
</script>

<!--
  The server tile's artwork, on AppIcon's 64×64 grid: the logo of the system
  the server runs (a plain server glyph until it is known), with its name
  small underneath on the Dock; before a server is picked, two rack units.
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
    <g transform="translate({(64 - glyph) / 2} {top})" style:color={logo?.color ?? '#3d4452'}>
      {#if logo}
        <Icon def={logo} size={glyph} />
      {:else}
        <Icon name="server" size={glyph} strokeWidth={2.2} />
      {/if}
    </g>
    {#if named && label}
      <text x="32" y="56" text-anchor="middle" font-size="9.5" font-weight="650" fill="#2b303b"
        >{label}</text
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
