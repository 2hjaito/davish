// Typed wrappers for the sealed key file bindings (internal/app/keyfile.go,
// ADR 0058): a key sealed into a .davishkey file under a six-word code.
import * as App from '../../../wailsjs/go/app/App'
import type { LocalKey } from './keys'
import { hasRuntime } from './runtime'

/** Where a sealed file went and its code; an empty path is a cancel. */
export interface KeyfileSaved {
  path: string
  code: string[]
  fingerprint: string
}

/** Why a file cannot be opened, or why a code did not open it. */
export type KeyfileProblem =
  '' | 'not-sealed' | 'weak' | 'wrong-code' | 'unknown-word' | 'length' | 'too-many'

/** A picked file: its contents and what its header says. */
export interface KeyfileInfo {
  data: string
  file: string
  fingerprint: string
  problem: KeyfileProblem
}

export interface KeyfileOpened {
  key: LocalKey | null
  problem: KeyfileProblem
  left: number
  word: string
}

export const KEYFILE_EXT = '.davishkey'

// The browser preview has no Go: the calls play a sample file instead.
const mock = () => import('../../apps/keys/keyfileMock')

export const keyfileSave = (name: string, title: string): Promise<KeyfileSaved> =>
  hasRuntime ? App.KeyfileSave(name, title) : mock().then((m) => m.save(name))
export const keyfilePick = (title: string): Promise<KeyfileInfo> =>
  hasRuntime ? (App.KeyfilePick(title) as Promise<KeyfileInfo>) : mock().then((m) => m.pick())
export const keyfileCheck = (data: string): Promise<KeyfileInfo> =>
  hasRuntime ? (App.KeyfileCheck(data) as Promise<KeyfileInfo>) : mock().then((m) => m.pick())
export const keyfileOpen = (data: string, code: string): Promise<KeyfileOpened> =>
  hasRuntime
    ? (App.KeyfileOpen(data, code) as Promise<KeyfileOpened>)
    : mock().then((m) => m.open(code))
export const keyfileForget = (path: string): Promise<void> =>
  hasRuntime ? App.KeyfileForget(path) : Promise.resolve()
