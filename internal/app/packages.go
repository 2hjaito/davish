package app

import "davish/internal/packages"

// PackagesInventory lists the installed packages and the pending updates.
func (a *App) PackagesInventory(serverID string) (packages.Inventory, error) {
	if err := a.lock.Check(); err != nil {
		return packages.Inventory{}, err
	}
	return a.packages.Inventory(a.ctx, serverID)
}

// PackagesApps finds the runtimes and server programs installed.
func (a *App) PackagesApps(serverID string) ([]packages.App, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.packages.Apps(a.ctx, serverID)
}

// PackagesNpmGlobals lists the packages installed with npm -g.
func (a *App) PackagesNpmGlobals(serverID string) ([]packages.NpmGlobal, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.packages.NpmGlobals(a.ctx, serverID)
}

// PackagesPlan is the command for an action on packages, to type into a
// terminal; Davish never runs it. root says the login is already root, which
// takes no sudo and needs none installed.
func (a *App) PackagesPlan(manager, op string, names []string, root bool) (string, error) {
	return packages.PlanAction(manager, op, names, root)
}

// PackagesRunPlan is the command PackagesRun would run, for the confirmation to
// show before anything happens. It is the same builder, with the same flags and
// the same sudo, so the dialog promises exactly the line that runs rather than
// a tidier one (packages.PlanRun); the panel's own Outcome.Command is that same
// line, byte for byte.
func (a *App) PackagesRunPlan(manager, op string, names []string, root bool) (string, error) {
	return packages.PlanRun(manager, op, names, root)
}

// PackagesPreview plays a removal on the host without changing anything and
// answers every package it would take away, the ones named and the ones that go
// with them because they depend on them (packages.Preview). A manager that
// cannot answer without root says so in the Preview rather than failing the
// call, so the dialog can still list what was asked for.
func (a *App) PackagesPreview(serverID, manager, op string, names []string) (packages.Preview, error) {
	if err := a.lock.Check(); err != nil {
		return packages.Preview{}, err
	}
	return a.packages.Preview(a.ctx, serverID, manager, op, names)
}

// PackagesRun carries out a package change on a host Davish cannot type a
// command into — a WSL distribution, which has no terminal — and returns what
// it printed: the command PackagesRunPlan shows, as root through sudo, with the
// password asked for once per session (ADR 0018), and with the flags and
// environment that answer the manager's questions, since nothing there can
// (packages.PlanRun).
//
// What the command prints goes to the window while it runs, a batch of lines
// at a time as packages:line, so the panel shows the work rather than the
// promise of one; the call answers when the change is over.
func (a *App) PackagesRun(serverID, manager, op string, names []string, root bool) (packages.Outcome, error) {
	if err := a.lock.Check(); err != nil {
		return packages.Outcome{}, err
	}
	return a.packages.RunLive(a.ctx, serverID, manager, op, names, root)
}

// PackagesStop ends the change running on serverID, leaving in the panel what
// it had already printed. It says whether there was a change to stop; what
// became of the process the host ran is in the Outcome of PackagesRun
// (packages.Stop), because a kill through wsl.exe does not always reach the
// distribution.
func (a *App) PackagesStop(serverID string) (bool, error) {
	if err := a.lock.Check(); err != nil {
		return false, err
	}
	return a.packages.Stop(serverID), nil
}

// PackagesCheckSecurity notifies pending security fixes, on connection.
func (a *App) PackagesCheckSecurity(serverID string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.packages.CheckSecurity(a.ctx, serverID)
}

// PackagesSetup is the command that installs a missing tool, to type into
// a terminal; Davish never runs it.
func (a *App) PackagesSetup(serverID, tool string) (packages.Setup, error) {
	if err := a.lock.Check(); err != nil {
		return packages.Setup{}, err
	}
	return a.packages.Setup(a.ctx, serverID, tool)
}
