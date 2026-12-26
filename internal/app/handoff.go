package app

import (
	"context"
	"encoding/base64"

	qrcode "github.com/skip2/go-qrcode"

	"davish/internal/apperr"
	"davish/internal/handoff"
)

// HandoffCode is the QR code (a PNG data URL) that moves the servers with
// these ids to the phone app, their jump servers included. It carries no
// secret (internal/handoff).
func (a *App) HandoffCode(ids []string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	all, err := a.store.Servers(context.Background())
	if err != nil {
		return "", err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var picked = all[:0:0]
	for _, s := range all {
		if want[s.ID] {
			picked = append(picked, s)
		}
	}
	data, err := handoff.Encode(picked, all)
	if err != nil {
		return "", err
	}
	png, err := qrcode.Encode(string(data), qrcode.Medium, 720)
	if err != nil {
		return "", apperr.Wrap(apperr.HandoffTooLarge, "cannot draw the code", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// HandoffImport saves the servers of a code scanned on the phone (its
// bytes in base64) and returns those added; ones already here are skipped.
func (a *App) HandoffImport(data string) ([]ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, apperr.New(apperr.HandoffBad, "not a Davish server list")
	}
	servers, jumps, err := handoff.Decode(raw)
	if err != nil {
		return nil, err
	}
	added, err := handoff.Import(context.Background(), a.store, servers, jumps)
	views := make([]ServerView, 0, len(added))
	for _, s := range added {
		views = append(views, a.view(s))
	}
	return views, err
}
