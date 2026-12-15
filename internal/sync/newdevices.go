package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// seenFile keeps which devices this computer has already shown, per account.
// It holds device ids only, nothing secret.
const seenFile = "sync_devices_seen.json"

type seenDevices struct {
	Account string   `json:"account"`
	IDs     []string `json:"ids"`
}

// NewDevices returns the computers that signed in to the account since this
// one last looked (spec 6.2), so an unexpected one is noticed. The first
// look after signing in only remembers the list: what was there before is
// not news. Signed-out computers and this one are never news.
func (a *Auth) NewDevices(ctx context.Context, dir string) ([]Device, error) {
	_, _, user, err := a.session(ctx)
	if err != nil {
		return nil, err
	}
	list, err := a.Devices(ctx)
	if err != nil {
		return nil, err
	}
	var seen seenDevices
	data, err := os.ReadFile(filepath.Join(dir, seenFile)) //nolint:gosec // a fixed file of the data folder
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("sync: read %s: %w", seenFile, err)
	default:
		if json.Unmarshal(data, &seen) != nil {
			seen = seenDevices{} // damaged: start over, as on a first look
		}
	}
	first := seen.Account != user
	if first {
		seen = seenDevices{Account: user}
	}
	var news []Device
	for _, d := range list {
		if slices.Contains(seen.IDs, d.ID) {
			continue
		}
		seen.IDs = append(seen.IDs, d.ID)
		if !first && !d.Current && !d.Revoked {
			news = append(news, d)
		}
	}
	if first || len(news) > 0 || len(seen.IDs) != len(list) {
		if err := writeSeen(dir, seen); err != nil {
			return nil, err
		}
	}
	return news, nil
}

// writeSeen replaces the file, readable by this user only; a crash leaves
// the old file or the new one.
func writeSeen(dir string, s seenDevices) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("sync: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+seenFile+".*.davish-tmp")
	if err != nil {
		return fmt.Errorf("sync: write %s: %w", seenFile, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("sync: write %s: %w", seenFile, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("sync: write %s: %w", seenFile, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, seenFile)); err != nil {
		return fmt.Errorf("sync: write %s: %w", seenFile, err)
	}
	return nil
}
