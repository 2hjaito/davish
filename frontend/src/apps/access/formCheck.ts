// What the server would refuse in the add-account form, said before asking
// it, in the user's language. The rules copy internal/access (access.go
// userName, user.go CheckFolder, group.go GroupPrefix); formCheck.test.ts
// holds them to the same cases.
import { t } from '../../lib/i18n'

const userName = /^[a-z][a-z0-9-]{1,20}$/
const safeFolder = /^\/[A-Za-z0-9._@+=,:/ -]*$/
const maxFolders = 20
const maxFolderLen = 512

/** Folders never shared whole; one inside them may be, unless under refusedTrees. */
const refusedFolders = [
  '/',
  '/root',
  '/etc',
  '/home',
  '/var',
  '/usr',
  '/opt',
  '/srv',
  '/boot',
  '/tmp',
]
/** Folders refused with everything under them. */
const refusedTrees = [
  '/root',
  '/etc/ssh',
  '/etc/ssl/private',
  '/proc',
  '/sys',
  '/dev',
  '/run',
  '/boot',
  '/var/lib/docker',
  '/var/backups',
]

/** path.Clean's answer is the path itself: no //, no . or .., no trailing /. */
function clean(f: string): boolean {
  if (f === '/') return true
  if (f.endsWith('/') || f.includes('//')) return false
  return !f
    .split('/')
    .slice(1)
    .some((p) => p === '.' || p === '..')
}

/** The account name as the form sends it: Linux names are lower case. */
export const accountName = (typed: string) => typed.trim().toLowerCase()

/** Why one folder cannot be shared, or '' when it can (internal/access CheckFolder). */
export function folderProblem(f: string): string {
  const c = t.access.check
  if (f.length > maxFolderLen || !safeFolder.test(f) || !clean(f)) return c.bad(f)
  if (refusedTrees.some((r) => f === r || f.startsWith(r + '/'))) return c.refused(f)
  if (refusedFolders.includes(f)) return c.wide(f)
  return ''
}

/** Why the form cannot be sent, or '' when it can. */
export function checkUserForm(typedName: string, folders: readonly string[]): string {
  const c = t.access.check
  const name = accountName(typedName)
  if (!userName.test(name) || ('davish-' + name).startsWith('davish-g-')) return c.name
  if (folders.length > maxFolders) return c.tooMany
  const seen = new Set<string>()
  for (const f of folders) {
    const p = folderProblem(f)
    if (p) return p
    if (seen.has(f)) return c.twice(f)
    seen.add(f)
  }
  return ''
}
