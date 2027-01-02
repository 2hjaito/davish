// Typed wrappers for the package bindings (internal/app/packages.go).
import * as App from '../../../wailsjs/go/app/App'

import { hasRuntime } from './runtime'

/** zypper-dup is zypper on a rolling openSUSE (Tumbleweed, Slowroll), upgraded with dist-upgrade. */
export type Manager = 'apt' | 'dnf' | 'yum' | 'apk' | 'zypper' | 'zypper-dup'

/** The manager's command, as the user knows it. */
export const managerName = (m: Manager): string => (m === 'zypper-dup' ? 'zypper' : m)

export interface Package {
  name: string
  version: string
  summary: string
  /** Bytes; 0 when unknown. */
  size: number
}

export interface PackageUpdate {
  name: string
  current: string
  available: string
  security: boolean
}

export interface Inventory {
  manager: Manager
  installed: Package[]
  updates: PackageUpdate[]
  /** Seconds since apt fetched its lists; -1 when it never did. */
  listsAge: number
}

export type AppKind = 'runtime' | 'server' | 'tool'

/** A program found on the server (internal/packages.App). */
export interface ServerApp {
  id: string
  label: string
  kind: AppKind
  version: string
  path: string
  configs: string[]
  /** systemd units it may run as, most likely first. */
  units: string[]
  /** nvm or pyenv versions, or php-fpm binaries. */
  versions: string[]
}

export interface NpmGlobal {
  name: string
  version: string
}

/** A tool an app offers to install when the server lacks it. */
export type SetupTool =
  'docker' | 'nginx' | 'git' | 'mariadb' | 'postgres' | 'certbot' | 'sqlite3' | 'smartmontools'

/** How to install a tool (internal/packages.Setup). */
export interface Setup {
  tool: SetupTool
  /** '' when the server has no package manager Davish knows. */
  manager: Manager | ''
  /** '' when the user has to install it themselves. */
  command: string
  /** The command adds the user to a group: reconnect afterwards. */
  relogin: boolean
  /** The login user may run it (root, sudo group, or passwordless sudo). */
  canInstall: boolean
  /** The tool's program is on the server already. */
  installed: boolean
}

export type PackageOp =
  'install' | 'remove' | 'upgrade' | 'upgrade-all' | 'upgrade-security' | 'refresh'

/**
 * What removing the named packages would take away, as the host says it before
 * anything is removed (internal/packages.Preview): the packages named and the
 * ones that go with them because they depend on them.
 */
export interface Preview {
  /** The read-only command that was played on the host. */
  command: string
  /** Every package the change would take away; empty when failed. */
  packages: string[]
  /** The host could not say what would go; why keeps what it answered. */
  failed: boolean
  why: string
}

/** What a change ran, printed and exited with (internal/packages.Outcome). */
export interface Outcome {
  /** The command as a person would type it, with sudo. */
  command: string
  /** What it printed, in order; empty when it printed nothing. */
  stdout: string
  stderr: string
  /**
   * What the host's own program said about itself, not about the command —
   * wsl.exe's note that a localhost proxy on this computer is not mirrored
   * into the distribution. '' when it said nothing; shown once, as a hint.
   */
  notice: string
  exit: number
  /** Set when the user stopped the change, with what became of the process. */
  stopped?: Stop
  /** How long the command ran, in milliseconds, as Davish measured it. */
  ms?: number
}

/**
 * What a change the user stopped left behind (internal/packages.Stop): data,
 * so the window says it in the user's language, and so a stop that did not
 * work is not reported as one that did.
 */
export interface Stop {
  /** The process Davish started ended, and how long it took to. */
  killed: boolean
  waited: number
  /** The host could be asked what is still running (it cannot without pgrep). */
  checked: boolean
  /** What the host still ran the program as, a line each. */
  left: string[]
}

export const packagesInventory = (serverID: string): Promise<Inventory> =>
  App.PackagesInventory(serverID) as Promise<Inventory>
export const packagesApps = (serverID: string): Promise<ServerApp[]> =>
  App.PackagesApps(serverID) as Promise<ServerApp[]>
export const packagesNpmGlobals = (serverID: string): Promise<NpmGlobal[]> =>
  App.PackagesNpmGlobals(serverID)
