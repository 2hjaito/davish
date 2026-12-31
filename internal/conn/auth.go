package conn

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"davish/internal/apperr"
	"davish/internal/keyfile"
	"davish/internal/store"
)

// authMethods builds the ssh auth for srv. The returned cleanup releases the
// agent connection once the handshake is over. Errors never include the key
// path or a secret.
func (m *Manager) authMethods(srv store.Server, w *signWatch) ([]ssh.AuthMethod, func(), error) {
	noop := func() {}
	switch srv.Auth {
	case store.AuthAgent:
		// "Automatic", like the ssh command: agent keys first, then the
		// default key files in ~/.ssh. Most users never load the agent.
		signers, release, _ := m.agentSigners(w)
		signers = appendUniqueSigners(signers, m.defaultKeySigners(srv))
		if len(signers) == 0 {
			// No key to offer, but the handshake still tries "none" first:
			// Tailscale SSH and similar servers let a client in on who it is
			// on the network, with no key or password (#432). A server that
			// refuses gets the same "no keys" error as before.
			release()
			w.noKeys = true
			return nil, noop, nil
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signers...)}, release, nil

	case store.AuthKey:
		signer, err := m.loadKey(srv)
		if err == nil {
			return []ssh.AuthMethod{ssh.PublicKeys(signer)}, noop, nil
		}
		// Like OpenSSH's `ssh -i`: if the file needs a passphrase or is a .pub
		// file (for example an imported IdentityFile or a key held only by an
		// agent), use the matching key from the SSH agent when loaded.
		var ae *apperr.Error
		if errors.As(err, &ae) && (ae.Code == apperr.ConnSecretMissing || ae.Code == apperr.ConnPassphraseWrong || ae.Code == apperr.ConnKeyUnreadable) {
			agentSigner, release, ok, down := m.agentSignerForKey(srv.KeyPath, w)
			if ok {
				return []ssh.AuthMethod{ssh.PublicKeys(agentSigner)}, release, nil
			}
			if down {
				// The key needs a passphrase and the agent that holds it did
				// not answer: a retry can work, and telling the person no
				// passphrase is saved sends them to look for one they have.
				return nil, noop, apperr.New(apperr.ConnAgentUnavailable, "the SSH agent did not answer, and this key needs a passphrase")
			}
		}
		return nil, noop, err

	case store.AuthAccess:
		// A Davish Access certificate (ADR 0051): an expired one fails here,
		// before any network traffic.
		if m.opts.AccessSigner == nil {
			return nil, noop, apperr.New(apperr.PlatformUnsupported, "access logins are not available here")
		}
		signer, err := m.opts.AccessSigner(m.secrets, srv.ID, time.Now())
		if err != nil {
			return nil, noop, err
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, noop, nil

	case store.AuthPassword:
		pw, err := m.secrets.Get(srv.ID, store.SecretPassword)
		if errors.Is(err, store.ErrNoSecret) {
			return nil, noop, apperr.New(apperr.ConnSecretMissing, "no password saved")
		}
		if err != nil {
			return nil, noop, err
		}
		// Many servers only offer keyboard-interactive for passwords.
		// The password answers the password questions; a one-time code
		// after it is the person's to type (ADR 0059).
		answer := func(name, instruction string, questions []string, echos []bool) ([]string, error) {
			if len(questions) == 0 {
				w.showInstruction(name, instruction)
				return []string{}, nil
			}
			return w.answerRound(name, instruction, questions, echos, pw)
		}
		return []ssh.AuthMethod{ssh.Password(pw), ssh.KeyboardInteractive(answer)}, noop, nil
	}
	return nil, noop, apperr.New(apperr.InvalidInput, "unknown auth method")
}

// errUnanswered ends a login whose server asks a keyboard-interactive
// question nobody can answer here (no one to ask, or more questions than
// a round may hold). No empty answer is sent: a server counts that as a failed try, and fail2ban too.
// The words keep it an authentication failure for handshakeError.
var errUnanswered = errors.New("unable to authenticate: the server asks a question Davish cannot answer")

// keyboardInteractive is the keyboard-interactive login (RFC 4256) of a
// server with no saved password. A round with no question only says
// something, usually a sign-in link (OIDC or SAML on servers such as
// Bifröst, #781): it is shown and answered at once with no answers, and the
// server goes on when the person has signed in. Several rounds may follow.
// A round with questions (a one-time code, a password nobody saved) goes to
// the person (ADR 0059).
func keyboardInteractive(w *signWatch) ssh.AuthMethod {
	return ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
		if len(questions) == 0 {
			w.showInstruction(name, instruction)
			return []string{}, nil
		}
		return w.answerRound(name, instruction, questions, echos, "")
	})
}

