// Where a terminal tab's shell is, from what the shell prints. This is
// server output: it only says which folder a button opens.

/** The path of an OSC 7 sequence ("file://host/path"), percent-decoded. */
export function parseOsc7(data: string): string | null {
  const path = /^file:\/\/[^/]*(\/.*)$/.exec(data)?.[1]
  if (!path) return null
  try {
    return decodeURIComponent(path)
  } catch {
    return path
  }
}

/** The folder in a "user@host: path" title, as bash sets it for xterm. */
export function cwdFromTitle(title: string): string | null {
  return /^[^\s:@]+@[^\s:]+:\s*((?:~|\/).*)$/.exec(title)?.[1] ?? null
}

/** An absolute path for what a prompt shows, or null when it cannot be one. */
export function absoluteCwd(cwd: string, home: string): string | null {
  if (cwd === '~') return home
  if (cwd.startsWith('~/')) return home + cwd.slice(1)
  return cwd.startsWith('/') ? cwd : null
}

/** The last folder of a path, what tells tabs apart when they get narrow: "~/a/projects" is "projects". */
export function lastFolder(cwd: string): string {
  if (cwd === '~' || cwd === '/') return cwd
  const parts = cwd.split('/').filter(Boolean)
  return parts[parts.length - 1] ?? cwd
}

/**
 * Where a tab's shell is now: what OSC 7 said when the shell sends it, else
 * the folder in the title the prompt sets, else the folder it opened in.
 */
export function tabCwd(tab: { cwd: string; title?: string; osc7?: boolean }): string {
  if (tab.osc7) return tab.cwd
  return (tab.title && cwdFromTitle(tab.title)) || tab.cwd
}

/**
 * A run Davish typed starts with a cd into dir, so the shell is there for as
 * long as the run goes, though it only says so at its next prompt (a title
 * or OSC 7). Until then the tab shows dir, not the folder it was in before.
 */
export function ranIn(tab: { cwd: string; title?: string; osc7?: boolean }, dir: string) {
  tab.cwd = dir
  if (!tab.osc7) tab.title = undefined
}

/**
 * As much of the end of cwd as fits: the whole path, then "…/api/app", and
 * never less than the last folder, which tells tabs apart.
 */
export function fitPath(cwd: string, fits: (label: string) => boolean): string {
  if (fits(cwd)) return cwd
  const parts = cwd.split('/').filter(Boolean)
  for (let keep = parts.length - 1; keep >= 2; keep--) {
    const label = '…/' + parts.slice(parts.length - keep).join('/')
    if (fits(label)) return label
  }
  return lastFolder(cwd)
}
