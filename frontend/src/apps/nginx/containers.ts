// nginx running in a Docker container (#370). When the server has no nginx of
// its own but a container serves it, the Nginx app manages that one instead:
// offering the install command would put a second nginx on the host,
// competing with the container for ports 80 and 443.
import type { Container } from '../../lib/api/docker'
import type { NginxContainer, NginxSite } from '../../lib/api/nginx'
import { imageTech } from '../docker/tech'

/** The running containers with an nginx image, by name. */
export function nginxContainers(list: readonly Container[]): Container[] {
  return list
    .filter((c) => c.state === 'running' && imageTech(c.image) === 'nginx')
    .sort((a, b) => a.name.localeCompare(b.name))
}

/**
 * The nginx containers list reports, or none when it fails: without Docker,
 * or with a socket that needs a sudo password, the app keeps offering the
 * install command as before rather than asking for that password.
 */
export async function lookForNginx(list: () => Promise<Container[]>): Promise<Container[]> {
  try {
    return nginxContainers(await list())
  } catch {
    return []
  }
}

/** The container to manage: the one chosen before while it still runs, else the first. */
export function pickContainer(
  list: readonly Container[],
  saved: string | undefined,
): string | null {
  if (saved && list.some((c) => c.name === saved)) return saved
  return list[0]?.name ?? null
}

/** Where a config file opens: in the Editor, on the server, or read-only from the container. */
export type FileTarget = { editor: string } | { view: string }

/**
 * path is nginx's name for the file; hostPath where a mount puts it on the
 * server. On the server itself both are the same file. In a container a file
 * is edited only where a mount puts it, since edits inside the container are
 * lost when it is recreated, and never for nginx-proxy-manager, which rewrites
 * its files from its own database.
 */
export function fileTarget(
  path: string,
  hostPath: string | undefined,
  container: NginxContainer | null,
): FileTarget {
  if (!container) return { editor: path }
  if (hostPath && !container.managed) return { editor: hostPath }
  return { view: path }
}

/** Why a site of a container is not edited like one on the server, if it is not. */
export type SiteNote = 'managed' | 'inside' | 'fileMount'

export function siteNote(site: NginxSite, container: NginxContainer | null): SiteNote | null {
  if (!container) return null
  if (container.managed) return 'managed'
  if (!site.hostPath) return 'inside'
  return site.fileMount ? 'fileMount' : null
}
