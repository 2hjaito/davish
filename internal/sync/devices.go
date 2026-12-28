package sync

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Device is one computer signed in to the account, as Settings lists it.
type Device struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	OS         string `json:"os"`
	AppVersion string `json:"appVersion"`
	CreatedAt  string `json:"createdAt"`
	LastSeenAt string `json:"lastSeenAt"`
	Revoked    bool   `json:"revoked"`
	Current    bool   `json:"current"`
	// Servers are the servers the device connected to last, the latest
	// first (Syncer.Devices).
	Servers []DeviceServer `json:"servers,omitempty"`
}

// DeviceServer is a server a device connected to, with the name this
// computer has for it.
type DeviceServer struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Distro string `json:"distro,omitempty"`
	At     string `json:"at"`
}

// ErrRevokeSelf is a revoke of this computer, which leaves by signing out.
var ErrRevokeSelf = errors.New("sync: this computer signs out instead")

// Devices lists the computers of the account (spec 6.2): this one first,
// then the others, the most recently seen first; revoked ones last.
func (a *Auth) Devices(ctx context.Context) ([]Device, error) {
	c, tok, _, err := a.session(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Devices(ctx, tok)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(list))
	for _, d := range list {
		out = append(out, Device{
			ID: d.ID, Name: d.Name, OS: d.OS, AppVersion: d.AppVersion,
			CreatedAt: stamp(d.CreatedAt), LastSeenAt: stamp(d.LastSeenAt),
			Revoked: d.RevokedAt != nil, Current: d.Current,
		})
	}
	rank := func(d Device) int {
		switch {
		case d.Current:
			return 0
		case !d.Revoked:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(x, y Device) int {
		if r := rank(x) - rank(y); r != 0 {
			return r
		}
		switch {
		case x.LastSeenAt > y.LastSeenAt:
			return -1
		case x.LastSeenAt < y.LastSeenAt:
			return 1
		}
		return 0
	})
	return out, nil
}

// Revoke signs another computer out of the account (spec 6.3): its tokens
// stop working at once. It keeps what it already downloaded; only a re-key
// keeps it from reading what is written after (spec 5.4), and Settings
// offers one next.
func (a *Auth) Revoke(ctx context.Context, id string) error {
	c, tok, _, err := a.session(ctx)
	if err != nil {
		return err
	}
	a.mu.Lock()
	self := a.dev.DeviceID
	a.mu.Unlock()
	if id == "" || id == self {
		return ErrRevokeSelf
	}
	if err := c.RevokeDevice(ctx, tok, id); err != nil {
		return err
	}
	a.cfg.Log.Info("sync: revoked a device")
	return nil
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
