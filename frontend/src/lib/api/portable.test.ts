import { describe, expect, it } from 'vitest'

import { normalizePlan, type ImportPlan, type PlanItem } from './portable'

const item = (id: string, name: string): PlanItem =>
  ({ id, name, host: `${name}.example.com` }) as PlanItem

/** A Merge preview as encoding/json writes it: empty lists are null. */
function mergePreview(
  partial: Partial<Record<keyof ImportPlan, ImportPlan[keyof ImportPlan] | null>> = {},
): ImportPlan {
  return {
    mode: 'merge',
    add: [item('0123456789abcdef', 'from-file')],
    update: null,
    remove: null,
    same: null,
    keep: null,
    skip: null,
    notes: null,
    settings: null,
    fingerprint: 'abc',
    ...partial,
  } as unknown as ImportPlan
}

/** What PortableDialog reads to decide the preview can be shown. */
function previewChanges(plan: ImportPlan): number {
  return plan.add.length + plan.update.length + plan.remove.length + plan.settings.length
}

describe('normalizePlan', () => {
  it('lets a Merge preview with empty lists render, including an empty remove list', () => {
    const raw = mergePreview()
    expect(() => previewChanges(raw)).toThrow()

    const plan = normalizePlan(raw)
    expect(plan.add).toHaveLength(1)
    expect(plan.remove).toEqual([])
    expect(plan.update).toEqual([])
    expect(plan.settings).toEqual([])
    expect(previewChanges(plan)).toBe(1)
    expect(plan.remove.length).toBe(0)
  })

  it('shows a preview when nothing would change', () => {
    const plan = normalizePlan(
      mergePreview({
        add: null,
        same: [item('0123456789abcdef', 'web')],
      }),
    )
    expect(previewChanges(plan)).toBe(0)
    expect(plan.same).toHaveLength(1)
    expect(plan.remove).toEqual([])
  })
})
