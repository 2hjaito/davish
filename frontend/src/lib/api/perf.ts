// Typed wrapper for the webview GPU binding (internal/app/perf.go).
import { WebviewGPU } from '../../../wailsjs/go/app/App'

/**
 * The Linux webview's GPU policy for this run: always, ondemand or never,
 * where never means WebKitGTK paints on the CPU. Empty on macOS, Windows
 * and outside the app.
 */
export async function webviewGPU(): Promise<string> {
  if (typeof window === 'undefined' || !('go' in window)) return ''
  try {
    return await WebviewGPU()
  } catch {
    return ''
  }
}
