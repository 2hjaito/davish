package term

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// noShellServer is a server like github.com: it authenticates, then answers a
// shell request with a sentence and no shell.
func noShellServer(t *testing.T) net.Listener {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	host, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	_, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ssh.NewPublicKey(clientPriv.Public())
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) == string(want.Marshal()) {
				return nil, nil
			}
			return nil, io.EOF
		},
	}
	cfg.AddHostKey(host)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conn, chans, reqs, err := ssh.NewServerConn(c, cfg)
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(reqs)
			go func() {
				defer conn.Close() //nolint:errcheck // test server
				for nch := range chans {
					if nch.ChannelType() != "session" {
						_ = nch.Reject(ssh.UnknownChannelType, "no") //nolint:errcheck
						continue
					}
					ch, reqs, err := nch.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer ch.Close() //nolint:errcheck // test server
						for req := range reqs {
							if req.WantReply {
								_ = req.Reply(req.Type == "pty-req", nil) //nolint:errcheck
							}
							if req.Type == "shell" {
								_, _ = ch.Stderr().Write([]byte(
									"Hi tester! You've successfully authenticated, but GitHub does not provide shell access.\n"))
								return
							}
						}
					}()
				}
			}()
		}
	}()
	testClientKey = clientPriv
	return ln
}

var testClientKey ed25519.PrivateKey

// A server that refuses the shell explains why, and that answer must reach the
// dialog instead of a generic "cannot start the shell".
func TestRefusedShellKeepsTheServerWords(t *testing.T) {
	ln := noShellServer(t)
	signer, err := ssh.NewSignerFromKey(testClientKey)
	if err != nil {
		t.Fatal(err)
	}
	client, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{
		User:            "git",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // test server
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close() //nolint:errcheck // test client

	svc := New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, _, err = svc.open("noshell", client, 80, 24, "", true, nil)
	if err == nil {
		t.Fatal("open succeeded on a server with no shell")
	}
	if !strings.Contains(err.Error(), "does not provide shell access") {
		t.Errorf("error %q should carry the server's sentence", err)
	}
}
