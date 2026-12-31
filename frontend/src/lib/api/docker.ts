// Typed wrappers for the Docker bindings (internal/app/docker.go).
import * as App from '../../../wailsjs/go/app/App'
import type { docker } from '../../../wailsjs/go/models'

/** rm deletes a stopped container. */
export type ContainerAction = 'start' | 'stop' | 'restart' | 'rm'

/** One row of docker ps -a. */
export interface Container {
  id: string
  name: string
  image: string
  /** created, running, restarting, paused, exited, removing, dead */
  state: string
  /** Docker's own summary, in English: "Up 3 hours", "Exited (1) 2 minutes ago". */
  status: string
  ports: string
  command: string
  created: string
  /** Docker's "6 days ago", in English. */
  runningFor: string
  /** docker compose project and service, when started by compose. */
  project?: string
  service?: string
  /** The compose project's folder and first compose file. */
  projectDir?: string
  projectFile?: string
}

export interface ContainerStats {
  id: string
  /** Percent of one core; can pass 100. */
  cpu: number
  memUsed: number
  memLimit: number
  pids: number
}

export interface ContainerDetail {
  name: string
  image: string
  state: string
  exitCode: number
  /** Docker's message when the container could not start. */
  error: string
  oomKilled: boolean
  /** healthy, unhealthy, starting; empty without a health check. */
  health: string
  /** The check's own command (CMD-SHELL …), when the container has one. */
  healthTest?: string[]
  /** What the check last printed: why "unhealthy", in its own words. */
  healthOutput?: string
  /** Failed attempts in a row. */
  healthFails?: number
  /** RFC 3339, empty if it never ran. */
  startedAt: string
  restarts: number
  /** no, always, unless-stopped, on-failure */
  policy: string
  ports: string[]
  mounts: string[]
  /** The whole docker inspect document, indented. */
  json: string
}

export interface LogLine {
  /** RFC 3339 with nanoseconds. */
  time: string
  text: string
  stderr: boolean
}

export interface ActionPlan {
  name: string
  action: ContainerAction
  /** Exactly what dockerAct runs; show it before stop and restart. */
  command: string
  confirm: boolean
  /** The command with sudo, for a terminal when the server needs root. */
  sudo: string
}

export const dockerList = (serverID: string): Promise<Container[]> => App.DockerList(serverID)

export const dockerStats = (serverID: string): Promise<ContainerStats[]> =>
  App.DockerStats(serverID)

export const dockerInspect = (serverID: string, name: string): Promise<ContainerDetail> =>
  App.DockerInspect(serverID, name)

export const dockerLogs = (serverID: string, name: string): Promise<LogLine[]> =>
  App.DockerLogs(serverID, name).then((l) => l.lines)

export const dockerPlan = (
  serverID: string,
  name: string,
  action: ContainerAction,
): Promise<ActionPlan> => App.DockerPlan(serverID, name, action) as Promise<ActionPlan>

export const dockerAct = (serverID: string, name: string, action: ContainerAction): Promise<void> =>
  App.DockerAct(serverID, name, action)

/** One row of docker images. */
export interface Image {
  /** sha256:…, full */
  id: string
  repository: string
  tag: string
  created: string
  /** "2 days ago", in English from docker */
  createdSince: string
  size: number
  /** Containers, running or not, created from it. */
  containers: number
  /** Untagged: no tag points at it any more. */
  dangling: boolean
}

export interface Layer {
  createdBy: string
  size: number
  comment?: string
}

export interface ImageDetail {
  /** Oldest first, as the Dockerfile reads. */
  layers: Layer[]
  architecture: string
  os: string
  entrypoint?: string[]
  cmd?: string[]
  workingDir: string
  user: string
  env?: string[]
  exposedPorts?: string[]
}

export interface ImagePlan {
  ref: string
  /** Exactly what dockerRemoveImage runs. */
  command: string
  /** The docker run line typed into a terminal. */
  run: string
}

/** How commands name an image: repo:tag, or its ID when untagged. */
export const imageRef = (i: Image): string => (i.dangling ? i.id : `${i.repository}:${i.tag}`)

export const dockerImages = (serverID: string): Promise<Image[]> => App.DockerImages(serverID)
export const dockerImage = (serverID: string, ref: string): Promise<ImageDetail> =>
  App.DockerImage(serverID, ref)
export const dockerPlanImage = (serverID: string, ref: string): Promise<ImagePlan> =>
  App.DockerPlanImage(serverID, ref)

