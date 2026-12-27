package docker

import (
	"strings"
	"testing"
)

// A container marked unhealthy says why: the check's own command and its last
// words, so a check copied from another container is visible at once.
func TestParseInspectKeepsHealthDetails(t *testing.T) {
	out := []byte(`[{
	  "Name": "/reenc-run",
	  "State": {
	    "Status": "running",
	    "Health": {
	      "Status": "unhealthy",
	      "FailingStreak": 103,
	      "Log": [
	        {"ExitCode": 1, "Output": "older"},
	        {"ExitCode": 1, "Output": "Traceback (most recent call last):\n  File \"x.py\", line 1, in <module>\n    open()\nConnectionRefusedError: [Errno 111] Connection refused\n"}
	      ]
	    }
	  },
	  "Config": {
	    "Image": "imaglr-download-collector",
	    "Healthcheck": {"Test": ["CMD-SHELL", "curl -f http://127.0.0.1:8765/healthz || exit 1"]}
	  }
	}]`)
	d, err := parseInspect(out)
	if err != nil {
		t.Fatal(err)
	}
	if d.Health != "unhealthy" || d.HealthFails != 103 {
		t.Errorf("health = %q, fails = %d", d.Health, d.HealthFails)
	}
	if strings.Join(d.HealthTest, " ") != "CMD-SHELL curl -f http://127.0.0.1:8765/healthz || exit 1" {
		t.Errorf("test = %v", d.HealthTest)
	}
	if !strings.Contains(d.HealthOutput, "Connection refused") || strings.Contains(d.HealthOutput, "Traceback") {
		t.Errorf("output = %q; want the last line of the last entry", d.HealthOutput)
	}
}

// A failing check can print a traceback; the panel is not a log.
func TestParseInspectClipsHealthOutput(t *testing.T) {
	long := strings.Repeat("x", healthOutputLimit+50)
	out := []byte(`[{"State":{"Status":"running","Health":{"Status":"unhealthy","Log":[{"Output":"` + long + `"}]}}}]`)
	d, err := parseInspect(out)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(d.HealthOutput)) > healthOutputLimit+1 {
		t.Errorf("output is %d bytes, not clipped", len(d.HealthOutput))
	}
	if !strings.HasSuffix(d.HealthOutput, "…") {
		t.Errorf("clipped output should end with an ellipsis")
	}
}
