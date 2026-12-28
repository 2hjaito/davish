package access

import (
	"context"
	"strconv"
	"time"

	"davish/internal/audit"
)

// Login notices (ADR 0054, step 4): while Davish is connected to a server
// that has a certificate issued in the last day, it reads the server's sshd
// log once a minute and tells the owner of each certificate login it had
// not seen. Agentless: Davish hears of a login only while connected to that
// server, and catches up on the next read after it reconnects. The read is
// sshd's own log, as the Access app's Logins card shows it; it changes
// nothing and stays out of the Command log (audit.Background).

// LoginSeen is a certificate login the owner had not seen yet.
type LoginSeen struct {
	Server     string `json:"server"`
	ServerName string `json:"serverName"`
	Login
	// Member is the name of whom the certificate was issued to, from the
	// issuance log; "" when this device did not issue it.
	Member string `json:"member"`
}

// watchFor is how long after a certificate was issued its server is still
// read: past the longest certificate (8 hours) and a margin.
const watchFor = 24 * time.Hour

// WatchLogins reads the sshd logs every interval until ctx ends. connected
// lists the servers Davish is connected to; ready says no while the app is
// locked; found gets each new login. The first read of a server only notes
// what is there, so starting Davish does not repeat old logins.
func (s *Service) WatchLogins(ctx context.Context, interval time.Duration, connected func() []string, ready func() bool, found func(LoginSeen)) {
	seen := map[string]map[string]bool{}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		if ready() {
			s.checkLogins(ctx, connected(), seen, found)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) checkLogins(ctx context.Context, connected []string, seen map[string]map[string]bool, found func(LoginSeen)) {
	now := s.now()
	watched := map[string]bool{}
	names := map[uint64]string{}
	for _, e := range s.book.Log() {
		if e.Expires.After(now.Add(-watchFor)) {
			watched[e.Server] = true
		}
		names[e.Serial] = e.MemberName
	}
	for _, id := range connected {
		if !watched[id] {
			continue
		}
		// A server where reading the log needs a sudo password Davish does
		// not hold is skipped, not asked: nobody asked for this read.
		logins, err := Logins(audit.Background(ctx), s.root, id)
		if err != nil {
			continue
		}
		first := seen[id] == nil
		if first {
			seen[id] = map[string]bool{}
		}
		name := ""
		if !first {
			if srv, err := s.servers.Server(ctx, id); err == nil {
				name = srv.Name
			}
		}
		// Oldest first, so notices come in the order the logins happened.
		for i := len(logins) - 1; i >= 0; i-- {
			l := logins[i]
			key := l.Time + "|" + strconv.FormatUint(l.Serial, 10) + "|" + l.User
			if seen[id][key] {
				continue
			}
			seen[id][key] = true
			if !first {
				found(LoginSeen{Server: id, ServerName: name, Login: l, Member: names[l.Serial]})
			}
		}
	}
}
