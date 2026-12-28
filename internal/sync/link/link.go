// Package link links this computer to a davish.app account the first time
// (spec 3.2): it pulls what the account holds, shows what merging would do,
// and, once the person chooses Merge, backs up the local data, merges the
// account's records into it, uploads what only this computer has and marks
// the device linked.
//
// The steps are a saga persisted in link_state.json. Nothing is replayed from
// a stored plan: every run, first or after a crash, pulls again, works the
// plan out again from what is on disk now and does what is still missing, so
// a step that already happened is found done. Only what cannot be worked
// out again is stored: the pairs chosen to join, the preview the person
// confirmed, and a sealed batch that may have reached the server.
//
// Linking never deletes a local server, setting or saved command, and has no
// way to replace this computer's data with the account's. A join of two ids
// of one server copies everything keyed by the old id before it removes it.
package link

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/records"
)

// Remote is the account's records, as api.Client serves them with a token.
type Remote interface {
	Pull(ctx context.Context, cursor string) (api.PullPage, error)
	Push(ctx context.Context, in api.Push) ([]api.PushResult, error)
}

// Linker links one computer to one account. Every field is required but Log,
// Now and crash.
type Linker struct {
	// Dir is the data folder: servers.json, settings.json and the link's
	// own files live there.
	Dir      string
	Store    *store.Store
	Settings *store.Settings
	Secrets  *store.Secrets
	Remote   Remote
	// Codec seals and opens records with the account's keys, which this
	// device holds (S3).
	Codec   *records.Codec
	Account string // the account's user id
	Email   string
	Device  string // this device's id, as the server issued it
	Now     func() time.Time
	Log     *slog.Logger

	// crash stops the saga at a named point, as a crash there would. Tests
	// only.
	crash func(point string) error
}

// Errors of Merge and Resume, besides those of the stores and the network.
var (
	// ErrOtherAccount: this computer last linked with another account. The
	// preview names both; Merge needs otherAccount set to go on.
	ErrOtherAccount = errors.New("link: this computer was linked with another account")
	// ErrUndecided: a pair of the preview has no Join or Keep both answer.
	ErrUndecided = errors.New("link: a pair of servers has no answer")
	// ErrOtherLink: a link with another account did not finish; cancel it
	// first.
	ErrOtherLink = errors.New("link: a link with another account is unfinished")
	// ErrNothingToResume: no link is in progress.
	ErrNothingToResume = errors.New("link: no link to resume")
	// ErrBusy: the account kept changing while uploading. Everything so far
	// is kept; Resume later goes on.
	ErrBusy = errors.New("link: the account kept changing; try again")
)

// Result is what a finished link did.
type Result struct {
	Uploaded int `json:"uploaded"`
	Added    int `json:"added"`
	Updated  int `json:"updated"`
	Joined   int `json:"joined"`
	// NotJoined lists pairs chosen to join that stayed two servers, because
	// the two hold different saved passwords or the keychain failed.
	NotJoined []Pair `json:"notJoined"`
	// Backup is the stamp of the backup taken before the first write.
	Backup string `json:"backup"`
}

func (l *Linker) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func (l *Linker) log() *slog.Logger {
	if l.Log != nil {
		return l.Log
	}
	return slog.New(slog.DiscardHandler)
}

func (l *Linker) at(point string) error {
	if l.crash != nil {
		return l.crash(point)
	}
	return nil
}

// Preview pulls the account and works out what Merge would do. It writes
// nothing.
func (l *Linker) Preview(ctx context.Context) (Preview, error) {
	st, err := ReadState(l.Dir)
	if err != nil {
		return Preview{}, err
	}
	if st.InProgress() && st.Account != l.Account {
		return Preview{}, ErrOtherLink
	}
	var joins map[string]string
	if st.InProgress() {
		joins = st.Joins
	}
	view, err := l.pull(ctx)
	if err != nil {
		return Preview{}, err
	}
	p, err := l.planFrom(ctx, view, joins, false)
	if err != nil {
		return Preview{}, err
	}
	return p.Preview, nil
}

