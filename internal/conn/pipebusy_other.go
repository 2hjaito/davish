//go:build !windows

package conn

// pipeBusy is a Windows notion: elsewhere the agent is a socket that queues
// its clients, so nothing has to be waited out.
func pipeBusy(error) bool { return false }
