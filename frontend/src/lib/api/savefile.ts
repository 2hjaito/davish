// Saving text on this machine through the system's save dialog.
import * as App from '../../../wailsjs/go/app/App'

/** Asks where to save text, proposing name; "" when the user cancelled. */
export const saveTextFile = (name: string, title: string, text: string): Promise<string> =>
  App.SaveTextFile(name, title, text)
