import { t } from '../i18n'
import type { PinChoice } from './dockPins'

/** The menu text for a pin choice; server is the open server's name. */
export function choiceLabel(choice: PinChoice, server: string): string {
  switch (choice) {
    case 'pinAll':
      return t.dock.keepAll
    case 'pinOnlyHere':
      return t.dock.keepOnlyOn(server)
    case 'pinHere':
      return t.dock.keepOn(server)
    case 'unpinAll':
      return t.dock.removeAll
    case 'unpinHere':
      return t.dock.removeOnlyFrom(server)
    case 'unpin':
      return t.dock.remove
  }
}
