<script lang="ts">
  import { untrack } from 'svelte'
  import { fade } from 'svelte/transition'

  import { ms } from '../motion'
  import { type MascotId, type Mood, MOODS, mascotSrc } from './mood'

  interface Props {
    mascot: MascotId
    mood: Mood
  }

  let { mascot, mood }: Props = $props()

  // The pictures are files of their own (public/mascots), not part of the
  // script: the page asks only for the four of the one chosen.

  const FADE_MS = 150

  // A mascot is not still: now and then it plays one short move that fits its
  // mood. Each move is a one-off animation started by a timer, not a loop, so
  // the bar costs nothing between moves and the window can go back to idle.
  const LIFE: Record<Mood, { move: string; min: number; max: number }> = {
    idle: { move: 'breathe', min: 4000, max: 9000 },
    normal: { move: 'bob', min: 3000, max: 7000 },
    high: { move: 'hop', min: 1800, max: 3500 },
    overload: { move: 'shake', min: 900, max: 1600 },
  }

  const animated = $derived(ms(1) > 0)
  let move = $state('')

  $effect(() => {
    if (!animated) {
      move = ''
      return
    }
    const { move: name, min, max } = LIFE[mood]
    let timer = 0
    const wait = () => {
      timer = window.setTimeout(
        () => {
          if (document.visibilityState === 'visible') move = name
          wait()
        },
        min + Math.random() * (max - min),
      )
    }
    wait()
    return () => clearTimeout(timer)
  })

  // How the picture that just came in arrives: a pop for a new mood, a
  // wobble for a new character. The first one just appears.
  let lastMascot = untrack(() => mascot)
  let lastMood = untrack(() => mood)
  let entrance = $state<'' | 'pop' | 'swap'>('')
  $effect.pre(() => {
    if (mascot !== lastMascot) entrance = 'swap'
    else if (mood !== lastMood) entrance = 'pop'
    lastMascot = mascot
    lastMood = mood
  })

  // Every mood's picture is a few hundred bytes; having them ready means the
  // crossfade never starts from a picture still loading.
  $effect(() => {
    for (const m of MOODS) new Image().src = mascotSrc(mascot, m)
  })
</script>

<span
  class="mascot"
  data-move={move}
  aria-hidden="true"
  onanimationend={(e) => {
    if (e.animationName.startsWith('mascot-move-')) move = ''
  }}
>
  <span class="body">
    {#key `${mascot}:${mood}`}
      <span class="layer" in:fade={{ duration: ms(FADE_MS) }} out:fade={{ duration: ms(FADE_MS) }}>
        <img
          class="art"
          class:pop={entrance === 'pop'}
          class:swap={entrance === 'swap'}
          src={mascotSrc(mascot, mood)}
          alt=""
          draggable="false"
        />
      </span>
    {/key}
  </span>
</span>

<style>
  .mascot {
    position: relative;
    display: block;
    width: 22px;
    height: 22px;
    flex-shrink: 0;
  }

  .body,
  .layer {
    position: absolute;
    inset: 0;
    /* Moves pivot at the feet. */
    transform-origin: 50% 90%;
  }

  .art {
    display: block;
    width: 100%;
    height: 100%;
    transform-origin: 50% 90%;
    pointer-events: none;
    user-select: none;
  }

  .art.pop {
    animation: mascot-pop 260ms var(--ease-spring, ease-out);
  }

  .art.swap {
    animation: mascot-swap 420ms ease-out;
  }

  [data-move='breathe'] .body {
    animation: mascot-move-breathe 1500ms ease-in-out;
  }

  [data-move='bob'] .body {
    animation: mascot-move-bob 700ms ease-in-out;
  }

  [data-move='hop'] .body {
    animation: mascot-move-hop 520ms ease-out;
  }

  [data-move='shake'] .body {
    animation: mascot-move-shake 420ms linear;
  }

  @keyframes mascot-pop {
    0% {
      transform: scale(0.78);
    }
    55% {
      transform: scale(1.12);
    }
    100% {
      transform: scale(1);
    }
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

  @keyframes mascot-move-breathe {
    0%,
    100% {
      transform: scale(1, 1);
    }
    50% {
      transform: scale(1.05, 0.95);
    }
  }

  @keyframes mascot-move-bob {
    0%,
    100% {
      transform: translateY(0);
    }
    50% {
      transform: translateY(-1.5px);
    }
  }

  @keyframes mascot-move-hop {
    0%,
    100% {
      transform: translateY(0) scale(1, 1);
    }
    25% {
      transform: translateY(0) scale(1.06, 0.94);
    }
    55% {
      transform: translateY(-3px) scale(0.96, 1.04);
    }
  }

  @keyframes mascot-move-shake {
    0%,
    100% {
      transform: translateX(0) rotate(0);
    }
    15% {
      transform: translateX(-1px) rotate(-3deg);
    }
    35% {
      transform: translateX(1px) rotate(3deg);
    }
    55% {
      transform: translateX(-1px) rotate(-2deg);
    }
    75% {
      transform: translateX(1px) rotate(2deg);
    }
  }

  /* Reduced motion, from Settings or the OS: faces change, nothing moves. */
  :global(:root[data-reduce-motion='true']) .body,
  :global(:root[data-reduce-motion='true']) .art {
    animation: none;
  }

  @media (prefers-reduced-motion: reduce) {
    .body,
    .art {
      animation: none;
    }
  }
</style>
