package app

import "davish/internal/users"

// UsersReadRemoval tells what removing an account takes away, changing nothing.
func (a *App) UsersReadRemoval(serverID, name string) (users.Removal, error) {
	if err := a.lock.Check(); err != nil {
		return users.Removal{}, err
	}
	return a.users.ReadRemoval(a.ctx, serverID, name)
}

// UsersPlanRemove gives the command that removes an account.
func (a *App) UsersPlanRemove(serverID, name string, dropHome bool) (users.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return users.Plan{}, err
	}
	return a.users.PlanRemove(a.ctx, serverID, name, dropHome)
}

// UsersRemove runs the confirmed removal; it returns the home folder it kept.
func (a *App) UsersRemove(serverID, name string, dropHome bool, command string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.users.Remove(a.change(), serverID, name, dropHome, command)
}