/** The command to type into a terminal; nothing runs. */
export const packagesPlan = (
  manager: Manager,
  op: PackageOp,
  names: string[],
  /** The login is already root: no sudo, and none installed. */
  root: boolean,
): Promise<string> => App.PackagesPlan(manager, op, names, root)

/**
 * The command the change would run, with the flags that answer the manager's
 * questions and the sudo it runs under: what the confirmation shows, from the
 * same builder the run uses (packages.PlanRun), so the dialog promises exactly
 * the line that runs.
 */
export const packagesRunPlan = (
  manager: Manager,
  op: PackageOp,
  names: string[],
  /** The login is already root: no sudo in the command. */ root: boolean,
): Promise<string> => App.PackagesRunPlan(manager, op, names, root)

/**
 * Plays a removal on the host without changing anything, and answers every
 * package it would take away: the ones named, and the ones that go with them
 * because they depend on them (internal/packages.Preview). A host that cannot
 * answer says so in the Preview rather than failing the call.
 */
export const packagesPreview = (
  serverID: string,
  manager: Manager,
  op: PackageOp,
  names: string[],
): Promise<Preview> =>
  hasRuntime
    ? (App.PackagesPreview(serverID, manager, op, names) as Promise<Preview>)
    : Promise.resolve({ command: '', packages: names, failed: false, why: '' })

export const packagesCheckSecurity = (serverID: string): Promise<void> =>
  App.PackagesCheckSecurity(serverID)

/**
 * Runs the change Davish planned, as root, for a host with no terminal to
 * type the command into, and answers with what it printed. What it prints
 * arrives while it runs as packages:line (onPackagesLines), so the panel fills
 * up instead of waiting for the end. sudo asking for a password is
 * SUDO_PASSWORD_REQUIRED, for the prompt to answer.
 */
export const packagesRun = (
  serverID: string,
  manager: Manager,
  op: PackageOp,
  names: string[],
  root: boolean,
): Promise<Outcome> =>
  hasRuntime
    ? (App.PackagesRun(serverID, manager, op, names, root) as Promise<Outcome>)
    : Promise.resolve({
        command: `sudo ${managerName(manager)} ${op}${names.length ? ' ' + names.join(' ') : ''}`,
        stdout: 'The browser preview runs nothing; this is what a real run would say.\n',
        stderr: '',
        notice: '',
        exit: 0,
      })

/**
 * Stops the change running on the host, leaving in the panel what it had
 * printed. What became of the process is in the Outcome of packagesRun
 * (Stop), because a kill through wsl.exe does not always reach the
 * distribution.
 */
export const packagesStop = (serverID: string): Promise<boolean> =>
  hasRuntime ? App.PackagesStop(serverID) : Promise.resolve(true)

// The browser preview has no server: an Ubuntu one, as a stand-in.
const mockSetup: Record<SetupTool, string> = {
  docker:
    'sudo apt-get update && sudo apt-get install docker.io && { sudo apt-get install docker-compose-v2 || sudo apt-get install docker-compose || true; } && sudo systemctl enable --now docker && sudo usermod -aG docker "$USER"',
  nginx: 'sudo apt-get update && sudo apt-get install nginx && sudo systemctl enable --now nginx',
  git: 'sudo apt-get update && sudo apt-get install git',
  mariadb:
    'sudo apt-get update && sudo apt-get install mariadb-server && sudo systemctl enable --now mariadb',
  postgres:
    'sudo apt-get update && sudo apt-get install postgresql && sudo systemctl enable --now postgresql',
  certbot: 'sudo apt-get update && sudo apt-get install certbot python3-certbot-nginx',
  sqlite3: 'sudo apt-get update && sudo apt-get install sqlite3',
  smartmontools: 'sudo apt-get update && sudo apt-get install smartmontools',
}

/** The command that installs tool, to type into a terminal; nothing runs. */
export const packagesSetup = (serverID: string, tool: SetupTool): Promise<Setup> =>
  hasRuntime
    ? (App.PackagesSetup(serverID, tool) as Promise<Setup>)
    : Promise.resolve({
        tool,
        manager: 'apt',
        command: mockSetup[tool],
        relogin: tool === 'docker',
        canInstall: true,
        installed: true,
      })
