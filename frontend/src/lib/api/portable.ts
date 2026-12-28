// Typed wrappers for exporting and importing a setup as an encrypted
// .davish file (internal/app/portable.go, ADR 0041).
import * as App from '../../../wailsjs/go/app/App'
import type { portable } from '../../../wailsjs/go/models'

export type ImportMode = 'merge' | 'overwrite'

/** One server line of a preview. `reason` is a code the dialog words. */
export type PlanItem = portable.Item

/** What an import would do, listed before it does anything. */
export type ImportPlan = portable.Plan

/**
 * Wails delivers a Go nil slice as JSON null. The dialog reads .length on
 * every list, so null becomes [] here. Merge always leaves remove empty.
 */
export function normalizePlan(p: ImportPlan): ImportPlan {
  return Object.assign(p, {
    add: p.add ?? [],
    update: p.update ?? [],
    remove: p.remove ?? [],
    same: p.same ?? [],
    keep: p.keep ?? [],
    skip: p.skip ?? [],
    notes: p.notes ?? [],
    settings: p.settings ?? [],
  })
}

/**
 * Asks where to save, then writes the file sealed with `passphrase`.
 * Returns the path, or '' when the user canceled.
 */
export const exportEncrypted = (title: string, passphrase: string): Promise<string> =>
  App.ExportEncrypted(title, passphrase)

/** Asks for a .davish file; '' when canceled. */
export const pickExportFile = (title: string): Promise<string> => App.ImportPickFile(title)

/** Opens the file and lists what importing it would do. Changes nothing. */
export const previewImport = (
  path: string,
  passphrase: string,
  mode: ImportMode,
): Promise<ImportPlan> => App.ImportPreview(path, passphrase, mode).then(normalizePlan)

/** Imports the file; refuses when the outcome differs from the preview's fingerprint. */
export const applyImport = (
  path: string,
  passphrase: string,
  mode: ImportMode,
  fingerprint: string,
): Promise<ImportPlan> => App.ImportApply(path, passphrase, mode, fingerprint).then(normalizePlan)