/** The container CLI the Docker app talks to on a server (internal/docker, ADR 0039). */
export interface Runtime {
  bin: 'docker' | 'podman'
  /** Set when it answers as Podman, a docker from podman-docker included. */
  podman: boolean
}

export interface Runtimes {
  available: Runtime[]
  current: Runtime
}

export const dockerRuntimes = (serverID: string): Promise<Runtimes> =>
  App.DockerRuntimes(serverID) as Promise<Runtimes>

export const dockerUseRuntime = (serverID: string, bin: Runtime['bin']): Promise<void> =>
  App.DockerUseRuntime(serverID, bin)
export const dockerRemoveImage = (serverID: string, ref: string, command: string): Promise<void> =>
  App.DockerRemoveImage(serverID, ref, command)

/** One docker volume. */
export interface Volume {
  name: string
  driver: string
  mountpoint: string
  created: string
  /** -1 when docker cannot tell. */
  size: number
  containers: number
  /** Named by docker with a hash, for one container. */
  anonymous: boolean
  project?: string
}

export interface VolumePlan {
  name: string
  command: string
}

export const dockerVolumes = (serverID: string): Promise<Volume[]> => App.DockerVolumes(serverID)
export const dockerPlanVolume = (serverID: string, name: string): Promise<VolumePlan> =>
  App.DockerPlanVolume(serverID, name)
export const dockerRemoveVolume = (
  serverID: string,
  name: string,
  command: string,
): Promise<void> => App.DockerRemoveVolume(serverID, name, command)

/** A published port; host empty means 127.0.0.1. */
export interface PortMap {
  host: string
  hostPort: number
  containerPort: number
  udp: boolean
}

/** A volume name or server path mounted into the container. */
export interface Mount {
  source: string
  target: string
  readOnly: boolean
}

/** The new container form (internal/docker.RunSpec). */
export interface RunSpec {
  name: string
  image: string
  ports: PortMap[]
  /** KEY=value lines. */
  env: string[]
  envFile: string
  mounts: Mount[]
  restart: '' | 'no' | 'always' | 'unless-stopped' | 'on-failure'
  network: string
  args: string[]
}

export interface RunPlan {
  /** The docker run line typed into a terminal. */
  command: string
  /** Ports bound to every address. */
  public: string[]
}

export const dockerPullCommand = (serverID: string, ref: string): Promise<string> =>
  App.DockerPullCommand(serverID, ref)

export const dockerPlanRun = (serverID: string, spec: RunSpec): Promise<RunPlan> =>
  App.DockerPlanRun(serverID, spec as docker.RunSpec)

export type ComposeAction = 'up' | 'down' | 'pull' | 'restart'

export const dockerComposeCommand = (
  serverID: string,
  project: string,
  dir: string,
  file: string,
  action: ComposeAction,
): Promise<string> => App.DockerComposeCommand(serverID, project, dir, file, action)

export type StackTemplate = 'blank' | 'web-db' | 'app-redis'

export interface StackPlan {
  path: string
  content: string
  /** Exactly what dockerCreateStack runs. */
  command: string
}

export const dockerPlanStack = (dir: string, template: StackTemplate): Promise<StackPlan> =>
  App.DockerPlanStack(dir, template)

/** FS_EXISTS when the folder has a compose.yaml already. */
export const dockerCreateStack = (
  serverID: string,
  dir: string,
  template: StackTemplate,
  command: string,
): Promise<void> => App.DockerCreateStack(serverID, dir, template, command)

export const dockerCreate = (
  serverID: string,
  kind: 'network' | 'volume',
  name: string,
): Promise<void> => App.DockerCreate(serverID, kind, name)

/** Where Docker keeps data and what each container mounts (internal/docker.DiskUse). */
export interface DiskUse {
  version: string
  rootDir: string
  mounts: {
    container: string
    project?: string
    type: 'volume' | 'bind'
    name?: string
    source: string
    dest: string
  }[]
}

export const dockerDiskUse = (serverID: string): Promise<DiskUse> =>
  App.DockerDiskUse(serverID) as Promise<DiskUse>

/** A compose project's own icon (a data: URL) or the framework its code uses. */
export interface StackIcon {
  icon?: string
  tech?: string
}

export const dockerStackIcon = (serverID: string, dir: string): Promise<StackIcon> =>
  App.DockerStackIcon(serverID, dir)

export const dockerRunCommand = (serverID: string, name: string): Promise<RunPlan> =>
  App.DockerRunCommand(serverID, name)
