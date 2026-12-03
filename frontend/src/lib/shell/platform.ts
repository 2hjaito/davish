export const isMac = typeof navigator !== 'undefined' && navigator.userAgent.includes('Mac')

/** Linux builds can change WebKitGTK's renderer. The browser preview counts too. */
export const isLinux = typeof navigator !== 'undefined' && navigator.userAgent.includes('Linux')

const inWails = typeof window !== 'undefined' && 'runtime' in window

/** True inside the Wails app on macOS, where the OS draws traffic lights over the menu bar. */
export const hasNativeTrafficLights = isMac && inWails

/** True inside the Wails app on Windows and Linux, where the window is frameless (main.go). */
export const needsWindowControls = !isMac && inWails
