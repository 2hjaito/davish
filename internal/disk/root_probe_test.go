package disk

import (
	"context"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
)

type probeRoot struct {
	// answers per line: what Run returns for a given command line.
	answers map[string]audit.Result
	errs    map[string]error
	ran     []string
}

func (f *probeRoot) Run(_ context.Context, _, _, line string, _ []byte) (audit.Result, error) {
	f.ran = append(f.ran, line)
	return f.answers[line], f.errs[line]
}

// A sudo that needs a password must be found with the cheap question, not by
// running the whole-disk scan and throwing it away — that scan is what made
// "measure with sudo" look like it hung (#679).
func TestMeasureAsRootProbesBeforeScanning(t *testing.T) {
	scan := "printf 'as:root\\0'; sh -c 'du …'"

	t.Run("locked sudo never runs the scan", func(t *testing.T) {
		root := &probeRoot{errs: map[string]error{sudoProbe: apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")}}
		s := &Service{root: root}
		_, ok, locked, err := s.measureAsRoot(context.Background(), "srv", scan)
		if err != nil || ok || !locked {
			t.Fatalf("ok=%v locked=%v err=%v; want ok=false locked=true", ok, locked, err)
		}
		if len(root.ran) != 1 || root.ran[0] != sudoProbe {
			t.Fatalf("ran %v; want only the probe", root.ran)
		}
	})

	t.Run("root that answers runs the scan once", func(t *testing.T) {
		root := &probeRoot{answers: map[string]audit.Result{
			sudoProbe: {Stdout: []byte("0\n")},
			scan:      {Stdout: []byte("measured")},
		}}
		s := &Service{root: root}
		res, ok, locked, err := s.measureAsRoot(context.Background(), "srv", scan)
		if err != nil || !ok || locked {
			t.Fatalf("ok=%v locked=%v err=%v; want ok=true locked=false", ok, locked, err)
		}
		if string(res.Stdout) != "measured" {
			t.Errorf("stdout = %q", res.Stdout)
		}
		if len(root.ran) != 2 {
			t.Errorf("ran %v; want the probe and the scan", root.ran)
		}
	})

	t.Run("a user who cannot use sudo is not locked", func(t *testing.T) {
		root := &probeRoot{errs: map[string]error{sudoProbe: apperr.New(apperr.CmdNeedsRoot, "no sudo")}}
		s := &Service{root: root}
		_, ok, locked, err := s.measureAsRoot(context.Background(), "srv", scan)
		if err != nil || ok || locked {
			t.Fatalf("ok=%v locked=%v err=%v", ok, locked, err)
		}
	})

	t.Run("no keeper means no root attempt at all", func(t *testing.T) {
		s := &Service{}
		_, ok, locked, err := s.measureAsRoot(context.Background(), "srv", scan)
		if err != nil || ok || locked {
			t.Fatalf("ok=%v locked=%v err=%v", ok, locked, err)
		}
	})
}
