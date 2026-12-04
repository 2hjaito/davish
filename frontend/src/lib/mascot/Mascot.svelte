<script lang="ts">
  import { untrack } from 'svelte'
  import { fade } from 'svelte/transition'

  import { ms } from '../motion'
  import { blinkSrc, type MascotId, mascotSrc, type Mood, MOODS } from './mood'

  interface Props {
    mascot: MascotId
    mood: Mood
  }

  let { mascot, mood }: Props = $props()

  const FADE_MS = 150

  // Wide awake, the mascot blinks now and then: for a moment its eyes are
  // lines. A blink is one timer's worth of work, not an animation that runs
  // between blinks, so the bar costs nothing while the eyes are open.
  const BLINK_MS = 140
  const BLINK_EVERY = [2500, 6000] as const

  const animated = $derived(ms(1) > 0)
  let blinking = $state(false)

  $effect(() => {
    blinking = false
    if (!animated || mood !== 'normal') return
    let timer = 0
    const wait = () => {
      timer = window.setTimeout(
        () => {
          // Not while the window is hidden; the next wait tries again.
          if (document.visibilityState !== 'visible') return wait()
          blinking = true
          timer = window.setTimeout(() => {
            blinking = false
            wait()
          }, BLINK_MS)
        },
        BLINK_EVERY[0] + Math.random() * (BLINK_EVERY[1] - BLINK_EVERY[0]),
      )
    }
    wait()
    return () => clearTimeout(timer)
  })

  // A new character wobbles in; a new mood only crossfades. The first
  // picture just appears.
  let lastMascot = untrack(() => mascot)
  let entrance = $state<'' | 'swap'>('')
  $effect.pre(() => {
    entrance = mascot !== lastMascot ? 'swap' : ''
    lastMascot = mascot
  })

  // Each picture is a few hundred bytes; having them ready means the
  // crossfade and the blink never start from a picture still loading.
  $effect(() => {
    for (const m of MOODS) new Image().src = mascotSrc(mascot, m)
    new Image().src = blinkSrc(mascot)
  })
</script>

<span class="mascot" aria-hidden="true">
  {#key `${mascot}:${mood}`}
    <span class="layer" in:fade={{ duration: ms(FADE_MS) }} out:fade={{ duration: ms(FADE_MS) }}>
      <img
        class="art"
        class:swap={entrance === 'swap'}
        src={blinking ? blinkSrc(mascot) : mascotSrc(mascot, mood)}
        alt=""
        draggable="false"
      />
    </span>
  {/key}
</span>

<style>
  /* The pictures are 136 units square with the character in the middle of
     it, a little over half the width: drawn into the slot itself it came out
     small. The slot is what the bar lays out; the picture is larger and
     spills over its edges. */
  .mascot {
    position: relative;
    display: block;
    width: 24px;
    height: 24px;
    flex-shrink: 0;
  }

  .layer {
    position: absolute;
    inset: -7px;
    transform-origin: 50% 70%;
  }

  .art {
    display: block;
    width: 100%;
    height: 100%;
    transform-origin: 50% 70%;
    pointer-events: none;
    user-select: none;
  }

  .art.swap {
    animation: mascot-swap 420ms ease-out;
  }

  @keyframes mascot-swap {
    0% {
      transform: rotate(-16deg) scale(0.6);
    }
    55% {
      transform: rotate(8deg) scale(1.15);
    }
    100% {
      transform: rotate(0) scale(1);
    }
  }

  /* Reduced motion, from Settings or the OS: faces change, nothing moves. */
  :global(:root[data-reduce-motion='true']) .art {
    animation: none;
  }

  @media (prefers-reduced-motion: reduce) {
    .art {
      animation: none;
    }
  }
</style>
