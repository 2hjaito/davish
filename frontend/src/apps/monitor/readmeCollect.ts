// Reads, with the calls the apps already make, what a server README holds.
// Every read is its own: one that fails says so in its part, the rest go on.
import { cronList } from '../../lib/api/cron'
import { dockerList } from '../../lib/api/docker'
import { toUserError } from '../../lib/api/errors'
import { monitorSystemInfo } from '../../lib/api/monitor'
import { nginxList, type NginxSite } from '../../lib/api/nginx'
import { portsList } from '../../lib/api/ports'
import { hasRuntime } from '../../lib/api/runtime'
import { servicesList } from '../../lib/api/services'
import { mockInfo } from './mock'
import { type Part, programOf, type ReadmeData, type ReadmeSite, servicesOf } from './readme'

/** A part from a read: absent when the server lacks the program, the error when it failed. */
async function part<T>(read: () => Promise<T[]>): Promise<Part<T>> {
  try {
    return { items: await read() }
  } catch (e) {
    const u = toUserError(e)
    return u.code === 'CMD_MISSING' ? undefined : { error: u.message }
  }
}

/** One line per server block that has a name, with what it serves. */
export function sitesOf(list: readonly NginxSite[]): ReadmeSite[] {
  const out: ReadmeSite[] = []
  for (const site of list) {
    for (const block of site.servers) {
      const names = block.names.filter((n) => n && n !== '_' && n !== 'localhost')
      if (names.length === 0) continue
      const expiries = site.certs
        .filter((c) => c.notAfter > 0 && c.names.some((n) => names.includes(n)))
        .map((c) => c.notAfter)
      out.push({
        names,
        serves: block.proxyPass.length > 0 ? block.proxyPass : block.root ? [block.root] : [],
        https: block.ssl,
        expires: expiries.length > 0 ? Math.min(...expiries) : undefined,
        enabled: site.enabled,
      })
    }
  }
  return out
}

export async function collectReadme(
  serverID: string,
  server: { name: string; host: string; notes?: string },
): Promise<ReadmeData> {
  const base: ReadmeData = {
    name: server.name,
    host: server.host,
    at: new Date(),
    notes: server.notes ?? '',
  }
  if (!hasRuntime) {
    return {
      ...base,
      system: { os: mockInfo.os, cpu: mockInfo.cpuModel, memTotal: mockInfo.memTotal },
    }
  }
  const [info, sites, services, containers, ports, cron] = await Promise.all([
    monitorSystemInfo(serverID).catch(() => null),
    part(async () => sitesOf(await nginxList(serverID))),
    part(async () => servicesOf(await servicesList(serverID))),
    part(async () =>
      (await dockerList(serverID)).map((c) => ({
        name: c.name,
        image: c.image,
        state: c.state,
        ports: c.ports,
      })),
    ),
    part(async () =>
      (await portsList(serverID)).ports
        .filter((p) => !p.loopback)
        .map((p) => ({ port: p.port, process: p.process, exposed: p.exposed }))
        .filter((p, i, all) => all.findIndex((q) => q.port === p.port) === i)
        .sort((a, b) => a.port - b.port),
    ),
    part(async () =>
      (await cronList(serverID)).jobs
        .filter((j) => j.enabled)
        .map((j) => ({
          when: j.schedule.reboot ? '@reboot' : j.schedule.raw,
          program: programOf(j.command),
          user: j.user ?? (j.source === 'root' ? 'root' : undefined),
        })),
    ),
  ])
  return {
    ...base,
    system: info
      ? {
          os: info.os,
          kernel: info.kernel,
          cpu: info.cpuModel,
          threads: info.threads,
          memTotal: info.memTotal,
          virt: info.virt,
          timezone: info.timezone,
        }
      : undefined,
    sites,
    services,
    containers,
    ports,
    cron,
  }
}
