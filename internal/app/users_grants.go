package app

import "davish/internal/users"

// UsersReadGrants reads what an account may do now.
func (a *App) UsersReadGrants(serverID, name string) (users.Current, error) {
	if err := a.lock.Check(); err != nil {
		return users.Current{}, err
	}
	return a.users.ReadGrants(a.ctx, serverID, name)
}

// UsersPlanGrants gives the change and the command that set an account's rights.
func (a *App) UsersPlanGrants(serverID, name string, want users.Grants) (users.GrantPlan, error) {
	if err := a.lock.Check(); err != nil {
		return users.GrantPlan{}, err
	}
	return a.users.PlanGrants(a.ctx, serverID, name, want)
}

// UsersApplyGrants runs the confirmed command.
func (a *App) UsersApplyGrants(serverID, name string, want users.Grants, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.users.ApplyGrants(a.change(), serverID, name, want, command)
}
