package wsl

import (
	"context"
	"strings"
	"testing"
)

// The Russian line that made a working run read as a failure: wsl.exe's own
// note about this computer, on the same stream as apt's errors.
const proxyRU = "wsl: Конфигурация прокси-сервера localhost обнаружена, но не отражена в WSL. " +
	"WSL в режиме NAT не поддерживает прокси-серверы localhost."

// apt speaking for itself: what must come through untouched.
const aptSays = "E: Unable to locate package davish-nothing\n" +
	"W: Skipping acquire of configured file 'main/binary-i386/Packages'\n"

func TestSplitOwnTakesOffWSLsOwnMessage(t *testing.T) {
	kept, own := SplitOwn([]byte(aptSays + proxyRU + "\n"))

	if string(kept) != aptSays {
		t.Errorf("kept = %q; want %q", kept, aptSays)
	}
	if len(own) != 1 || own[0] != proxyRU {
		t.Errorf("own = %q; want the one line", own)
	}
}

// The same note twice — two wsl.exe runs feeding one result — is said once.
func TestSplitOwnSaysItOnce(t *testing.T) {
	_, own := SplitOwn([]byte(proxyRU + "\n" + proxyRU + "\n"))
	if len(own) != 1 {
		t.Errorf("own = %q; want one line", own)
	}
}

// A line that only mentions wsl.exe in the middle, as an apt warning about a
// file could, is the command's and stays.
func TestSplitOwnKeepsALineThatMerelyMentionsWSL(t *testing.T) {
	const line = "dpkg: warning: the file /usr/share/doc/wsl: notes was not found\n"
	kept, own := SplitOwn([]byte(line))
	if string(kept) != line || len(own) != 0 {
		t.Errorf("kept = %q, own = %q", kept, own)
	}
}

// Removed lines take their newlines with them, and the rest keeps its own,
// with or without a final one.
func TestSplitOwnKeepsTheLayoutOfWhatItKeeps(t *testing.T) {
	tests := []struct{ in, want string }{
		{aptSays, aptSays},
		{proxyRU + "\n" + aptSays, aptSays},
		{aptSays + proxyRU, aptSays},
		{"Reading...\n" + proxyRU + "\nReading...", "Reading...\nReading..."},
		{"", ""},
	}
	for _, tt := range tests {
		kept, _ := SplitOwn([]byte(tt.in))
		if string(kept) != tt.want {
			t.Errorf("SplitOwn(%q) kept %q; want %q", tt.in, kept, tt.want)
		}
	}
}

// A carriage return before the newline — wsl.exe on a Windows pipe — does not
// stop a line from being recognised.
func TestSplitOwnReadsThroughCarriageReturns(t *testing.T) {
	kept, own := SplitOwn([]byte("wsl: proxy note\r\nE: no such package\r\n"))
	if string(kept) != "E: no such package\r\n" {
		t.Errorf("kept = %q", kept)
	}
	if len(own) != 1 || own[0] != "wsl: proxy note" {
		t.Errorf("own = %q", own)
	}
}

// The shell hands the command's errors on and keeps wsl.exe's aside, which is
// what every app on a distribution now sees.
func TestRunKeepsWSLsOwnWordsOffTheErrorStream(t *testing.T) {
	f := &fake{
		out:  []byte("Reading package lists...\n"),
		err:  []byte(proxyRU + "\n" + aptSays),
		code: 1,
	}
	s := newTestShell("Ubuntu", f)

	res, err := s.Run(context.Background(), "apt-get update", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Stderr) != aptSays {
		t.Errorf("stderr = %q; want %q", res.Stderr, aptSays)
	}
	if len(res.Notes) != 1 || res.Notes[0] != proxyRU {
		t.Errorf("notes = %q; want the one line", res.Notes)
	}
	if !strings.Contains(string(res.Stdout), "Reading package lists") {
		t.Errorf("stdout = %q", res.Stdout)
	}
	if res.Exit != 1 {
		t.Errorf("exit = %d; want 1", res.Exit)
	}
}
