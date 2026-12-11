package engine

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/store"
)

func TestShowingWhatWillBeSentSendsAndWritesNothing(t *testing.T) {
	acc, a, _ := twoLinked(t)
	ea := a.engine(nil)
	cycle(t, ea)
	a.save(t, store.Server{Name: "payroll-db", Host: "payroll.internal.example", Port: 2222, User: "finance", Auth: store.AuthPassword})

	stateBefore, _ := os.ReadFile(filepath.Join(a.dir, stateFile))
	hits := acc.srv.Hits()
	out, err := ea.Outbox(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if acc.srv.Hits() != hits {
		t.Fatal("showing the outbox talked to the API")
	}
	stateAfter, _ := os.ReadFile(filepath.Join(a.dir, stateFile))
	if string(stateBefore) != string(stateAfter) {
		t.Fatal("showing the outbox changed sync_state.json")
	}
	if len(out.Pending) != 1 || out.Pending[0].Plain.Name != "payroll-db · payroll.internal.example" {
		t.Fatalf("pending = %+v", out.Pending)
	}
	// Nothing readable in what goes: not in the batch JSON, not inside the
	// ciphertext it carries.
	for _, secret := range []string{"payroll", "finance", "2222"} {
		if strings.Contains(out.Batch, secret) {
			t.Fatalf("the batch shows %q in clear", secret)
		}
	}
	if !strings.Contains(out.Batch, `"ciphertext"`) || !strings.Contains(out.Batch, `"base_version"`) {
		t.Fatalf("the batch is not the push body: %s", out.Batch)
	}
	if strings.HasSuffix(out.Pending[0].Ciphertext, "…") && len(out.Pending[0].Ciphertext) > ciphertextShown+len("…") {
		t.Fatal("the summary keeps more of the ciphertext than it should")
	}
	if _, err := base64.StdEncoding.DecodeString(out.Pending[0].Nonce); err != nil {
		t.Fatal("the nonce is not base64")
	}

	// Once sent, it is the last batch, with the server's version, and
	// nothing waits.
	cycle(t, ea)
	out, err = ea.Outbox(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Pending) != 0 || out.Last == nil || len(out.Last.Records) != 1 || out.Last.Records[0].Version == 0 {
		t.Fatalf("after sending: pending %d, last %+v", len(out.Pending), out.Last)
	}
}
