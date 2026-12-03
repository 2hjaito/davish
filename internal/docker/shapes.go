package docker

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Docker writes every field of its {{json .}} rows as text; Podman writes
// some as lists, objects or numbers (ADR 0039). These read either.

// dockerTime is how docker ps and docker images write a time.
const dockerTime = "2006-01-02 15:04:05 -0700 MST"

// textOrList reads a string, or a list of strings joined with sep.
func textOrList(raw json.RawMessage, sep string) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return strings.Join(list, sep)
	}
	return ""
}

// labelsOf reads labels as docker's "k=v,k=v" text or Podman's object. A
// value holding a comma (compose's config_files) keeps its first part, as
// docker's text has no way to tell.
func labelsOf(raw json.RawMessage) map[string]string {
	out := map[string]string{}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		for kv := range strings.SplitSeq(text, ",") {
			if k, v, ok := strings.Cut(kv, "="); ok {
				out[k] = v
			}
		}
		return out
	}
	_ = json.Unmarshal(raw, &out) //nolint:errcheck // null or not labels: none
	return out
}

// portsOf reads ports as docker's text, or Podman's list, written as docker
// writes them: "0.0.0.0:8080->80/tcp, 0.0.0.0:9000-9001->9000-9001/udp".
func portsOf(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var list []struct {
		HostIP        string `json:"host_ip"`
		ContainerPort int    `json:"container_port"`
		HostPort      int    `json:"host_port"`
		Range         int    `json:"range"`
		Protocol      string `json:"protocol"`
	}
	if json.Unmarshal(raw, &list) != nil {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, p := range list {
		ip := p.HostIP
		if ip == "" {
			ip = "0.0.0.0"
		}
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		host, ctr := strconv.Itoa(p.HostPort), strconv.Itoa(p.ContainerPort)
		if p.Range > 1 {
			host += "-" + strconv.Itoa(p.HostPort+p.Range-1)
			ctr += "-" + strconv.Itoa(p.ContainerPort+p.Range-1)
		}
		parts = append(parts, fmt.Sprintf("%s:%s->%s/%s", ip, host, ctr, proto))
	}
	return strings.Join(parts, ", ")
}

// timeOf reads a time as RFC 3339 text or Unix seconds; false for neither
// or the zero time Podman writes for "never".
func timeOf(raw json.RawMessage) (time.Time, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		t, err := time.Parse(time.RFC3339Nano, s)
		return t, err == nil && t.Year() > 1
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		return time.Unix(n, 0), true
	}
	return time.Time{}, false
}

// humanDuration is docker's own wording of a duration (go-units), which
// the app reads and translates: "Less than a second", "About a minute",
// "3 hours", "2 weeks".
func humanDuration(d time.Duration) string {
	switch s := int(d.Seconds()); {
	case s < 1:
		return "Less than a second"
	case s == 1:
		return "1 second"
	case s < 60:
		return fmt.Sprintf("%d seconds", s)
	}
	switch m := int(d.Minutes()); {
	case m == 1:
		return "About a minute"
	case m < 60:
		return fmt.Sprintf("%d minutes", m)
	}
	switch h := int(d.Round(time.Hour).Hours()); {
	case h == 1:
		return "About an hour"
	case h < 48:
		return fmt.Sprintf("%d hours", h)
	case h < 24*7*2:
		return fmt.Sprintf("%d days", h/24)
	case h < 24*30*2:
		return fmt.Sprintf("%d weeks", h/24/7)
	case h < 24*365*2:
		return fmt.Sprintf("%d months", h/24/30)
	default:
		return fmt.Sprintf("%d years", h/24/365)
	}
}

// podmanStatus writes the status docker ps would show, which Podman's JSON
// leaves out: "Up 3 hours", "Exited (1) 2 minutes ago", "Created".
func podmanStatus(state string, exitCode int, startedAt, exitedAt int64, now time.Time) string {
	since := func(unix int64) string { return humanDuration(now.Sub(time.Unix(unix, 0))) }
	switch state {
	case "running":
		if startedAt > 0 {
			return "Up " + since(startedAt)
		}
		return "Up"
	case "paused":
		if startedAt > 0 {
			return "Up " + since(startedAt) + " (Paused)"
		}
		return "Up (Paused)"
	case "exited", "stopped":
		if exitedAt > 0 {
			return fmt.Sprintf("Exited (%d) %s ago", exitCode, since(exitedAt))
		}
		return fmt.Sprintf("Exited (%d)", exitCode)
	case "created", "configured", "initialized":
		return "Created"
	}
	if state == "" {
		return ""
	}
	return strings.ToUpper(state[:1]) + state[1:]
}

// sizeOf reads a size as docker's human text ("69.9MB") or Podman's bytes.
func sizeOf(raw json.RawMessage) int64 {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return size(s)
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	return 0
}

// countOf reads a count as docker's text ("2", or "N/A") or Podman's
// number; false when there is none.
func countOf(raw json.RawMessage) (int, bool) {
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		v, err := strconv.Atoi(s)
		return v, err == nil
	}
	return 0, false
}
