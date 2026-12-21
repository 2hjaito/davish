package app

import (
	"davish/internal/security"
	"davish/internal/store"
)

// SecurityReport reads SSH logins, failed attempts, ufw and fail2ban.
func (a *App) SecurityReport(serverID string) (security.Report, error) {
	if err := a.lock.Check(); err != nil {
		return security.Report{}, err
	}
	return a.security.Report(a.ctx, serverID)
}

// SecurityPlan is the command that blocks, unblocks, bans or unbans ip,
// to show before it runs.
func (a *App) SecurityPlan(action, ip string, root bool) (security.Plan, error) {
	return security.PlanAction(action, ip, root)
}

// SecurityApply runs the confirmed command of SecurityPlan.
func (a *App) SecurityApply(serverID, action, ip, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.security.Apply(a.change(), serverID, action, ip, command)
}

// SecurityPasswordStatus is what sshd does about password logins and
// whether turning them off is safe to offer.
func (a *App) SecurityPasswordStatus(serverID string) (security.PasswordStatus, error) {
	if err := a.lock.Check(); err != nil {
		return security.PasswordStatus{}, err
	}
	srv, err := a.store.Server(a.ctx, serverID)
	if err != nil {
		return security.PasswordStatus{}, err
	}
	return a.security.ReadPasswordStatus(a.ctx, serverID, srv.Auth != store.AuthPassword, srv.ControlPath != "")
}

// SecurityPasswordPlan is the commands that turn password logins off and
// back on, to show before they run.
func (a *App) SecurityPasswordPlan(root bool) security.PasswordPlan {
	return security.PlanPassword(root)
}

// SecurityDisablePassword runs the confirmed command that turns password
// logins off, with the key checked before and after (ADR 0029).
func (a *App) SecurityDisablePassword(serverID, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.security.DisablePassword(a.change(), serverID, command)
}

// SecurityEnablePassword runs the confirmed command that undoes it.
func (a *App) SecurityEnablePassword(serverID, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.security.EnablePassword(a.change(), serverID, command)
}

// SecurityPlanUnban gives the command that lifts ip's ban in a fail2ban
// jail, any jail (#325).
func (a *App) SecurityPlanUnban(jail, ip string, root bool) (security.Plan, error) {
	return security.PlanUnban(jail, ip, root)
}

// SecurityUnban runs the command SecurityPlanUnban gave, once confirmed.
func (a *App) SecurityUnban(serverID, jail, ip, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.security.Unban(a.change(), serverID, jail, ip, command)
}

// SecurityPlanDeleteRule gives the command that deletes one ufw rule, as
// `ufw show added` lists it (#325).
func (a *App) SecurityPlanDeleteRule(line string, root bool) (security.Plan, error) {
	return security.PlanDeleteRule(line, root)
}

// SecurityDeleteRule runs the command SecurityPlanDeleteRule gave, once
// confirmed.
func (a *App) SecurityDeleteRule(serverID, line, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.security.DeleteRule(a.change(), serverID, line, command)
}

// SecurityPlanAddRule gives the command that adds one ufw rule (#325).
func (a *App) SecurityPlanAddRule(spec security.RuleSpec, root bool) (security.Plan, error) {
	return security.PlanAddRule(spec, root)
}

// SecurityAddRule runs the command SecurityPlanAddRule gave, once confirmed.
func (a *App) SecurityAddRule(serverID string, spec security.RuleSpec, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.security.AddRule(a.change(), serverID, spec, command)
}

// SecurityCheckEnable reads what turning ufw on would do to the SSH login
// (#325). viaSudo is whether the rules are read through sudo.
func (a *App) SecurityCheckEnable(serverID string, viaSudo bool) (security.EnableCheck, error) {
	if err := a.lock.Check(); err != nil {
		return security.EnableCheck{}, err
	}
	return a.security.CheckEnable(a.ctx, serverID, viaSudo)
}

// SecurityPlanDisableUFW gives the command that turns ufw off.
func (a *App) SecurityPlanDisableUFW(root bool) security.Plan {
	return security.PlanDisableUFW(root)
}

// SecurityDisableUFW runs the command SecurityPlanDisableUFW gave, once
// confirmed.
func (a *App) SecurityDisableUFW(serverID, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.security.DisableUFW(a.change(), serverID, command)
}
