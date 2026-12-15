// Saved logins (ADR 0045, #279): a user, a login method and a key path kept
// once, picked in the server form. Picking one copies it into the server,
// its password or passphrase included, in Go; the frontend never holds it.
import * as App from '../../../wailsjs/go/app/App'
import type { store } from '../../../wailsjs/go/models'
import { hasRuntime } from './runtime'
import type { AuthMethod } from './servers'

export interface Credential {
  id: string
  name: string
  user: string
  auth: AuthMethod
  keyPath?: string
  updatedAt?: string
  /** A password or key passphrase is saved with it. */
  hasSecret: boolean
}

export const listCredentials = (): Promise<Credential[]> =>
  hasRuntime ? (App.Credentials() as Promise<Credential[]>) : Promise.resolve([])

/** Adds (no id) or replaces a saved login; secret "" keeps the one saved. */
export const saveCredential = (
  c: { id?: string; name: string; user: string; auth: AuthMethod; keyPath?: string },
  secret: string,
): Promise<Credential> =>
  App.SaveCredential(
    { id: '', keyPath: '', ...c } as store.Credential,
    secret,
  ) as Promise<Credential>

/** Removes a saved login and its secret; servers filled from it keep theirs. */
export const deleteCredential = (id: string): Promise<void> => App.DeleteCredential(id)
