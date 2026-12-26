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
