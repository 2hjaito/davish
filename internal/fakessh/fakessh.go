// Package fakessh runs an SSH server inside a unit test. It lets anyone in
// and hands every request on a session to the test, which answers it, so a
// test can show how Davish treats a server that refuses SFTP, lacks a
// program or ends a command in some way. Only tests import it.
package fakessh

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"net"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Handler answers one request on a session channel, such as "exec" or
// "subsystem". It must reply when req.WantReply is set.
type Handler func(ch ssh.Channel, req *ssh.Request)

// Server is a running fake server.
type Server struct {
	// Addr is its host:port on 127.0.0.1.
	Addr string
	// HostKey is the key it proves itself with.
	HostKey ssh.PublicKey
}

// Start runs a server until the test ends.
func Start(t testing.TB, h Handler) *Server {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() }) //nolint:errcheck,gosec // test cleanup
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(c, cfg, h)
		}
	}()
	return &Server{Addr: ln.Addr().String(), HostKey: signer.PublicKey()}
}

func serve(c net.Conn, cfg *ssh.ServerConfig, h Handler) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			nc.Reject(ssh.UnknownChannelType, "only sessions") //nolint:errcheck,gosec // the client sees the refusal
			continue
		}
		ch, creqs, err := nc.Accept()
		if err != nil {
			continue
		}
		go func() {
			for req := range creqs {
				h(ch, req)
			}
		}()
	}
}

// Dial connects to the server; the client is closed when the test ends.
func (s *Server) Dial(t testing.TB) *ssh.Client {
	t.Helper()
	client, err := ssh.Dial("tcp", s.Addr, &ssh.ClientConfig{
		User:            "tester",
		HostKeyCallback: ssh.FixedHostKey(s.HostKey),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() }) //nolint:errcheck,gosec // test cleanup
	return client
}

// Command is the command line of an "exec" request.
func Command(req *ssh.Request) string {
	var p struct{ Command string }
	if ssh.Unmarshal(req.Payload, &p) != nil {
		return ""
	}
	return p.Command
}

// Exit ends a session the way a finished command does: its exit status,
// then the end of the channel.
func Exit(ch ssh.Channel, status int) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(status)) //nolint:gosec // exit statuses are 0..255
	ch.SendRequest("exit-status", false, b[:])       //nolint:errcheck,gosec // the client may be gone
	ch.Close()                                       //nolint:errcheck,gosec // same
}
