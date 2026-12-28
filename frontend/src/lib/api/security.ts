// Typed wrappers for the security binding (internal/app/security.go).
import * as App from '../../../wailsjs/go/app/App'

export interface Login {
  time: string
  user: string
  ip: string
  method: string
}

export interface Attempts {
  ip: string
  count: number
  users: string[]
  last: string
}

export interface HourCount {
  /** Server time, "2006-01-02T15". */
  hour: string
  count: number
}

export interface UserCount {
  user: string
  count: number
}

export interface Session {
  user: string
  tty: string
  since: string
  /** The remote host, '' for a local login. */
  from: string
}

export interface Firewall {
  installed: boolean
  needsRoot: boolean
  active: boolean
  lines: string[]
  banned?: string[]
  /** ufw's rules as `ufw show added` prints them, one command each (#325). */
  added?: string[]
  /** How long a ban lasts, in seconds; 0 when fail2ban would not say. */
  bantime?: number
  /** fail2ban's jails, sshd among them, each with what it bans now (#325). */
  jails?: {
    name: string
    banned: string[]
    /** "Currently failed" and "Total failed": attempts the jail matched. */
    failedNow?: number
    failedTotal?: number
    /** "Total banned", counted since fail2ban started. */
    bannedTotal?: number
  }[]
}

export interface SecurityReport {
  root: boolean
  /** sudo runs without asking for a password. */
  sudo: boolean
  /** Actions can run through sudo, with the session's password asked once (ADR 0018). */
  canSudo: boolean
  /** What needs root was read as root. */
  asRoot: boolean
  /** Root would show more once given the password; sudoRead is what then runs. */
  askSudo: boolean
  sudoRead?: string
  /** 'journal', 'auth.log', or '' when neither was readable. */
  source: string
  accepted: Login[]
  failed: Attempts[]
  failedTotal: number
  /** Failed logins for a user that does not exist. */
  invalidTotal: number
  /** Addresses that failed, before failed is cut to 50. */
  failedIPs: number
  acceptedTotal: number
  targets: UserCount[]
  /** Failed logins per hour up to now, gaps filled, at most a week. */
  hourly: HourCount[] | null
  sessions: Session[] | null
  last: string[]
  lastb: string[]
  lastbDenied: boolean
  ufw: Firewall
  fail2ban: Firewall
  /** sshd's PasswordAuthentication: 'yes', 'no' or '' when unknown. */
  passwordAuth: string
  /** Davish's own drop-in turned it off, so Davish can undo it (ADR 0029). */
  passwordOurs: boolean
  disablePassword: string
}

/** What the Security app can do to one address (internal/security/actions.go). */
export type SecurityAction = 'block' | 'unblock' | 'ban' | 'unban'

export interface SecurityPlan {
  /** What Davish runs once confirmed: as root, or with sudo -n. */
  command: string
  /** The same with plain sudo, for Terminal. */
  terminal: string
}

export const securityReport = (serverID: string): Promise<SecurityReport> =>
  App.SecurityReport(serverID)

export const securityPlan = (
  action: SecurityAction,
  ip: string,
  root: boolean,
): Promise<SecurityPlan> => App.SecurityPlan(action, ip, root)

/** The command that lifts ip's ban in any fail2ban jail (#325). */
export const securityPlanUnban = (jail: string, ip: string, root: boolean): Promise<SecurityPlan> =>
  App.SecurityPlanUnban(jail, ip, root)

/** Runs the command securityPlanUnban gave, once confirmed. */
export const securityUnban = (
  serverID: string,
  jail: string,
  ip: string,
  command: string,
): Promise<void> => App.SecurityUnban(serverID, jail, ip, command)

/** A ufw rule to add, field by field (internal/security/rules.go). */
export interface RuleSpec {
  action: 'allow' | 'deny' | 'reject' | 'limit'
  /** One port, a range such as 6000:6010 or a list such as 80,443; '' for every port. */
  port: string
  /** 'tcp', 'udp' or '' for both. */
  proto: string
  /** An address or range, '' for anywhere. */
  from: string
}

/** What turning ufw on would do to the SSH login (internal/security/toggle.go). */
export interface EnableCheck {
  /** A rule surely lets the SSH login in, or incoming is allowed by default. */
  sshAllowed: boolean
  /** The port the login came in on, 0 when unknown. */
  sshPort: number
  /** 'deny', 'reject', 'allow' or '' when unknown. */
  defaultIncoming: string
  /** What Terminal gets once confirmed: `sudo ufw enable`. */
  command: string
}

/** Reads what turning ufw on would do (#325); viaSudo when the login is not root. */
export const securityCheckEnable = (serverID: string, viaSudo: boolean): Promise<EnableCheck> =>
  App.SecurityCheckEnable(serverID, viaSudo)

/** The command that turns ufw off. */
export const securityPlanDisableUFW = (root: boolean): Promise<SecurityPlan> =>
  App.SecurityPlanDisableUFW(root)

/** Runs the command securityPlanDisableUFW gave, once confirmed. */
export const securityDisableUFW = (serverID: string, command: string): Promise<void> =>
  App.SecurityDisableUFW(serverID, command)

/** The command that adds one ufw rule (#325). */
export const securityPlanAddRule = (spec: RuleSpec, root: boolean): Promise<SecurityPlan> =>
  App.SecurityPlanAddRule(spec, root)

/** Runs the command securityPlanAddRule gave, once confirmed. */
export const securityAddRule = (serverID: string, spec: RuleSpec, command: string): Promise<void> =>
  App.SecurityAddRule(serverID, spec, command)

/** The command that deletes one ufw rule, as `ufw show added` lists it (#325). */
export const securityPlanDeleteRule = (line: string, root: boolean): Promise<SecurityPlan> =>
  App.SecurityPlanDeleteRule(line, root)

/** Runs the command securityPlanDeleteRule gave, once confirmed. */
export const securityDeleteRule = (
  serverID: string,
  line: string,
  command: string,
): Promise<void> => App.SecurityDeleteRule(serverID, line, command)

export const securityApply = (
  serverID: string,
  action: SecurityAction,
  ip: string,
  command: string,
): Promise<void> => App.SecurityApply(serverID, action, ip, command)

/** What sshd does about password logins, and why turning them off is not offered. */
export interface PasswordStatus {
  password: string
  kbdInteractive: string
  ours: boolean
  /** noInclude, match, methods, control or password (internal/security/password.go). */
  blocked: string[]
}

export interface PasswordPlan {
  status: SecurityPlan
  disable: SecurityPlan
  /** Undoes disable: removes the drop-in and reloads sshd. */
  enable: SecurityPlan
}

export const securityPasswordStatus = (serverID: string): Promise<PasswordStatus> =>
  App.SecurityPasswordStatus(serverID)

export const securityPasswordPlan = (root: boolean): Promise<PasswordPlan> =>
  App.SecurityPasswordPlan(root)

export const securityDisablePassword = (serverID: string, command: string): Promise<void> =>
  App.SecurityDisablePassword(serverID, command)

export const securityEnablePassword = (serverID: string, command: string): Promise<void> =>
  App.SecurityEnablePassword(serverID, command)
