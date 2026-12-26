package app

import (
	"context"
	goruntime "runtime"

	"davish/internal/apperr"
	"davish/internal/wol"
)

// WakeAvailable tells whether this device can send Wake-on-LAN: iOS lets
// an app broadcast only with an entitlement Apple grants on request.
func (a *App) WakeAvailable() bool {
	return goruntime.GOOS != "ios"
}

// ServerWake sends a Wake-on-LAN packet for the server from this device,
// to the MAC address read when it last connected, and returns that MAC.
// It reaches the server only on the same network segment.
func (a *App) ServerWake(id string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	if !a.WakeAvailable() {
		return "", apperr.New(apperr.InvalidInput, "this device cannot send Wake-on-LAN")
	}
	srv, err := a.store.Server(context.Background(), id)
	if err != nil {
		return "", err
	}
	if srv.MAC == "" {
		return "", apperr.New(apperr.InvalidInput, "no MAC address known for this server yet")
	}
	return srv.MAC, wol.Send(srv.MAC, "")
}
