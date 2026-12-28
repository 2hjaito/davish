// The desktop's davish:// links (internal/app/deeplink.go): Go keeps the
// link the OS handed over and says one came; the frontend takes it once.
import { TakeLink } from '../../../wailsjs/go/app/App'
import { EventsOn } from '../../../wailsjs/runtime/runtime'
import { hasRuntime } from './runtime'

/** The link waiting in Go, once; "" when none. */
export const takeLink = (): Promise<string> => (hasRuntime ? TakeLink() : Promise.resolve(''))

/** Calls back each time the OS hands Davish a link. */
export function onLink(callback: () => void): () => void {
  return hasRuntime ? EventsOn('deeplink', callback) : () => {}
}
