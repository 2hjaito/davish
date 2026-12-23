// Measure once before transforms move the rows. Moving up aligns the top edges,
// moving down aligns the bottom edges, even when a picker wraps onto more lines.
export function readingSlots(rows: Pick<DOMRect, 'top' | 'bottom'>[], from: number) {
  const row = rows[from]!
  const center = (row.top + row.bottom) / 2
  return rows.map(({ top, bottom }, i) => ({
    end: bottom - center,
    offset: i < from ? top - row.top : bottom - row.bottom,
  }))
}

export function readingTarget(slots: ReturnType<typeof readingSlots>, dy: number) {
  const to = slots.findIndex((slot) => dy < slot.end)
  return to < 0 ? slots.length - 1 : to
}
