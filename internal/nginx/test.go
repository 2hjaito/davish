package nginx

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Issue is one message of nginx -t.
type Issue struct {
	Level   string `json:"level"` // emerg, alert, crit, error, warn
	Message string `json:"message"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	// HostPath is where File lives on the server, for nginx in a container
	// whose mounts put it there.
	HostPath string `json:"hostPath,omitempty"`
}

// TestResult is what nginx -t said.
type TestResult struct {
	OK bool `json:"ok"`
	// NeedsRoot is set when the syntax is fine as far as nginx got, but it
	// stopped on files only root may open (the pid file, certificate keys).
	NeedsRoot bool    `json:"needsRoot"`
	Issues    []Issue `json:"issues"`
	// Output is nginx's own text, to show as is.
	Output string `json:"output"`
}

// issueLine reads a message in the error log's form ("[emerg] 12#12: …"),
// which nginx -t prints without root, or in the short form ("nginx:
// [emerg] …") it prints to stderr as root.
var issueLine = regexp.MustCompile(`\[(emerg|alert|crit|error|warn)\] (?:\d+#\d+: )?(.*?)(?: in (\S+):(\d+))?$`)

// parseTest reads nginx -t's output (stderr) and exit status.
func parseTest(out string, exit int) TestResult {
	r := TestResult{OK: exit == 0, Issues: []Issue{}, Output: strings.TrimSpace(out)}
	errors, denied := 0, 0
	for line := range strings.Lines(out) {
		m := issueLine.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if m == nil {
			continue
		}
		// Expected whenever nginx -t runs without root; they say nothing
		// about the configuration.
		if m[1] == "warn" && strings.Contains(m[2], `the "user" directive makes sense only if the master process runs with super-user privileges`) ||
			m[1] == "alert" && strings.HasPrefix(m[2], "could not open error log file") {
			continue
		}
		is := Issue{Level: m[1], Message: m[2], File: m[3]}
		is.Line, _ = strconv.Atoi(m[4])
		// The same message in both forms when the error log is stderr, as
		// in the official Docker image.
		if slices.Contains(r.Issues, is) {
			continue
		}
		r.Issues = append(r.Issues, is)
		if is.Level != "warn" {
			errors++
			if strings.Contains(is.Message, "Permission denied") {
				denied++
			}
		}
	}
	r.NeedsRoot = !r.OK && errors > 0 && errors == denied
	return r
}
