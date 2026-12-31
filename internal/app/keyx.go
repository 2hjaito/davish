package app

import (
	"encoding/base64"
	goruntime "runtime"
	"strings"

	"github.com/skip2/go-qrcode"

	"davish/internal/apperr"
	"davish/internal/keyx"
	"davish/internal/sshkeys"
	davsync "davish/internal/sync"
	"davish/internal/sync/api"
)

// The key handoff (ADR 0053): a key picked on the computer goes to the phone
// that scans its code, once the person types the phone's digits here. The
// logic is in internal/keyx; these bindings only call it.

func (a *App) keyxService() (*keyx.Service, error) {
	a.keyxOnce.Do(func() {
		base, err := davsync.URL()
		if err != nil {
			return
		}
		c, err := api.New(base, api.Options{UserAgent: "Davish/" + a.version + " (" + goruntime.GOOS + ")"})
		if err != nil {
			return
		}
		a.keyx = keyx.NewService(c, deviceName(a.device), sshkeys.LocalDir, func(name string, e keyx.Event) {
			emitter{a}.Emit(name, e)
		})
	})
	if a.keyx == nil {
		return nil, apperr.New(apperr.KeyxRelayFailed, "the davish.app address is not usable")
	}
	return a.keyx, nil
}

// KeyxOffer starts sending the key name in ~/.ssh and returns its code.
func (a *App) KeyxOffer(name string) (keyx.Started, error) {
	if err := a.lock.Check(); err != nil {
		return keyx.Started{}, err
	}
	s, err := a.keyxService()
	if err != nil {
		return keyx.Started{}, err
	}
	return s.Offer(a.ctx, name)
}

// KeyxConfirm takes the phone's digits typed on the computer; it returns the
// tries left when they are wrong.
func (a *App) KeyxConfirm(id, digits string) (int, error) {
	if err := a.lock.Check(); err != nil {
		return 0, err
	}
	s, err := a.keyxService()
	if err != nil {
		return 0, err
	}
	return s.Confirm(a.ctx, id, digits)
}

// KeyxReceive claims a scanned key code on the phone and returns the digits
// to show.
func (a *App) KeyxReceive(code string) (keyx.Receiving, error) {
	if err := a.lock.Check(); err != nil {
		return keyx.Receiving{}, err
	}
	s, err := a.keyxService()
	if err != nil {
		return keyx.Receiving{}, err
	}
	return s.Receive(a.ctx, code)
}

// KeyxAwait starts receiving a key on this device (ADR 0058) and returns
// the code to show; the device that scans it sends.
func (a *App) KeyxAwait() (keyx.Started, error) {
	if err := a.lock.Check(); err != nil {
		return keyx.Started{}, err
	}
	s, err := a.keyxService()
	if err != nil {
		return keyx.Started{}, err
	}
	return s.Await(a.ctx)
}

// KeyxSendTo claims a scanned code that waits for a key, to send the key
// name in ~/.ssh once the other device's digits are typed here.
func (a *App) KeyxSendTo(code, name string) (keyx.Uploading, error) {
	if err := a.lock.Check(); err != nil {
		return keyx.Uploading{}, err
	}
	s, err := a.keyxService()
	if err != nil {
		return keyx.Uploading{}, err
	}
	return s.SendTo(a.ctx, code, name)
}

// KeyxSendConfirm takes the other device's digits typed here; it returns
// the tries left when they are wrong.
func (a *App) KeyxSendConfirm(id, digits string) (int, error) {
	if err := a.lock.Check(); err != nil {
		return 0, err
	}
	s, err := a.keyxService()
	if err != nil {
		return 0, err
	}
	return s.SendConfirm(a.ctx, id, digits)
}

// KeyxCancel ends a transfer on this side.
func (a *App) KeyxCancel(id string) {
	if a.keyx != nil {
		a.keyx.Cancel(id)
	}
}

// KeyxQR draws a key transfer code as a PNG data URL. The code holds no key.
func (a *App) KeyxQR(code string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	if (!strings.HasPrefix(code, "davish-key1:") && !strings.HasPrefix(code, "davish-keyr1:")) || len(code) > 1024 {
		return "", apperr.New(apperr.InvalidInput, "not a key transfer code")
	}
	png, err := qrcode.Encode(code, qrcode.Medium, 640)
	if err != nil {
		return "", apperr.Wrap(apperr.HandoffTooLarge, "cannot draw the code", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}
