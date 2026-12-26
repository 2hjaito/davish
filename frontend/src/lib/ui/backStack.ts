// Android's Back on a phone (ADR 0050). A part with something to close, a
// detail over its list or a Settings pane, claims Back while that is open.
// The newest claim on screen is served first; the shell takes its own step
// (close the drawer, go home) only when none is left. A claim whose element
// is not shown (display or visibility), as in an app behind the home
// screen, is skipped.

interface Claim {
  el: Element
  close: () => void
}

const claims: Claim[] = []

/** Claims Back for el; returns the function that lets go of it. */
export function claimBack(el: Element, close: () => void): () => void {
  const c: Claim = { el, close }
  claims.push(c)
  return () => {
    const i = claims.indexOf(c)
    if (i >= 0) claims.splice(i, 1)
  }
}

/** Serves the newest claim on screen; false when there is none. */
export function takeBack(): boolean {
  for (const c of [...claims].reverse()) {
    if (c.el.isConnected && c.el.checkVisibility({ visibilityProperty: true })) {
      c.close()
      return true
    }
  }
  return false
}
