package app

import "davish/internal/svc"

// ServicesList returns the server's systemd services sorted by name.
func (a *App) ServicesList(serverID string) ([]svc.Unit, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.services.List(a.ctx, serverID)
}

// ServicesStatus returns the detail of one service.
func (a *App) ServicesStatus(serverID, unit string) (svc.Status, error) {
	if err := a.lock.Check(); err != nil {
		return svc.Status{}, err
	}
	return a.services.Status(a.ctx, serverID, unit)
}

// ServicesJournal returns a service's latest log lines.
func (a *App) ServicesJournal(serverID, unit string) (svc.Journal, error) {
	if err := a.lock.Check(); err != nil {
		return svc.Journal{}, err
	}
	return a.services.Journal(a.ctx, serverID, unit)
}

// ServicesPlan returns the exact command an action would run, and whether
// the UI must confirm it first.
func (a *App) ServicesPlan(unit, action string) (svc.Plan, error) {
	return svc.PlanAction(unit, action)
}

// ServicesAct starts, stops or restarts a service. Stop and restart must
// have been confirmed with the command from ServicesPlan.
func (a *App) ServicesAct(serverID, unit, action string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.services.Act(a.change(), serverID, unit, action)
}

// ServicesPlanRemove describes removing unit: deleting an admin's unit,
// masking a package's, or clearing the failure of one already gone.
func (a *App) ServicesPlanRemove(serverID, unit string) (svc.RemovePlan, error) {
	if err := a.lock.Check(); err != nil {
		return svc.RemovePlan{}, err
	}
	return a.services.PlanRemove(a.ctx, serverID, unit)
}

// ServicesRemove runs the confirmed command of ServicesPlanRemove.
func (a *App) ServicesRemove(serverID, unit, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.services.Remove(a.change(), serverID, unit, command)
}
