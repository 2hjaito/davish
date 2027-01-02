//go:build integration

package notify_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/notify"
	"davish/internal/store"
	"davish/internal/testsshd"
)

type keyring map[string]string

func (k keyring) Set(s, u, v string) error { k[s+u] = v; return nil }
func (k keyring) Get(s, u string) (string, error) {
	if v, ok := k[s+u]; ok {
		return v, nil
	}
	return "", store.ErrNoSecret
}
func (k keyring) Delete(s, u string) error { delete(k, s+u); return nil }

type discard struct{}

func (discard) Emit(string, any) {}

type env struct {
	m   *conn.Manager
	svc *notify.Service
	id  string
}

func setup(t *testing.T) env {
	t.Helper()
	dir := t.TempDir()
	secrets := store.NewSecrets(keyring{})
	st := store.New(dir, secrets)
	srv, err := st.Save(context.Background(), store.Server{
		Name: "test", Host: testsshd.Host, Port: testsshd.Port, User: testsshd.User,
		Auth: store.AuthKey, KeyPath: testsshd.KeyPath(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hk := filepath.Join(dir, "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize("127.0.0.1:2222")}, testsshd.HostKey(t))
	if err := os.WriteFile(hk, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := conn.NewManager(st, secrets, conn.NewHostKeys(hk), discard{}, quiet, conn.Options{})
	t.Cleanup(m.Close)
	if err := m.Connect(context.Background(), srv.ID); err != nil {
		t.Fatal(err)
	}
	e := env{m: m, svc: notify.New(m, audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))), id: srv.ID}
	clean := "rm -rf ~/.config/davish-notify ~/.local/bin/davish-notify"
	e.run(t, clean)
	t.Cleanup(func() { e.run(t, clean) })
	return e
}

func (e env) run(t *testing.T, cmd string) string {
	t.Helper()
	client, err := e.m.Client(e.id)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	out, err := sess.CombinedOutput(cmd)
	if err != nil {
		t.Fatalf("%s: %v\n%s", cmd, err, out)
	}
	return strings.TrimSpace(string(out))
}

func wantCode(t *testing.T, err error, code apperr.Code) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != code {
		t.Fatalf("err = %v; want %s", err, code)
	}
}

func TestSaveStatusAndModes(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tg := notify.Channel{Name: "tg", Kind: notify.Telegram, Fields: map[string]string{"TOKEN": "123456789:secretSECRET", "CHAT_ID": "42"}}
	if err := e.svc.SaveChannel(ctx, e.id, tg, false); err != nil {
		t.Fatal(err)
	}
	if got := e.run(t, "stat -c '%a' ~/.config/davish-notify ~/.config/davish-notify/channels ~/.config/davish-notify/channels/tg.conf ~/.local/bin/davish-notify"); got != "700\n700\n600\n700" {
		t.Fatalf("modes = %q", got)
	}
	st, err := e.svc.Status(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Installed || !st.Current || len(st.Channels) != 1 || st.Channels[0].Name != "tg" {
		t.Fatalf("status = %+v", st)
	}
	if strings.Contains(st.Channels[0].Fields["TOKEN"], "secretSEC") {
		t.Fatalf("status shows the token: %+v", st.Channels[0])
	}

	// The same name again needs replace, and no part file is left.
	tg.Fields["CHAT_ID"] = "43"
	wantCode(t, e.svc.SaveChannel(ctx, e.id, tg, false), apperr.FSExists)
	if err := e.svc.SaveChannel(ctx, e.id, tg, true); err != nil {
		t.Fatal(err)
	}
	if got := e.run(t, "grep CHAT_ID ~/.config/davish-notify/channels/tg.conf; ls -A ~/.config/davish-notify/channels"); got != "CHAT_ID=43\ntg.conf" {
		t.Fatalf("after replace: %q", got)
	}

	// The script answers with its own error for a channel that is not there.
	if _, err := e.svc.Test(ctx, e.id, "nope", "hi"); err == nil {
		t.Fatal("a missing channel sent")
	}
}

func TestForeignScriptIsKept(t *testing.T) {
	e := setup(t)
	e.run(t, "mkdir -p ~/.local/bin && printf '#!/bin/sh\\necho mine\\n' > ~/.local/bin/davish-notify")
	ch := notify.Channel{Name: "d", Kind: notify.Discord, Fields: map[string]string{"URL": "https://discord.com/api/webhooks/1/x"}}
	wantCode(t, e.svc.SaveChannel(context.Background(), e.id, ch, false), apperr.FSExists)
	if got := e.run(t, "cat ~/.local/bin/davish-notify"); !strings.Contains(got, "echo mine") {
		t.Fatalf("a script Davish did not write was replaced: %q", got)
	}
}

// Removing davish-notify takes only what Davish wrote: a file of another
// name, a link and the folder holding them stay (INCIDENT-296).
func TestUninstallKeepsWhatItDidNotWrite(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	for _, n := range []string{"a", "b"} {
		ch := notify.Channel{Name: n, Kind: notify.Discord, Fields: map[string]string{"URL": "https://discord.com/api/webhooks/1/" + n}}
		if err := e.svc.SaveChannel(ctx, e.id, ch, false); err != nil {
			t.Fatal(err)
		}
	}
	e.run(t, "cd ~/.config/davish-notify/channels && echo keep > notes.txt && echo target > ~/notify-target && ln -s ~/notify-target c.conf")
	t.Cleanup(func() { e.run(t, "rm -f ~/notify-target") })

	plan, err := e.svc.UninstallPlan(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Files) != 3 || len(plan.Kept) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if _, err := e.svc.Uninstall(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	got := e.run(t, "ls -A ~/.config/davish-notify/channels; test -e ~/.local/bin/davish-notify && echo script-left; cat ~/notify-target")
	if got != "c.conf\nnotes.txt\ntarget" {
		t.Fatalf("after uninstall: %q", got)
	}

	// With nothing foreign left, the folders go too.
	e.run(t, "rm ~/.config/davish-notify/channels/notes.txt ~/.config/davish-notify/channels/c.conf")
	if _, err := e.svc.Uninstall(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if got := e.run(t, "test -e ~/.config/davish-notify && echo left || echo gone"); got != "gone" {
		t.Fatalf("config folder: %s", got)
	}
}

func runOn(t *testing.T, m *conn.Manager, id, cmd string) string {
	t.Helper()
	client, err := m.Client(id)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	out, err := sess.CombinedOutput(cmd)
	if err != nil {
		t.Fatalf("%s: %v\n%s", cmd, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Channels set up on one server are copied to another: the script, the
// files with their modes, and a channel of the same name kept unless the
// user agreed to replace it.
func TestCopyChannelsToAnotherServer(t *testing.T) {
	m, a, b := testsshd.ConnectBoth(t)
	svc := notify.New(m, audit.NewRunner(audit.SSHSource(m), audit.New(discard{})))
	ctx := context.Background()
	clean := "rm -rf ~/.config/davish-notify ~/.local/bin/davish-notify"
	for _, id := range []string{a, b} {
		runOn(t, m, id, clean)
		t.Cleanup(func() { runOn(t, m, id, clean) })
	}
	tg := notify.Channel{Name: "tg", Kind: notify.Telegram, Fields: map[string]string{"TOKEN": "123456789:secretA", "CHAT_ID": "42"}}
	dc := notify.Channel{Name: "dc", Kind: notify.Discord, Fields: map[string]string{"URL": "https://discord.com/api/webhooks/1/a"}}
	for _, c := range []notify.Channel{tg, dc} {
		if err := svc.SaveChannel(ctx, a, c, false); err != nil {
			t.Fatal(err)
		}
	}
	// B already has a "dc" of its own.
	own := notify.Channel{Name: "dc", Kind: notify.Discord, Fields: map[string]string{"URL": "https://discord.com/api/webhooks/9/b"}}
	if err := svc.SaveChannel(ctx, b, own, false); err != nil {
		t.Fatal(err)
	}

	res, err := svc.CopyChannels(ctx, a, []string{"tg", "dc"}, []string{a, b}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Error != "" || res[1].Code != string(apperr.FSExists) {
		t.Fatalf("results = %+v", res)
	}
	if got := runOn(t, m, b, "grep TOKEN ~/.config/davish-notify/channels/tg.conf; grep URL ~/.config/davish-notify/channels/dc.conf; stat -c %a ~/.config/davish-notify/channels/tg.conf ~/.local/bin/davish-notify"); got != "TOKEN=123456789:secretA\nURL=https://discord.com/api/webhooks/9/b\n600\n700" {
		t.Fatalf("B after copy: %q", got)
	}

	if _, err := svc.CopyChannels(ctx, a, []string{"dc"}, []string{b}, true); err != nil {
		t.Fatal(err)
	}
	if got := runOn(t, m, b, "grep URL ~/.config/davish-notify/channels/dc.conf"); got != "URL=https://discord.com/api/webhooks/1/a" {
		t.Fatalf("replace did not replace: %q", got)
	}
	if _, err := svc.CopyChannels(ctx, a, []string{"../etc"}, []string{b}, false); err == nil {
		t.Fatal("a path as a channel name was copied")
	}
}
