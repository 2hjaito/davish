<script lang="ts">
  // What an icon-only button does, on a touch and hold, as Android shows a
  // tooltip for one: a phone has no hover for the desktop's tooltips, and
  // words under every icon crowded the toolbars. Any button with an
  // aria-label and no text of its own gets it; the hold does not press it.
  import { haptic } from '../lib/api/mobile/system'

  const HOLD_MS = 500
  let tip = $state<{ text: string; x: number; y: number } | null>(null)
  let hold: { x: number; y: number; timer: ReturnType<typeof setTimeout> } | null = null
  let hide: ReturnType<typeof setTimeout> | undefined
  // The click a hold ends with must not run the button.
  let swallow = false

  function iconButton(t: EventTarget | null): HTMLElement | null {
    const el = t instanceof Element ? t.closest<HTMLElement>('button[aria-label]') : null
    return el && !el.textContent?.trim() ? el : null
  }

  function down(e: PointerEvent) {
    clearTimeout(hide)
    tip = null
    const el = e.isPrimary ? iconButton(e.target) : null
    if (!el) return
    hold = {
      x: e.clientX,
      y: e.clientY,
      timer: setTimeout(() => {
        hold = null
        const r = el.getBoundingClientRect()
        tip = { text: el.getAttribute('aria-label') ?? '', x: r.left + r.width / 2, y: r.top }
        swallow = true
        haptic()
      }, HOLD_MS),
    }
  }

  function move(e: PointerEvent) {
    if (hold && Math.hypot(e.clientX - hold.x, e.clientY - hold.y) > 10) end()
  }

  function end() {
    if (hold) clearTimeout(hold.timer)
    hold = null
    if (tip) hide = setTimeout(() => (tip = null), 1200)
  }

  function click(e: MouseEvent) {
    if (!swallow) return
    swallow = false
    e.preventDefault()
    e.stopPropagation()
  }
</script>

<svelte:window
  onpointerdowncapture={down}
  onpointermovecapture={move}
  onpointerupcapture={end}
  onpointercancelcapture={end}
  onclickcapture={click}
  oncontextmenucapture={(e) => iconButton(e.target) && e.preventDefault()}
/>

{#if tip}
  <div
    class="tip glass glass-strong"
    role="tooltip"
    style:left="{Math.min(Math.max(tip.x, 70), innerWidth - 70)}px"
    style:top="{tip.y - 8}px"
  >
    {tip.text}
  </div>
{/if}

<style>
  .tip {
    position: fixed;
    z-index: 2000;
    max-width: 240px;
    padding: 7px 12px;
    border-radius: 10px;
    translate: -50% -100%;
    font-size: var(--text-sm);
    text-align: center;
    pointer-events: none;
  }
</style>
