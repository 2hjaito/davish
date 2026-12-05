// Typed wrappers for the keybindings bindings (internal/app/keybindings.go).
import * as App from '../../../wailsjs/go/app/App'

/** keybindings.json as the editor shows it; `error` says where the text is not a JSON list. */
export interface KeybindingsFile {
  text: string
  exists: boolean
  error: { line: number; column: number; message: string } | null
}

export const keybindingsLoad = async (): Promise<KeybindingsFile> => {
  const f = await App.KeybindingsLoad()
  // Wails leaves `error` out when Go sent null.
  return { text: f.text, exists: f.exists, error: f.error ?? null }
}

export const keybindingsSave = (text: string): Promise<void> => App.KeybindingsSave(text)

/** Shows the file in the file manager, creating an empty list when there is none. */
export const keybindingsReveal = (): Promise<void> => App.KeybindingsReveal()
