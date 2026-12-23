// Typed wrappers for the file bindings (internal/app/files.go).
import * as App from '../../../wailsjs/go/app/App'

import { decodeBase64, encodeBase64 } from './base64'

export type EntryKind = 'file' | 'dir' | 'link' | 'other'

export interface Entry {
  name: string
  /** Absolute and clean, as every path the file bindings accept. */
  path: string
  kind: EntryKind
  /** True for directories and links to one. */
  dir: boolean
  /** Where a link points, as stored. */
  target?: string
  size: number
  /** Like ls -l: "drwxr-xr-x". */
  mode: string
  perm: number
  /** Unix seconds. */
  modTime: number
  uid: number
  gid: number
}

export interface RemovePlan extends Entry {
  /** A directory with content: confirm twice and make the user type its name. */
  nonEmpty: boolean
  /** Exactly what filesRemove runs; show it in the confirmation dialog. */
  command: string
  /** The same command with sudo, for a terminal when the server refuses. */
  sudo: string
}

/** Content plus the stat it was read with; larger than 10 MiB fails with FS_TOO_LARGE. */
export interface FileContent extends Entry {
  data: Uint8Array
}

// Go sends []byte as base64; the generated types claim number[].
interface RawFile extends Entry {
  data: string
}

export const filesHome = (serverID: string): Promise<string> => App.FilesHome(serverID)

export const filesList = (serverID: string, dir: string): Promise<Entry[]> =>
  App.FilesList(serverID, dir) as Promise<Entry[]>

/** What a read as root runs, with sudo, for the confirmation (issue #177). */
export interface RootReadPlan {
  sudo: string
}

export const filesPlanListAsRoot = (dir: string): Promise<RootReadPlan> =>
  App.FilesPlanListAsRoot(dir) as Promise<RootReadPlan>

/** Lists a folder the login user cannot read, through sudo. */
export const filesListAsRoot = (serverID: string, dir: string): Promise<Entry[]> =>
  App.FilesListAsRoot(serverID, dir) as Promise<Entry[]>

export const filesPlanReadAsRoot = (path: string): Promise<RootReadPlan> =>
  App.FilesPlanReadAsRoot(path) as Promise<RootReadPlan>

/** Reads a file the login user cannot read, through sudo. */
export async function filesReadAsRoot(serverID: string, path: string): Promise<FileContent> {
  const raw = (await App.FilesReadAsRoot(serverID, path)) as unknown as RawFile
  return { ...raw, data: decodeBase64(raw.data) }
}

export const filesStat = (serverID: string, path: string): Promise<Entry> =>
  App.FilesStat(serverID, path) as Promise<Entry>

export async function filesRead(serverID: string, path: string): Promise<FileContent> {
  const raw = (await App.FilesRead(serverID, path)) as unknown as RawFile
  return { ...raw, data: decodeBase64(raw.data) }
}

/** Replaces the file atomically; ask the user first when it already exists. */
export const filesWrite = (serverID: string, path: string, data: Uint8Array): Promise<Entry> =>
  App.FilesWrite(serverID, path, encodeBase64(data) as unknown as number[]) as Promise<Entry>

export const filesMkdir = (serverID: string, path: string): Promise<void> =>
  App.FilesMkdir(serverID, path)

/** Makes an empty file; fails with FS_EXISTS rather than replacing one. */
export const filesCreate = (serverID: string, path: string): Promise<void> =>
  App.FilesCreate(serverID, path)

/** Fails with FS_EXISTS rather than replacing `to`. */
export const filesRename = (serverID: string, from: string, to: string): Promise<void> =>
  App.FilesRename(serverID, from, to)

export const filesPlanRemove = (serverID: string, path: string): Promise<RemovePlan> =>
  App.FilesPlanRemove(serverID, path) as Promise<RemovePlan>

/** Runs plan.command; fails with FS_STALE when the path changed since the plan. */
export const filesRemove = (serverID: string, plan: RemovePlan): Promise<void> =>
  App.FilesRemove(serverID, plan.path, plan.command)

/** zip, tar.gz (shown as GZ) or tar; folders and files alike. */
export type ArchiveFormat = 'zip' | 'tar.gz' | 'tar'

export interface CompressPlan {
  /** Next to the source, never an existing name. */
  output: string
  /** Exactly what filesCompress runs. */
  command: string
  /** The same archiver with sudo, for a terminal when the folder is not writable. */
  sudo: string
}

