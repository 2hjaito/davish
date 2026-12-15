package app

import "davish/internal/store"

// CredentialView is a saved credential as Settings lists it: never its
// secret, only whether one is saved.
type CredentialView struct {
	store.Credential
	HasSecret bool `json:"hasSecret"`
}

// Credentials lists the saved credentials (ADR 0045).
func (a *App) Credentials() ([]CredentialView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	list, err := a.store.Credentials(a.ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CredentialView, len(list))
	for i, c := range list {
		out[i] = CredentialView{Credential: c, HasSecret: a.store.CredentialHasSecret(c.ID)}
	}
	return out, nil
}

// SaveCredential adds or replaces a saved credential; secret is its password
// or key passphrase, "" to keep the one saved.
func (a *App) SaveCredential(c store.Credential, secret string) (CredentialView, error) {
	if err := a.lock.Check(); err != nil {
		return CredentialView{}, err
	}
	saved, err := a.store.SaveCredential(a.ctx, c, secret)
	if err != nil {
		return CredentialView{}, err
	}
	return CredentialView{Credential: saved, HasSecret: a.store.CredentialHasSecret(saved.ID)}, nil
}

// DeleteCredential removes a saved credential and its secret; servers filled
// from it keep their own copy.
func (a *App) DeleteCredential(id string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.store.DeleteCredential(a.ctx, id)
}
