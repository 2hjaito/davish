<script lang="ts">
  import { monogram, monogramColor } from '../servers/monogram'

  interface Props {
    /** The server shown; none draws the plain server artwork. */
    server?: { id: string; name: string } | null
    size?: number
  }

  let { server = null, size = 56 }: Props = $props()

  // Gradient ids must be unique per instance, as in AppIcon.
  const uid = $props.id()
  const ref = (name: string) => `${uid}-${name}`
  const url = (name: string) => `url(#${ref(name)})`

  const letters = $derived(server ? monogram(server.name) : '')
  const colors = $derived(server ? monogramColor(server.id) : null)
  /** One letter, or a wide one such as a CJK character, gets more room. */
  const fontSize = $derived(Array.from(letters).length < 2 ? 34 : 27)
</script>

<!--
  The server tile's artwork, on AppIcon's 64×64 grid: the server in front as a
  monogram on its own color, or, before one is picked, two rack units. The tile
  around it (squircle, sheen, shadow) is the Dock's.
-->
<svg viewBox="0 0 64 64" width={size} height={size} aria-hidden="true">
  {#if server && colors && letters}
    <defs>
      <linearGradient id={ref('bg')} x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" stop-color={colors[0]} />
        <stop offset="1" stop-color={colors[1]} />
      </linearGradient>
    </defs>
    <rect width="64" height="64" fill={url('bg')} />
    {#each [true, false] as shadow (shadow)}
      <text
        x="32"
        y={shadow ? 33.5 : 32}
        text-anchor="middle"
        dominant-baseline="central"
        font-size={fontSize}
        font-weight="750"
        letter-spacing="-0.5"
        fill={shadow ? '#000' : '#fff'}
        opacity={shadow ? 0.18 : 1}>{letters}</text
      >
    {/each}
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
