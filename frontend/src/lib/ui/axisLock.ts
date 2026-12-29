// A box that scrolls both ways (a table of rows and columns) moves one way
// per swipe on a touch screen, as a phone's own lists do: the first few
// pixels of the swipe pick the direction, and the other one stays where it
// was until the next touch, momentum included.
export function axisLock(node: HTMLElement) {
  let axis: 'x' | 'y' | null = null
  let x = 0
  let y = 0
  let left = 0
  let top = 0
  const start = (e: TouchEvent) => {
    const t = e.touches[0]
    if (e.touches.length !== 1 || !t) return
    axis = null
    x = t.clientX
    y = t.clientY
    left = node.scrollLeft
    top = node.scrollTop
  }
  const move = (e: TouchEvent) => {
    const t = e.touches[0]
    if (axis || !t) return
    const dx = Math.abs(t.clientX - x)
    const dy = Math.abs(t.clientY - y)
    if (Math.max(dx, dy) < 6) return
    axis = dx > dy ? 'x' : 'y'
  }
  const scroll = () => {
    if (axis === 'y' && node.scrollLeft !== left) node.scrollLeft = left
    else if (axis === 'x' && node.scrollTop !== top) node.scrollTop = top
  }
  node.addEventListener('touchstart', start, { passive: true })
  node.addEventListener('touchmove', move, { passive: true })
  node.addEventListener('scroll', scroll, { passive: true })
  return {
    destroy() {
      node.removeEventListener('touchstart', start)
      node.removeEventListener('touchmove', move)
      node.removeEventListener('scroll', scroll)
    },
  }
}
