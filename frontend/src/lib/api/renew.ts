// Whether certificates renew on their own, for the Nginx app only: kept
// out of nginx.ts, which the first screen loads.
import * as App from '../../../wailsjs/go/app/App'

/** timer or cron: renews on its own; off: no; unknown: cannot tell here. */
export type RenewState = 'timer' | 'cron' | 'off' | 'unknown'

export interface Renew {
  /** False when certbot is not installed. */
  certbot: boolean
  state: RenewState
  /** The certbot timer found, on or off. */
  timer?: string
  /** When the timer runs next, as systemd prints it. */
  next?: string
  /** The cron file that renews. */
  cron?: string
  /** The command that turns renewal on, for a terminal; empty when on. */
  enable?: string
  /** Tests renewal without changing anything, for a terminal. */
  dryRun: string
}

export const nginxRenewStatus = (serverID: string): Promise<Renew> =>
  App.NginxRenewStatus(serverID) as Promise<Renew>
