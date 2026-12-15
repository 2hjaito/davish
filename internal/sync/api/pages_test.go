package api

import (
	"errors"
	"strconv"
	"testing"
)

func TestPagesEnd(t *testing.T) {
	var p Pages
	if err := p.Next(""); err != nil {
		t.Fatal(err)
	}
	if err := p.Next("c1"); err != nil {
		t.Fatal(err)
	}
	if err := p.Next("c1"); !errors.Is(err, ErrEndlessPull) {
		t.Fatalf("a cursor seen before = %v", err)
	}

	var q Pages
	if err := q.Restart(); err != nil {
		t.Fatal(err)
	}
	if err := q.Restart(); !errors.Is(err, ErrEndlessPull) {
		t.Fatalf("a second restart = %v", err)
	}

	var r Pages
	var err error
	for i := 0; i <= MaxPullPages && err == nil; i++ {
		err = r.Next("c" + strconv.Itoa(i))
	}
	if !errors.Is(err, ErrEndlessPull) {
		t.Fatalf("pages past the limit = %v", err)
	}
}
