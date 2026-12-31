package app

import "davish/internal/users"

// UsersList reads a server's people's accounts and who its sshd lets in.
func (a *App) UsersList(serverID string) (users.Listing, error) {
	if err := a.lock.Check(); err != nil {
		return users.Listing{}, err
	}
	return a.users.List(a.ctx, serverID)
}

// UsersPlanCreate gives the command that creates an account.
func (a *App) UsersPlanCreate(serverID string, spec users.Spec) (users.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return users.Plan{}, err
	}
	return a.users.PlanCreate(a.ctx, serverID, spec)
}

// UsersCreate runs the confirmed create command.
func (a *App) UsersCreate(serverID string, spec users.Spec, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.users.Create(a.change(), serverID, spec, command)
}

// UsersCaps reads what the login account of serverID may do, as that
// account: the window dims what it could not use (ADR 0057, step 5b).
func (a *App) UsersCaps(serverID string) (users.Caps, error) {
	if err := a.lock.Check(); err != nil {
		return users.Caps{}, err
	}
	return a.users.ReadCaps(a.ctx, serverID)
}
