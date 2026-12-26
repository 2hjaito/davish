// Pull to refresh on a phone (ADR 0050): dragging a list down from its top
// moves it with the finger, with resistance, and letting go past THRESHOLD
// refreshes it. Only the phone build attaches it (FilterShell).

/** How far, after resistance, the list must travel to refresh. */
export const THRESHOLD = 64
/** The furthest the list moves. */
const MAX = 96

/** The list's travel for a finger that moved dy pixels down. */
export function travel(dy: number): number {
  return dy <= 0 ? 0 : Math.min(MAX, dy * 0.5)
}

/** Whether nothing between target and el is scrolled away from its top. */
function atTop(target: EventTarget | null, el: HTMLElement): boolean {
  for (let n = target instanceof Element ? target : null; n; n = n.parentElement) {
    if (n.scrollTop > 0) return false
    if (n === el) return true
  }
  return true
}

/** Attaches pull to refresh to el; returns the function that removes it. */
export function pullToRefresh(el: HTMLElement, refresh: () => void): () => void {
  let startY: number | null = null
  let moved = 0
  const set = (px: number, animate: boolean) => {
    el.style.transition = animate ? 'translate var(--dur) var(--ease-out)' : 'none'
    el.style.translate = px ? `0 ${px}px` : ''
  }
  const start = (e: TouchEvent) => {
    startY = e.touches.length === 1 && atTop(e.target, el) ? e.touches[0]!.clientY : null
    moved = 0
  }
  const move = (e: TouchEvent) => {
    if (startY === null) return
    moved = travel(e.touches[0]!.clientY - startY)
    set(moved, false)
  }
  const end = () => {
    if (startY === null) return
    startY = null
    if (moved >= THRESHOLD) refresh()
    moved = 0
    set(0, true)
  }
  el.addEventListener('touchstart', start, { passive: true })
  el.addEventListener('touchmove', move, { passive: true })
  el.addEventListener('touchend', end)
  el.addEventListener('touchcancel', end)
  return () => {
    el.removeEventListener('touchstart', start)
    el.removeEventListener('touchmove', move)
    el.removeEventListener('touchend', end)
    el.removeEventListener('touchcancel', end)
    set(0, false)
  }
}
