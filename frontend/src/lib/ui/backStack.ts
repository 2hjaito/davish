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
    if (c.el.isConnected && shown(c.el)) {
      c.close()
      return true
    }
  }
  return false
}

/**
 * Whether el is drawn: not display:none or visibility:hidden, itself or
 * above. checkVisibility does it where it exists; Safari has it only from
 * iOS 17.4, so older iPhones walk up the tree.
 */
function shown(el: Element): boolean {
  if (typeof el.checkVisibility === 'function')
    return el.checkVisibility({ visibilityProperty: true })
  for (let e: Element | null = el; e; e = e.parentElement) {
    const cs = getComputedStyle(e)
    if (cs.display === 'none' || cs.visibility === 'hidden' || cs.visibility === 'collapse')
      return false
  }
  return true
}
