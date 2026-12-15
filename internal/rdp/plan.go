// Package rdp opens a saved server in the computer's own Remote Desktop
// client. Davish does not speak RDP. A saved password is never placed on a
// command line, in an .rdp file, in a temporary file, or in servers.json.
package rdp

import (
	"fmt"
	"strings"

	"davish/internal/apperr"
)

// Request is one launch. Password may be empty: the client then asks.
// Password must not be logged or copied into Argv.
type Request struct {
	Host     string
	Port     int
	User     string
	Domain   string
	Password string
}

// CredComment is written on a TERMSRV credential Davish creates. A later
// delete or overwrite checks it, so an entry mstsc saved itself ("Remember
// me") is never touched.
const CredComment = "Davish"

// CredDecision is what to do with the TERMSRV credential for one launch.
type CredDecision int

const (
	// CredLeave means the entry is someone else's, or there is nothing to
	// delete. Davish does not write and does not delete.
	CredLeave CredDecision = iota
	// CredWrite creates the entry, or replaces one Davish wrote before.
	CredWrite
	// CredDelete removes an entry Davish wrote, because this launch has no
	// saved password and must not leave the old one for mstsc.
	CredDelete
)

// DecideCred reports what to do with a TERMSRV credential. found is false
// when Credential Manager has no entry of that name. comment is the
// entry's Comment. wantPassword is true when Davish has a password to store.
func DecideCred(found bool, comment string, wantPassword bool) CredDecision {
	owned := found && comment == CredComment
	switch {
	case wantPassword && (!found || owned):
		return CredWrite
	case !wantPassword && owned:
		return CredDelete
	default:
		return CredLeave
	}
}

// Plan is how to start the client. Argv never contains Password.
// On Linux, Stdin is the password plus a newline when one is saved, for
// FreeRDP's /from-stdin. On Windows, CredTarget, CredUser and CredPass are
// what Credential Manager stores under TERMSRV/…; mstsc reads that itself.
type Plan struct {
	Argv       []string
	Stdin      string
	CredTarget string
	CredUser   string
	CredPass   string
}

// Endpoint is what the client and the TERMSRV credential both name, so they
// match: host, or host:port when the port is not 3389.
func Endpoint(host string, port int) string {
	if port == 0 || port == 3389 {
		return host
	}
	return fmt.Sprintf("%s:%d", host, port)
}

// CredTarget is the Windows Credential Manager name mstsc looks up.
func CredTarget(host string, port int) string {
	return "TERMSRV/" + Endpoint(host, port)
}

// UserName is DOMAIN\user when a domain is set, otherwise the user.
func UserName(domain, user string) string {
	if domain == "" {
		return user
	}
	return domain + `\` + user
}

// PlanFor builds the launch for goos ("windows", "linux", "darwin").
// The password is never copied into Argv, and no .rdp path is produced.
func PlanFor(req Request, goos string) (Plan, error) {
	if req.Host == "" || req.User == "" {
		return Plan{}, apperr.New(apperr.InvalidInput, "RDP needs a host and a user")
	}
	if strings.ContainsAny(req.Password, "\x00\r\n") {
		return Plan{}, apperr.New(apperr.InvalidInput, "password contains a character the client cannot read")
	}
	if len(req.Password) > 1024 {
		return Plan{}, apperr.New(apperr.InvalidInput, "password is too long")
	}
	end := Endpoint(req.Host, req.Port)
	switch goos {
	case "windows":
		argv := []string{"mstsc", "/v:" + end}
		p := Plan{Argv: argv, CredTarget: CredTarget(req.Host, req.Port), CredUser: UserName(req.Domain, req.User)}
		if req.Password != "" {
			p.CredPass = req.Password
		}
		return p, nil
	case "linux":
		argv := []string{"xfreerdp", "/v:" + end, "/u:" + req.User}
		if req.Domain != "" {
			argv = append(argv, "/d:"+req.Domain)
		}
		p := Plan{Argv: argv}
		if req.Password != "" {
			// /from-stdin reads one line. It is not an argument.
			argv = append(argv, "/from-stdin")
			p.Argv = argv
			p.Stdin = req.Password + "\n"
		}
		return p, nil
	default:
		return Plan{}, apperr.New(apperr.RDPUnsupported, "Remote Desktop launch is not supported on this computer")
	}
}

// ContainsSecret reports whether secret appears in the command line.
// Stdin and the Windows credential are not the command line.
func (p Plan) ContainsSecret(secret string) bool {
	if secret == "" {
		return false
	}
	for _, a := range p.Argv {
		if strings.Contains(a, secret) {
			return true
		}
	}
	return false
}
