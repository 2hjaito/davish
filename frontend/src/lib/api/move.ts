// Moving files within one server, for the Files app only: kept out of
// files.ts, which the first screen loads.
import * as App from '../../../wailsjs/go/app/App'

export interface MovePlan {
  /** The folder's real path, where the items will be. */
  dest: string
  /** Names already in dest; while any is left, nothing moves. */
  conflicts: string[]
}

export const filesPlanMove = (serverID: string, paths: string[], dest: string): Promise<MovePlan> =>
  App.FilesPlanMove(serverID, paths, dest) as Promise<MovePlan>

/** One at a time, never over an existing name; a failure stops the rest. */
export const filesMove = (serverID: string, paths: string[], dest: string): Promise<void> =>
  App.FilesMove(serverID, paths, dest)
