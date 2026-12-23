// Typed wrappers for the data folder bindings (internal/app/datafolder.go).
import * as App from '../../../wailsjs/go/app/App'

/** Where servers and settings live; portable when it is davish-data next to the app (#562). */
export interface DataFolder {
  dir: string
  portable: boolean
}

export const dataFolder = async (): Promise<DataFolder> => {
  const loc = await App.DataFolder()
  return { dir: loc.dir, portable: loc.portable }
}

/** Opens the data folder in the file manager. */
export const dataFolderReveal = (): Promise<void> => App.DataFolderReveal()
