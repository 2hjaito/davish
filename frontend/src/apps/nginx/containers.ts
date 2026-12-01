// nginx running in a Docker container (#370). The Nginx app manages an nginx
// installed on the server; when the server has none but a container serves
// nginx, offering the install command would put a second nginx on the host,
// competing with the container for ports 80 and 443.
import type { Container } from '../../lib/api/docker'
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