// agentDial connects to the user's SSH agent; tests replace it.
var agentDial = dialAgent

// The Windows OpenSSH agent serves one client at a time: its pipe answers
// "All pipe instances are busy." to everyone else, and Connect all asks four
// times at once. A busy pipe is worth waiting for — it is a queue, not a
// failure — so the dial is retried until a short deadline (#666).
var (
	agentBusyWait  = 5 * time.Second
	agentBusyPause = 40 * time.Millisecond
)

// agentDialWaited opens the agent, waiting out a busy pipe.
func agentDialWaited() (io.ReadWriteCloser, error) {
	deadline := time.Now().Add(agentBusyWait)
	for {
		c, err := agentDial()
		if err == nil || !pipeBusy(err) || time.Now().After(deadline) {
			return c, err
		}
		time.Sleep(agentBusyPause)
	}
}

// agentTimeout bounds asking the agent for its keys. An agent that never
// answers (a pipe nobody serves, an agent waiting on a locked vault) must
// not leave the connection stuck before it even dials (#168).
var agentTimeout = 5 * time.Second

// agentWaitOverride returns DAVISH_AGENT_WAIT when set to a valid number of
// seconds (1 to 300).
func agentWaitOverride() (time.Duration, bool) {
	if n, err := strconv.Atoi(os.Getenv("DAVISH_AGENT_WAIT")); err == nil && n >= 1 && n <= 300 {
		return time.Duration(n) * time.Second, true
	}
	return 0, false
}

// agentWait is how long to wait for the agent: agentTimeout, or DAVISH_AGENT_WAIT
// seconds (1 to 300) when that is set. An agent that waits for the person to
// unlock a vault or confirm a key, such as Bitwarden's, may need longer than
// agentTimeout, and the person can raise it without a new build (#168).
func agentWait() time.Duration {
	if d, ok := agentWaitOverride(); ok {
		return d
	}
	return agentTimeout
}

// agentEmptyRetry is how long to wait before asking an agent that listed no
// keys once more. 1Password on Windows lists none the first time it is asked
// while its vault is locked, and its keys a second later (#332).
var agentEmptyRetry = time.Second

// agentDownRetry is how long to wait before asking an agent that did not
// answer at all once more, when a key needs a passphrase it holds.
var agentDownRetry = 300 * time.Millisecond

// agentSigners returns the keys loaded in the SSH agent, if one is running
// and answers in time.
func (m *Manager) agentSigners(w *signWatch) ([]ssh.Signer, func(), bool) {
	signers, release, empty, down := m.agentSignersOnce(w)
	if !empty {
		return signers, release, down
	}
	time.Sleep(agentEmptyRetry)
	signers, release, _, down = m.agentSignersOnce(w)
	return signers, release, down
}

// agentSignersOnce asks the agent once; empty is true when it answered with
// no keys, and down is true when it did not answer at all — a pipe that could
// not be opened, a listing that failed, a silence that outlasted the wait. The
// difference matters: "this key needs a passphrase, and there is none" is a
// fact about the key, while "the agent did not answer" is a fact about the
// moment, and saying the first when the second is true sends people looking
// for a password they already have (#666).
func (m *Manager) agentSignersOnce(w *signWatch) (signers []ssh.Signer, release func(), empty, down bool) {
	c, err := agentDialWaited()
	if err != nil {
		// Without this line a pipe that cannot be opened (no right to it, nobody
		// listening) looks like no agent at all, and the log of a person whose
		// agent does not work says nothing (#168).
		if m.log != nil {
			m.log.Info("ssh agent not reachable", "err", err)
		}
		return nil, func() {}, false, true
	}
	// Closing may block while a read is pending on a Windows pipe, so it
	// never runs on the caller's goroutine.
	release = func() { go c.Close() } //nolint:errcheck // best effort
	type listed struct {
		signers []ssh.Signer
		err     error
	}
	done := make(chan listed, 1)
	start := time.Now()
	go func() {
		s, err := agent.NewClient(c).Signers()
		done <- listed{s, err}
	}()
	wait := agentWait()
	select {
	case l := <-done:
		if m.log != nil && l.err == nil {
			// How long the agent took says whether waiting longer would help (#168).
			m.log.Info("ssh agent answered", "keys", len(l.signers), "took", time.Since(start).Round(time.Millisecond).String())
		}
		if l.err != nil {
			if m.log != nil {
				m.log.Warn("ssh agent did not list its keys", "err", l.err)
			}
			return nil, release, false, true
		}
		if len(l.signers) == 0 {
			if m.log != nil {
				// Some agents (authentik) list nothing until the client sends
				// session-bind@openssh.com, which x/crypto/ssh cannot do (#240).
				m.log.Info("ssh agent is running but lists no keys")
			}
			release()
			return nil, func() {}, true, false
		}
		return m.logSigning(l.signers, w), release, false, false
	case <-time.After(wait):
		if m.log != nil {
			m.log.Warn("ssh agent did not answer in time; trying key files", "waited", wait.String())
		}
		release()
		return nil, func() {}, false, true
	}
}

