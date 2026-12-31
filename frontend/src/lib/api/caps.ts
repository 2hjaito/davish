// What the login account may do (internal/users caps, ADR 0057 step 5b),
// apart from lib/api/users so the first screen does not load the Users app's
// calls.
import * as App from '../../../wailsjs/go/app/App'
import type { Caps } from './users'

export const usersCaps = (serverID: string) =>
  App.UsersCaps(serverID) as Promise<unknown> as Promise<Caps>
