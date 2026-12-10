package link

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"davish/internal/sync/api"
)

// Files in the data folder, beside servers.json and settings.json.
const (
	linkStateFile = "link_state.json"
	syncStateFile = "sync_state.json"
)

// Steps of the saga (spec 3.2). The step names the last one that finished.
const (
	// StepConfirmed: the person chose Merge on a preview; nothing written.
	StepConfirmed = "confirmed"
	// StepBackedUp: servers.json and settings.json are copied aside;
	// nothing else written.
	StepBackedUp = "backed_up"
	// StepWriting: local data is being merged with the account's.
	StepWriting = "writing"
	// StepPushing: local data is merged; what only this computer has is
	// being uploaded.
	StepPushing = "pushing"
	// StepLinked: done. The device follows the account from now on.
	StepLinked = "linked"
)

// State is link_state.json: where a link stands, so a crash can be resumed
// or cancelled, and which account this computer last synced with.
type State struct {
	Step string `json:"step,omitempty"`
	// Account and Email name the account a link in progress is for.
	Account string `json:"account,omitempty"`
	Email   string `json:"email,omitempty"`
	// Fingerprint is the preview the person confirmed. Before anything is
	// written, a different outcome goes back to the preview.
	Fingerprint string `json:"fingerprint,omitempty"`
	// Joins maps the local id of a server to the account's id of the same
	// server, for each pair the person chose to join.
	Joins map[string]string `json:"joins,omitempty"`
	// Backup is the stamp of the copies made at step 4.
	Backup string `json:"backup,omitempty"`
	// Pending is a sealed batch sent or about to be sent. A retry sends it
	// again unchanged, so its op_id replays instead of applying twice.
	Pending *Pending `json:"pending,omitempty"`
	// LastAccount and LastEmail are the account this computer last linked
	// with (spec 3.2 "Another account").
	LastAccount string `json:"last_account,omitempty"`
	LastEmail   string `json:"last_email,omitempty"`
}

// Pending is one push batch exactly as it is sent.
type Pending struct {
	OpID    string         `json:"op_id"`
	Epoch   int            `json:"epoch"`
	Records []api.PushItem `json:"records"`
}

// InProgress reports a link that started and did not finish.
func (s State) InProgress() bool { return s.Step != "" && s.Step != StepLinked }

// SyncState is sync_state.json: what the engine (S6) goes on from. Versions
// holds, for every record id this device received from or sent to the
// account, the server's version of it; a tombstone only ever deletes an
// item whose id is here (spec 8.7).
type SyncState struct {
	Account  string           `json:"account"`
	Cursor   string           `json:"cursor"`
	Versions map[string]int64 `json:"versions"`
}

// ReadState reads link_state.json in dir; a missing file is the zero State.
func ReadState(dir string) (State, error) {
	var s State
	err := readJSON(dir, linkStateFile, &s)
	return s, err
}

func writeState(dir string, s State) error { return writeJSON(dir, linkStateFile, s) }

// ReadSyncState reads sync_state.json in dir; a missing file is the zero
// SyncState.
func ReadSyncState(dir string) (SyncState, error) {
	var s SyncState
	err := readJSON(dir, syncStateFile, &s)
	return s, err
}

func readJSON(dir, name string, v any) error {
	data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // a fixed file of the data folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("link: read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("link: %s is damaged: %w", name, err)
	}
	return nil
}

func writeJSON(dir, name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("link: encode %s: %w", name, err)
	}
	return writeFile(dir, name, data)
}

// writeFile replaces dir/name, readable by this user only: a crash leaves
// the old file or the new one, never half of one.
func writeFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("link: create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*.davish-tmp")
	if err != nil {
		return fmt.Errorf("link: write %s: %w", name, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("link: write %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("link: write %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("link: write %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("link: write %s: %w", name, err)
	}
	return nil
}
