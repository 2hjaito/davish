package shellx

import (
	"os/exec"
	"runtime"
	"testing"
)

var quoteCases = []struct {
	name, in, want string
}{
	{"empty", "", "''"},
	{"plain", "nginx.service", "nginx.service"},
	{"path", "/etc/nginx/nginx.conf", "/etc/nginx/nginx.conf"},
	{"space", "my file.txt", "'my file.txt'"},
	{"single quote", "it's", `'it'\''s'`},
	{"only a quote", "'", `\'`},
	{"quotes in a row", "a''b", `'a'\'\''b'`},
	{"backslash inside a word stays in the quotes", `a\b`, `'a\b'`},
	{"systemd escape", `a\x2db.service`, `'a\x2db.service'`},
	{"trailing backslash", `a\`, `'a'\\`},
	{"double backslash", `a\\b`, `'a'\\'\b'`},
	{"backslash then quote", `a\'; touch /tmp/x; '`, `'a'\\\''; touch /tmp/x; '\'`},
	{"double quote", `say "hi"`, `'say "hi"'`},
	{"command substitution", "$(rm -rf /)", "'$(rm -rf /)'"},
	{"backticks", "`id`", "'`id`'"},
	{"newline", "a\nb", "'a\nb'"},
	{"semicolon", "a; reboot", "'a; reboot'"},
	{"glob", "*.log", "'*.log'"},
	{"leading dash", "-rf", "-rf"},
	{"unicode", "tệp.txt", "'tệp.txt'"},
}

func TestQuote(t *testing.T) {
	for _, tt := range quoteCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Quote(tt.in); got != tt.want {
				t.Errorf("Quote(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestQuoteRoundTrip checks that a real shell sees exactly the original
// string as one argument.
func TestQuoteRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Quote is for the server's POSIX shell; the sh on a Windows runner is
		// MSYS, which rewrites backslashes in arguments before sh sees them.
		t.Skip("MSYS sh rewrites backslashes in arguments")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	for _, tt := range quoteCases {
		t.Run(tt.name, func(t *testing.T) {
			out, err := exec.Command(sh, "-c", "printf %s "+Quote(tt.in)).Output() //nolint:gosec // input is quoted by the code under test
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != tt.in {
				t.Errorf("shell saw %q, want %q", out, tt.in)
			}
		})
	}
}

func TestCmdString(t *testing.T) {
	got := Cmd("systemctl", "restart", "my app.service").String()
	want := "systemctl restart 'my app.service'"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestArgsIsCopy(t *testing.T) {
	c := Cmd("ls", "/tmp")
	a := c.Args()
	a[1] = "/etc"
	if c.Args()[1] != "/tmp" {
		t.Error("Args must return a copy")
	}
}

func TestInDir(t *testing.T) {
	got := InDir("/srv/my site", Cmd("tar", "-cf", "a b.tar", "--", "a b"))
	want := "cd -- '/srv/my site' && tar -cf 'a b.tar' -- 'a b'"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// fishWord reads one word the way fish does: outside quotes a backslash
// escapes the next character, inside single quotes only \' and \\ are
// escapes. It reports false when the word does not end where the string
// does, as when a quote stays open.
func fishWord(s string) (string, bool) {
	var b []byte
	inQuote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case !inQuote && c == '\'':
			inQuote = true
		case inQuote && c == '\'':
			inQuote = false
		case c == '\\' && !inQuote:
			i++
			if i == len(s) {
				return "", false
			}
			b = append(b, s[i])
		case c == '\\' && inQuote && i+1 < len(s) && (s[i+1] == '\'' || s[i+1] == '\\'):
			i++
			b = append(b, s[i])
		case !inQuote && (c == ' ' || c == ';' || c == '|' || c == '&'):
			return "", false
		default:
			b = append(b, c)
		}
	}
	return string(b), !inQuote
}

// TestQuoteFishSeesTheSameWord is the A3 case: under POSIX quoting a name
// ending in a backslash, or holding a backslash before a quote, ran past its
// closing quote in fish and let the rest of the name run as commands.
func TestQuoteFishSeesTheSameWord(t *testing.T) {
	inputs := []string{
		"", "plain", "it's", `a\b`, `a\`, `\`, `\\`, `a\'b`, `a\\'b`, "'", "''", `\'`,
		`x\'; touch /tmp/pwned; '`, "a\nb", `say "hi"`, "$(id)", "tệp.txt",
	}
	for _, tt := range quoteCases {
		inputs = append(inputs, tt.in)
	}
	for _, in := range inputs {
		got, ok := fishWord(Quote(in))
		if !ok || got != in {
			t.Errorf("fish read %q as %q (whole word: %v), want %q", Quote(in), got, ok, in)
		}
	}
}