// Merge links this computer: the person saw the preview with this
// fingerprint, answered every pair (Here.LocalID → true to join, false to
// keep both) and, when the preview named a previous account, confirmed it.
func (l *Linker) Merge(ctx context.Context, fingerprint string, joinPairs map[string]bool, otherAccount bool) (Result, error) {
	st, err := ReadState(l.Dir)
	if err != nil {
		return Result{}, err
	}
	if st.InProgress() && st.Account != l.Account {
		return Result{}, ErrOtherLink
	}
	if st.Step == StepWriting || st.Step == StepPushing {
		// The person already confirmed and the merge is half done.
		return l.run(ctx, &st)
	}
	view, err := l.pull(ctx)
	if err != nil {
		return Result{}, err
	}
	p, err := l.planFrom(ctx, view, nil, false)
	if err != nil {
		return Result{}, err
	}
	if p.Fingerprint != fingerprint {
		return Result{}, ErrChanged
	}
	if p.PreviousAccount != "" && !otherAccount {
		return Result{}, ErrOtherAccount
	}
	joins := map[string]string{}
	for _, pr := range p.Pairs {
		join, ok := joinPairs[pr.Here.LocalID]
		if !ok {
			return Result{}, ErrUndecided
		}
		if join {
			joins[pr.Here.LocalID] = pr.Account.LocalID
		}
	}
	st = State{
		Step: StepConfirmed, Account: l.Account, Email: l.Email,
		Fingerprint: fingerprint, Joins: joins,
		LastAccount: st.LastAccount, LastEmail: st.LastEmail,
	}
	if err := writeState(l.Dir, st); err != nil {
		return Result{}, err
	}
	if err := l.at("confirmed"); err != nil {
		return Result{}, err
	}
	return l.run(ctx, &st)
}

// Resume goes on with a link a crash or a failure stopped.
func (l *Linker) Resume(ctx context.Context) (Result, error) {
	st, err := ReadState(l.Dir)
	if err != nil {
		return Result{}, err
	}
	if !st.InProgress() {
		return Result{}, ErrNothingToResume
	}
	if st.Account != l.Account {
		return Result{}, ErrOtherLink
	}
	return l.run(ctx, &st)
}

// Cancel stops a link in progress. It deletes nothing: what was merged here
// stays as local data, the backup stays for Restore, and what was uploaded
// stays in the account.
func Cancel(dir string) error {
	st, err := ReadState(dir)
	if err != nil {
		return err
	}
	if !st.InProgress() {
		return nil
	}
	return writeState(dir, State{LastAccount: st.LastAccount, LastEmail: st.LastEmail})
}

// run carries a confirmed link to its end from whatever step it reached.
func (l *Linker) run(ctx context.Context, st *State) (Result, error) {
	res := Result{Backup: st.Backup, NotJoined: []Pair{}}
	if st.Pending != nil {
		// A batch that may have reached the server goes again, unchanged,
		// before anything is worked out: its op_id answers as the first
		// time, and the pull below sees it.
		sent, _, err := l.send(ctx, st)
		if err != nil {
			return res, err
		}
		res.Uploaded += len(sent)
	}
	const attempts = 3
	for range attempts {
		view, err := l.pull(ctx)
		if err != nil {
			return res, err
		}
		p, err := l.planFrom(ctx, view, st.Joins, true)
		if err != nil {
			return res, err
		}
		if st.Step == StepConfirmed || st.Step == StepBackedUp {
			// Nothing is written yet: the outcome must still be the one
			// the person saw, worked out as the preview was.
			seen, err := l.planFrom(ctx, view, nil, false)
			if err != nil {
				return res, err
			}
			if seen.Fingerprint != st.Fingerprint {
				*st = State{LastAccount: st.LastAccount, LastEmail: st.LastEmail}
				if err := writeState(l.Dir, *st); err != nil {
					return res, err
				}
				return res, ErrChanged
			}
		}
		if st.Step == StepConfirmed {
			stamp, err := backup(l.Dir, l.now(), *st)
			if err != nil {
				return res, err
			}
			st.Backup, st.Step = stamp, StepBackedUp
			res.Backup = stamp
			if err := writeState(l.Dir, *st); err != nil {
				return res, err
			}
			if err := l.at("backed_up"); err != nil {
				return res, err
			}
		}
		if st.Step == StepBackedUp {
			st.Step = StepWriting
			if err := writeState(l.Dir, *st); err != nil {
				return res, err
			}
		}
		if p, err = l.write(ctx, st, view, p, &res); err != nil {
			return res, err
		}
		if st.Step == StepWriting {
			st.Step = StepPushing
			if err := writeState(l.Dir, *st); err != nil {
				return res, err
			}
			if err := l.at("written"); err != nil {
				return res, err
			}
		}
		versions, conflict, err := l.push(ctx, st, p, &res)
		if err != nil {
			return res, err
		}
		if conflict {
			continue
		}
		for id, v := range versions {
			p.versions[id] = v
		}
		if err := writeJSON(l.Dir, syncStateFile, SyncState{Account: l.Account, Cursor: p.cursor, Versions: p.versions}); err != nil {
			return res, err
		}
		if err := l.at("pushed"); err != nil {
			return res, err
		}
		*st = State{Step: StepLinked, Account: l.Account, Email: l.Email, Backup: st.Backup, LastAccount: l.Account, LastEmail: l.Email}
		if err := writeState(l.Dir, *st); err != nil {
			return res, err
		}
		return res, nil
	}
	return res, ErrBusy
}