// logSigning wraps the agent's keys so that signing is logged and the
// handshake's clock knows when the agent is signing. A signer that is not an
// ssh.AlgorithmSigner is left as it is: wrapping it would change which
// signature algorithm is used.
func (m *Manager) logSigning(signers []ssh.Signer, w *signWatch) []ssh.Signer {
	out := make([]ssh.Signer, len(signers))
	for i, s := range signers {
		if as, ok := s.(ssh.AlgorithmSigner); ok {
			out[i] = loggedSigner{AlgorithmSigner: as, log: m.log, watch: w}
		} else {
			out[i] = s
		}
	}
	return out
}

// defaultKeyFiles are tried in the same order as OpenSSH.
var defaultKeyFiles = []string{"id_ed25519", "id_ecdsa", "id_rsa"}

// defaultKeySigners loads the default keys in ~/.ssh. An encrypted key is
// used only when its passphrase is saved for this server; others are skipped.
func (m *Manager) defaultKeySigners(srv store.Server) []ssh.Signer {
	var signers []ssh.Signer
	for _, name := range defaultKeyFiles {
		s := srv
		s.KeyPath = filepath.Join("~", ".ssh", name)
		signer, err := m.loadKey(s)
		if err == nil {
			signers = append(signers, signer)
		}
	}
	return signers
}

// maxKeyFile is the largest key file Davish reads, private or public.
const maxKeyFile = 1 << 20

// checkKeyFile refuses a key path Davish must not open: one off this
// computer, anything but a plain file, or a file too large to be a key.
// Every look at a key path the user gave goes through it, the agent
// fallback's look for a public key too.
func checkKeyFile(p string) error {
	if !keyfile.IsLocalPath(p) {
		// Opening it makes Windows send the login hash to that machine.
		return apperr.New(apperr.ConnKeyUnreadable, "the key path is on the network; copy the key to this computer and choose that file")
	}
	fi, err := os.Stat(p)
	switch {
	case err != nil:
		return apperr.Wrap(apperr.ConnKeyUnreadable, "cannot read the private key", err)
	case fi.IsDir():
		// Reading a folder fails with "Incorrect function" on Windows,
		// which tells the user nothing (#168).
		return apperr.New(apperr.ConnKeyUnreadable, "the key path is a folder; choose the private key file in it, such as id_ed25519")
	case !fi.Mode().IsRegular():
		// A device or pipe would block the read for ever.
		return apperr.New(apperr.ConnKeyUnreadable, "the key path is not a regular file")
	case fi.Size() > maxKeyFile:
		return apperr.New(apperr.ConnKeyUnreadable, "the key file is too large to be a private key")
	}
	return nil
}

// readKeyFile reads p after checkKeyFile, and never more than maxKeyFile:
// a file swapped after the check cannot fill memory.
func readKeyFile(p string) ([]byte, error) {
	if err := checkKeyFile(p); err != nil {
		return nil, err
	}
	f, err := os.Open(p) //nolint:gosec // the key file the user chose, checked above
	if err != nil {
		return nil, apperr.Wrap(apperr.ConnKeyUnreadable, "cannot read the private key", err)
	}
	defer f.Close() //nolint:errcheck // read only
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFile+1))
	if err != nil {
		return nil, apperr.Wrap(apperr.ConnKeyUnreadable, "cannot read the private key", err)
	}
	if len(data) > maxKeyFile {
		return nil, apperr.New(apperr.ConnKeyUnreadable, "the key file is too large to be a private key")
	}
	return data, nil
}

