// Permissions of files on the server, for the Files app only: kept out of
// files.ts, which the first screen loads.
import * as App from '../../../wailsjs/go/app/App'
import type { Entry } from './files'

/** PermRequest.mode that leaves the mode as it is. */
export const KEEP_MODE = -1

/** A change of mode, owner or group for items of one folder, never inside them. */
export interface PermRequest {
  paths: string[]
  /** 0 to 0o777, or KEEP_MODE. */
  mode: number
  /** Account names; empty leaves them as they are. */
  owner: string
  group: string
}

export interface PermPlan {
  /** The items as they are now. */
  items: Entry[]
  /** Exactly what filesPerm runs. */
  command: string
  /** The same with sudo, for a terminal when the server refuses. */
  sudo: string
  /** In or of a .ssh folder, where a wrong mode can lock the login out. */
  ssh: boolean
}

export interface Account {
  name: string
  id: number
}

export interface Accounts {
  users: Account[]
  groups: Account[]
}

export const filesPlanPerm = (serverID: string, req: PermRequest): Promise<PermPlan> =>
  App.FilesPlanPerm(serverID, req as Parameters<typeof App.FilesPlanPerm>[1]) as Promise<PermPlan>

/** Runs plan.command; fails with FS_STALE when the plan no longer holds. */
export const filesPerm = (serverID: string, req: PermRequest, plan: PermPlan): Promise<void> =>
  App.FilesPerm(serverID, req as Parameters<typeof App.FilesPerm>[1], plan.command)

export const filesAccounts = (serverID: string): Promise<Accounts> =>
  App.FilesAccounts(serverID) as Promise<Accounts>