// view is the account as one full pull found it.
type view struct {
	remote     []remote
	cursor     string
	unreadable int
}

// pull reads every record of the account and opens the ones it can.
func (l *Linker) pull(ctx context.Context) (view, error) {
	var v view
	cursor := ""
	var pages api.Pages
	for {
		if err := pages.Next(cursor); err != nil {
			return view{}, err
		}
		page, err := l.Remote.Pull(ctx, cursor)
		if err != nil {
			return view{}, err
		}
		for _, r := range page.Records {
			o, err := l.Codec.Open(r)
			if err != nil {
				// A record this device cannot use stays in the account
				// as it is; nothing here depends on it.
				l.log().Warn("sync record skipped", "op", "link", "id", r.ID, "err", err)
				v.unreadable++
				continue
			}
			if o.Type == records.TypeActivity {
				continue // the engine's; there is nothing to merge
			}
			v.remote = append(v.remote, remoteOf(o))
		}
		cursor = page.Cursor
		if !page.More {
			v.cursor = cursor
			return v, nil
		}
	}
}

func remoteOf(o records.Opened) remote {
	e := Entry{Type: o.Type, LocalID: o.LocalID}
	switch o.Type {
	case records.TypeServer:
		e.Name, e.Host = o.Server.Name, o.Server.Host
	case records.TypeSetting:
		e.Name = o.LocalID
	case records.TypeSnippet:
		e.Name = o.Snippet.Name
	}
	return remote{id: o.ID, version: o.Version, opened: o, deleted: o.Deleted, entry: e}
}

// planFrom works the plan out from the account as pulled and this
// computer's data as it is on disk now. With resolve, the pairs not chosen
// to join are two servers, as Keep both says: the local one is uploaded and
// the account's added. The fingerprint is always that of the preview.
func (l *Linker) planFrom(ctx context.Context, v view, joins map[string]string, resolve bool) (plan, error) {
	servers, err := l.Store.Servers(ctx)
	if err != nil {
		return plan{}, err
	}
	all, err := l.Settings.All()
	if err != nil {
		return plan{}, err
	}
	p := newPlan(inputs{
		servers: servers, settings: all, remote: v.remote, cursor: v.cursor,
		codec: l.Codec, device: l.Device, joins: joins,
	})
	p.Account, p.Email, p.Unreadable = l.Account, l.Email, v.unreadable
	st, err := ReadState(l.Dir)
	if err != nil {
		return plan{}, err
	}
	if st.LastAccount != "" && st.LastAccount != l.Account {
		p.PreviousAccount, p.PreviousEmail = st.LastAccount, st.LastEmail
	}
	p.Fingerprint = p.fingerprint()
	if resolve {
		for _, pr := range p.Pairs {
			id := l.Codec.ID(pr.Here.Type, pr.Here.LocalID)
			p.Upload = append(p.Upload, pr.Here)
			p.upload[id] = 0
			p.Add = append(p.Add, pr.Account)
		}
		p.Pairs = nil
		sortEntries(p.Upload)
		sortEntries(p.Add)
	}
	return p, nil
}

// newOpID is a random RFC 9562 version 4 UUID.
func newOpID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32], nil
}