func (m *Manager) loadKey(srv store.Server) (ssh.Signer, error) {
	data, err := readKeyFile(expandHome(srv.KeyPath))
	if err != nil {
		return nil, err
	}
	signer, err := keyfile.Parse(data, nil)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		pass, perr := m.secrets.Get(srv.ID, store.SecretPassphrase)
		if errors.Is(perr, store.ErrNoSecret) {
			return nil, apperr.New(apperr.ConnSecretMissing, "the key needs a passphrase")
		}
		if perr != nil {
			return nil, perr
		}
		signer, err = keyfile.Parse(data, []byte(pass))
	}
	if errors.Is(err, keyfile.ErrPPK) {
		return nil, apperr.New(apperr.ConnKeyPPK, "this PuTTY .ppk key is a kind Davish cannot read; in PuTTYgen use Conversions > Export OpenSSH key and choose that file")
	}
	if errors.Is(err, keyfile.ErrWrongPassphrase) {
		return nil, apperr.Wrap(apperr.ConnPassphraseWrong, "the saved passphrase does not open the key", err)
	}
	if err != nil {
		return nil, apperr.Wrap(apperr.ConnKeyUnreadable, "cannot parse the private key", err)
	}
	return signer, nil
}

// expandHome turns a leading ~ into the user's home directory.
func expandHome(path string) string {
	// "~\" on Windows too: filepath.Join("~", ".ssh", …) writes it, and
	// so do Windows users (#168).
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~"))
}

// appendUniqueSigners appends extra signers whose public key is not already
// present in base, so a key loaded in the agent and also in ~/.ssh is not
// offered twice against sshd's MaxAuthTries.
func appendUniqueSigners(base, extra []ssh.Signer) []ssh.Signer {
	if len(extra) == 0 {
		return base
	}
	seen := make(map[string]struct{}, len(base))
	for _, s := range base {
		seen[string(s.PublicKey().Marshal())] = struct{}{}
	}
	for _, s := range extra {
		k := string(s.PublicKey().Marshal())
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		base = append(base, s)
	}
	return base
}

// agentSignerForKey looks up keyPath's public key in the SSH agent. It checks
// keyPath itself (when pointing at a .pub file) or keyPath+".pub", matching
// OpenSSH's IdentityFile behavior.
func (m *Manager) agentSignerForKey(keyPath string, w *signWatch) (signer ssh.Signer, release func(), ok, down bool) {
	pub := readPublicKey(expandHome(keyPath))
	if pub == nil {
		return nil, nil, false, false
	}
	want := pub.Marshal()
	signers, release, down := m.agentSigners(w)
	for _, s := range signers {
		if bytes.Equal(s.PublicKey().Marshal(), want) {
			return s, release, true, false
		}
	}
	release()
	if down {
		// Four attempts at once can crowd an agent out of the pipe it answers
		// on, and the same server connects on the next press. One more ask,
		// here and not in agentSigners, so that a machine without an agent
		// costs nothing.
		time.Sleep(agentDownRetry)
		signers, release, down = m.agentSigners(w)
		for _, s := range signers {
			if bytes.Equal(s.PublicKey().Marshal(), want) {
				return s, release, true, false
			}
		}
		release()
	}
	return nil, nil, false, down
}

// readPublicKey extracts the SSH public key for path: from path itself (as an
// authorized public key or an encrypted OpenSSH private key's unencrypted
// header), or from path+".pub". Returns nil if none yields a public key.
func readPublicKey(path string) ssh.PublicKey {
	for _, candidate := range []string{path, path + ".pub"} {
		data, err := readKeyFile(candidate)
		if err != nil {
			continue
		}
		if pub, _, _, _, err := ssh.ParseAuthorizedKey(data); err == nil {
			return pub
		}
		if candidate == path {
			_, perr := keyfile.Parse(data, nil)
			var missing *ssh.PassphraseMissingError
			if errors.As(perr, &missing) && missing.PublicKey != nil {
				return missing.PublicKey
			}
		}
	}
	return nil
}

// LoginKeys are the SHA256 fingerprints of every public key Davish may log
// in to the server with: the agent's, the default files and the chosen
// key. Removing one of them from the server's authorized_keys may lock
// Davish out, so the UI warns about those. Password logins have none.
func (m *Manager) LoginKeys(ctx context.Context, id string) ([]string, error) {
	srv, err := m.servers.Server(ctx, id)
	if err != nil {
		return nil, err
	}
	var pubs []ssh.PublicKey
	switch srv.Auth {
	case store.AuthAgent:
		agentSigners, release, _ := m.agentSigners(nil)
		defer release()
		for _, s := range appendUniqueSigners(agentSigners, m.defaultKeySigners(srv)) {
			pubs = append(pubs, s.PublicKey())
		}
	case store.AuthKey:
		if s, err := m.loadKey(srv); err == nil {
			pubs = append(pubs, s.PublicKey())
		} else if pub := readPublicKey(expandHome(srv.KeyPath)); pub != nil {
			pubs = append(pubs, pub)
		}
	}
	fps := make([]string, 0, len(pubs))
	for _, p := range pubs {
		fps = append(fps, ssh.FingerprintSHA256(p))
	}
	return fps, nil
}
