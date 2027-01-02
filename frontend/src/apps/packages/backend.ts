// The package calls, or demo data in the plain browser preview.
import {
  packagesApps,
  packagesInventory,
  packagesNpmGlobals,
  packagesPlan,
  packagesPreview,
  packagesRun,
  packagesRunPlan,
  packagesStop,
  type Manager,
  type PackageOp,
} from '../../lib/api/packages'
import { hasRuntime } from '../../lib/api/runtime'
import { mockApps, mockInventory, mockNpmGlobals, mockPlan, mockPreview, mockRun } from './mock'

export const backend = hasRuntime
  ? {
      inventory: packagesInventory,
      apps: packagesApps,
      npmGlobals: packagesNpmGlobals,
      plan: packagesPlan,
      // The dialog shows the command Davish would run, not the tidied one a
      // terminal gets: both come from PlanRun (internal/packages/actions.go).
      runPlan: packagesRunPlan,
      preview: packagesPreview,
      run: packagesRun,
      stop: packagesStop,
    }
  : {
      inventory: (_serverID: string) => mockInventory(),
      apps: (_serverID: string) => mockApps(),
      npmGlobals: (_serverID: string) => mockNpmGlobals(),
      plan: mockPlan,
      // The preview runs nothing: the demo's confirmation shows the command it
      // would run, and the names it was given.
      runPlan: async (manager: Manager, op: PackageOp, names: string[], root: boolean) => {
        const cmd = await mockPlan(manager, op, names)
        return root ? cmd : `sudo ${cmd}`
      },
      preview: mockPreview,
      run: mockRun,
      stop: (_serverID: string) => Promise.resolve(true),
    }
