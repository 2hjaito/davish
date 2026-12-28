/// <reference types="svelte" />
/// <reference types="vite/client" />

/** The app version from wails.json, set by vite.config.ts. */
declare const __APP_VERSION__: string
/** Whether Davish updates itself; false in a build an app store updates (vite.config.ts). */
declare const __SELF_UPDATE__: boolean
