package term

import "testing"

func TestPidScanTakesTheMarkOut(t *testing.T) {
	cases := []struct {
		name   string
		chunks []string
		pid    int
		want   string
	}{
		{
			name:   "one chunk",
			chunks: []string{"\x1b]7762;pid=4242\auser@host:~$ "},
			pid:    4242,
			want:   "user@host:~$ ",
		},
		{
			name:   "split across reads",
			chunks: []string{"\x1b]7762;pi", "d=4242", "\a", "$ "},
			pid:    4242,
			want:   "$ ",
		},
		{
			name:   "the mark alone, nothing after it",
			chunks: []string{"\x1b]7762;pid=7\a"},
			pid:    7,
			want:   "",
		},
		{
			name:   "text before the mark is kept",
			chunks: []string{"hi\r\n\x1b]7762;pid=99\a$ "},
			pid:    99,
			want:   "hi\r\n$ ",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scan := &pidScan{}
			var out string
			for _, chunk := range c.chunks {
				out += string(scan.feed([]byte(chunk)))
			}
			if out != c.want {
				t.Errorf("output %q, want %q", out, c.want)
			}
			if scan.pid != c.pid {
				t.Errorf("pid %d, want %d", scan.pid, c.pid)
			}
		})
	}
}

func TestPidScanGivesUpOnAShellThatNeverPrintsIt(t *testing.T) {
	scan := &pidScan{}
	line := make([]byte, pidScanLimit+1)
	for i := range line {
		line[i] = 'x'
	}
	var out []byte
	out = append(out, scan.feed([]byte("x"))...)
	out = append(out, scan.feed(line)...)
	if len(out) != pidScanLimit+2 {
		t.Errorf("held back %d bytes, want all %d passed on", pidScanLimit+2-len(out), pidScanLimit+2)
	}
	if scan.pid != 0 {
		t.Errorf("pid %d, want none", scan.pid)
	}
	if !scan.done {
		t.Error("still looking for a mark that cannot come")
	}
}

func TestPidScanPassesEverythingOnAfterTheMark(t *testing.T) {
	scan := &pidScan{}
	scan.feed([]byte("\x1b]7762;pid=3\a"))
	if got := string(scan.feed([]byte("later"))); got != "later" {
		t.Errorf("output %q, want %q", got, "later")
	}
}

func TestForegroundIsShell(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"4242 4242\n", true},
		{"  4242   4242  ", true},
		{"4242 4300\n", false},       // vim, a REPL or an ssh of its own
		{"4242 4294967295\n", false}, // some systems say "no foreground" this way
		{"", false},
		{"ps: process 4242 not found\n", false},
		{"4242\n", false},
	}
	for _, c := range cases {
		if got := foregroundIsShell([]byte(c.in)); got != c.want {
			t.Errorf("%q → %v, want %v", c.in, got, c.want)
		}
	}
}
