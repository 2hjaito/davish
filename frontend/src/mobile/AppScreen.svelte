<script lang="ts">
  import { takeBack } from '../lib/ui/backStack'
  import type { Snippet } from 'svelte'

  import { t } from '../lib/i18n'
  import Icon from '../lib/ui/Icon.svelte'
  import { setWindowContext } from '../lib/wm/context'
  import { pageVisible } from '../lib/wm/pageVisible.svelte'
  import type { WindowState } from '../lib/wm/windowManager.svelte'

  interface Props {
    win: WindowState
    title: string
    theme: 'light' | 'dark'
    /** False keeps the app running out of sight, as a phone keeps an app in the background. */
    shown: boolean
    onhome: () => void
    children: Snippet
    /** Under the app, such as the Terminal's extra keys. */
    footer?: Snippet
  }

  let { win, title, theme, shown, onhome, children, footer }: Props = $props()

  // What an app reads from its window (lib/wm/context): the phone's screen
  // has no frame to drag or maximize, and the app shown is the one in front.
  setWindowContext({
    get win() {
      return win
    },
    get focused() {
      return shown
    },
    get theme() {
      return theme
    },
    get showing() {
      return shown && pageVisible.visible
    },
    startDrag: () => {},
    toggleMaximize: () => {},
  })

  // The header's back goes up one level, as a phone's: what the app has open
  // (a pane, a detail) closes first, then the home screen (backStack.ts).
  function back() {
    if (!takeBack()) onhome()
  }
</script>

<!-- One app, the whole screen: no window frame, no traffic lights. -->
<!-- inert while hidden: a part inside that sets visibility: visible (an open
     detail, a Settings pane) would otherwise take taps on the home screen. -->
<section class="screen {theme}" class:shown aria-label={title} aria-hidden={!shown} inert={!shown}>
  <header>
    <!-- Only the chevron, as a phone's own back button: the name of the
         home screen took half the header. -->
    <button class="home" aria-label={t.mobile.home} title={t.mobile.home} onclick={back}>
      <Icon name="chevronLeft" size={22} />
    </button>
    <h1>{title}</h1>
    <span class="spacer"></span>
  </header>
  <div class="body">{@render children()}</div>
  {@render footer?.()}
</section>

<style>
  .screen {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    padding-top: var(--sat);
    padding-bottom: var(--sab);
    z-index: 15;
    visibility: hidden;
    translate: 0 4%;
    opacity: 0;
    transition:
      translate var(--dur) var(--ease-out),
      opacity var(--dur) var(--ease-out),
      visibility 0s var(--dur);
  }

  .screen.shown {
    visibility: visible;
    translate: 0 0;
    opacity: 1;
    transition:
      translate var(--dur) var(--ease-out),
      opacity var(--dur) var(--ease-out);
  }

  /* Frosted like the desktop's windows, thick enough that the home screen
     behind reads as a tint, not as content. */
  .screen.light {
    background: var(--content-bg);
    -webkit-backdrop-filter: var(--glass-blur);
    backdrop-filter: var(--glass-blur);
    color: var(--fg);
  }

  .screen.dark {
    background: color-mix(in srgb, var(--term-bg-solid) 90%, transparent);
    -webkit-backdrop-filter: var(--glass-dark-blur);
    backdrop-filter: var(--glass-dark-blur);
    color: var(--fg-on-dark);
  }

  header {
    flex: none;
    display: grid;
    /* The title keeps the middle; a long one squeezes the Home label,
       which then ends in an ellipsis instead of taking a second line. */
    grid-template-columns: minmax(0, 1fr) minmax(0, auto) minmax(0, 1fr);
    gap: 4px;
    align-items: center;
    height: 48px;
    padding: 0 8px;
  }

  .home {
    justify-self: start;
    min-width: 0;
    max-width: 100%;
    white-space: nowrap;
    display: flex;
    align-items: center;
    gap: 2px;
    height: 36px;
    padding: 0 8px 0 4px;
    border: 0;
    border-radius: 10px;
    background: none;
    color: var(--accent);
    font: 500 var(--text-lg) var(--font-ui);
  }

  .home span {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .dark .home {
    color: var(--fg-on-dark);
  }

  /* A phone on its side with the keyboard up has a strip of screen left:
     the title row gives it to the app. Back, or closing the keyboard,
     brings it back. */
  @media (max-height: 300px) {
    header {
      display: none;
    }
  }

  h1 {
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
  }

  .body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
    flex-direction: column;
  }

  .body > :global(*) {
    flex: 1;
    min-height: 0;
  }

  /* The app's own title bar stays as its toolbar (tabs, buttons); a phone
     app has no traffic lights and is not dragged. */
  .body > :global(.titlebar) {
    flex: none;
  }

  .body :global(.titlebar .lights) {
    display: none;
  }
</style>
