package sysmon

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"davish/internal/audit"
)

// runScript runs a fixed script once and returns its @@sections. Like the
// collector, the script goes in on stdin so the login shell does not matter.
func runScript(ctx context.Context, shell audit.Shell, tg target, script string) (map[string][]string, error) {
	command, stdin := tg.launch(script)
	res, err := shell.Run(ctx, command, []byte(stdin))
	if err != nil {
		return nil, err
	}
	if res.Exit != 0 {
		// The script said why on its error stream; a host that has none of
		// the tools says it there too (a WSL distribution, say).
		reason := strings.Join(strings.Fields(string(res.Stderr)), " ")
		if reason == "" {
			reason = "it printed nothing"
		}
		return nil, fmt.Errorf("run script: exit %d: %s", res.Exit, reason)
	}
	return NewReader(bytes.NewReader(res.Stdout)).sections()
}
