// Clipboard access: the Wails runtime in the app, the browser API elsewhere.
// The app must not call navigator.clipboard itself: WebKitGTK on Linux denies
// reads from JavaScript with NotAllowedError, while the runtime reads natively.
import { ClipboardGetText, ClipboardSetText } from '../../../wailsjs/runtime/runtime'
import { hasRuntime } from './runtime'

/** Copies text; false when the clipboard refused. */
export async function copyText(text: string): Promise<boolean> {
  try {
    if (hasRuntime) return await ClipboardSetText(text)
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}

/** Reads text; empty when the clipboard refused. */
export async function readClipboard(): Promise<string> {
  try {
    if (hasRuntime) return await ClipboardGetText()
    return await navigator.clipboard.readText()
  } catch {
    return ''
  }
}
