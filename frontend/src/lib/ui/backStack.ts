// Android's Back on a phone (ADR 0050). A part with something to close, a
// detail over its list or a Settings pane, claims Back while that is open.
// The newest claim on screen is served first; the shell takes its own step
// (close the drawer, go home) only when none is left. A claim whose element
// is not shown (display or visibility), as in an app behind the home
// screen, is skipped.

interface Claim {
  el: Element
  close: () => void
  /** A modal dialog: above everything, so served before anything else. */
  modal: boolean
}

const claims: Claim[] = []

/** Claims Back for el; returns the function that lets go of it. */
export function claimBack(el: Element, close: () => void, modal = false): () => void {
  const c: Claim = { el, close, modal }
  claims.push(c)
  return () => {
    const i = claims.indexOf(c)
    if (i >= 0) claims.splice(i, 1)
  }
}

/**
 * Serves the newest claim on screen, or only a modal dialog's with
 * modalOnly; false when there is none.
 */
export function takeBack(modalOnly = false): boolean {
  for (const c of [...claims].reverse()) {
    if (modalOnly && !c.modal) continue
    if (c.el.isConnected && c.el.checkVisibility({ visibilityProperty: true })) {
      c.close()
      return true
    }
  }
  return false
}