/** Several items of one folder into one archive named Archive. */
export const filesPlanCompressMany = (
  serverID: string,
  paths: string[],
  format: ArchiveFormat,
): Promise<CompressPlan> => App.FilesPlanCompressMany(serverID, paths, format)

/** Runs plan.command; fails with FS_STALE when the plan no longer holds. */
export const filesCompressMany = (
  serverID: string,
  paths: string[],
  format: ArchiveFormat,
  plan: CompressPlan,
): Promise<CompressPlan> => App.FilesCompressMany(serverID, paths, format, plan.command)

export interface SaveResult {
  entry: Entry
  /** Path of the copy made of the previous version, when asked for. */
  backup?: string
}

/**
 * Saves editor text atomically. With backup, the current file is first
 * copied to "<name>.bak-<UTC time>" next to it.
 */
export const filesSave = (
  serverID: string,
  path: string,
  data: Uint8Array,
  opts: {
    backup: boolean
    /** The file as it was opened; saving fails with FS_CHANGED if the server copy differs. */
    expect?: { modTime: number; size: number }
  },
): Promise<SaveResult> =>
  App.FilesSave(
    serverID,
    path,
    encodeBase64(data) as unknown as number[],
    // Plain data is what crosses the bridge; the generated class only adds helpers.
    opts as Parameters<typeof App.FilesSave>[3],
  ) as Promise<SaveResult>

export type SaveOpts = Parameters<typeof filesSave>[3]

/** How the Editor would save a file as root through sudo (ADR 0018). */
export interface RootSavePlan {
  /** Exactly what runs as root; the text goes in on stdin. */
  command: string
  /** command as it runs through sudo, for the confirmation. */
  sudo: string
  /** The file written: the path, or what it links to. */
  target: string
  backup?: string
}

export const filesPlanSaveAsRoot = (
  serverID: string,
  path: string,
  opts: SaveOpts,
): Promise<RootSavePlan> =>
  App.FilesPlanSaveAsRoot(serverID, path, opts as Parameters<typeof App.FilesPlanSaveAsRoot>[2])

/** Saves exactly as plan was confirmed; FS_STALE if the file changed meanwhile. */
export const filesSaveAsRoot = (
  serverID: string,
  path: string,
  data: Uint8Array,
  opts: SaveOpts,
  plan: RootSavePlan,
): Promise<SaveResult> =>
  App.FilesSaveAsRoot(
    serverID,
    path,
    encodeBase64(data) as unknown as number[],
    opts as Parameters<typeof App.FilesSaveAsRoot>[3],
    plan as Parameters<typeof App.FilesSaveAsRoot>[4],
  ) as Promise<SaveResult>

export interface Access {
  /** Saving would work: file and folder writable, owner kept. */
  writable: boolean
  /** Command to prefill in a terminal to edit the file as root. */
  sudoEdit: string
}

export const filesAccess = (serverID: string, path: string): Promise<Access> =>
  App.FilesAccess(serverID, path)

export type SearchMode = 'name' | 'content'

export interface SearchQuery {
  /** Absolute and clean; content search refuses /, /proc, /sys, /dev and /run. */
  dir: string
  query: string
  mode: SearchMode
  matchCase: boolean
}

export interface SearchHit {
  path: string
  /** 1-based, content search only. */
  line?: number
  /** The text around the match, content search only. */
  text?: string
}

export interface SearchResult {
  hits: SearchHit[]
  /** More than 500 hits: the rest were cut. */
  truncated: boolean
  /** Places the account could not read. */
  denied: number
  /** The server-side 30 s limit ended the search. */
  timedOut: boolean
  command: string
}

/** Runs find or grep under q.dir; token names it for filesCancelSearch. */
export const filesSearch = (
  serverID: string,
  q: SearchQuery,
  token: string,
): Promise<SearchResult> => App.FilesSearch(serverID, q, token) as Promise<SearchResult>

export const filesCancelSearch = (token: string): Promise<void> => App.FilesCancelSearch(token)

/** What the subfolders of one folder hold (internal/fs.FolderSizes). */
export interface FolderSizes {
  /** size is in bytes; atLeast when something inside could not be read or is on another disk. */
  folders: { path: string; size: number; atLeast: boolean }[]
  /** Folders that could not be opened, the measured one itself included. */
  locked: string[]
  /** Time ran out: a folder in neither list was not reached. */
  partial: boolean
}

/** Runs du in dir, 30 s at most; token names it for filesCancelSearch. */
export const filesFolderSizes = (
  serverID: string,
  dir: string,
  token: string,
): Promise<FolderSizes> => App.FilesFolderSizes(serverID, dir, token)
