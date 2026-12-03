// Package ollama manages the models of the Ollama instances a server runs
// or can reach. It speaks Ollama's HTTP API through a direct-tcpip channel
// of the server's SSH connection, the way a tunnel does but without a
// local port: nothing is installed on the server and nothing listens on
// this computer. Only Find runs commands there, and they only read.
package ollama

import (
	"context"
	"encoding/json"
	"net"
	"regexp"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// app names this package's requests in the Command log.
const app = "ollama"

// ClientSource hands out a server's live SSH client.
type ClientSource interface {
	Client(serverID string) (*ssh.Client, error)
}

// Runner runs a command line on a server and records it in the Command log.
type Runner interface {
	RunInput(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
}

// Root runs a command line as root for a user who is not (sudo.Keeper).
type Root interface {
	Run(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
}

// Emitter pushes events to the frontend.
type Emitter interface {
	Emit(name string, payload any)
}

// Dialer opens a TCP connection to addr as the server sees it.
type Dialer func(ctx context.Context, serverID, addr string) (net.Conn, error)

// Options tunes a Service; the zero value is what the app uses.
type Options struct {
	// Dial replaces the SSH channel, for tests.
	Dial Dialer
	// ReadTimeout bounds a request that only reads (10s).
	ReadTimeout time.Duration
	// ProbeTimeout bounds Find's version check of each instance (3s).
	ProbeTimeout time.Duration
	// DockerTimeout bounds Find's look at the containers, so a hung dockerd
	// costs seconds, not the runner's minutes (15s).
	DockerTimeout time.Duration
	// PullEvery is the least time between two progress events of a pull (200ms).
	PullEvery time.Duration
	// ChatEvery is the least time between two events of a chat reply (50ms).
	ChatEvery time.Duration
}

// Service talks to Ollama instances on servers.
type Service struct {
	conns ClientSource
	run   Runner
	root  Root
	log   *audit.Log
	emit  Emitter
	opt   Options

	// ctx ends every pull and chat when the app closes.
	ctx    context.Context
	cancel context.CancelFunc

	mu    sync.Mutex
	pulls map[string]*pull
	chats map[string]context.CancelFunc
}

// New creates a Service. log receives the pulls and deletes it makes.
func New(conns ClientSource, run Runner, log *audit.Log, emit Emitter, opt Options) *Service {
	if opt.ReadTimeout == 0 {
		opt.ReadTimeout = 10 * time.Second
	}
	if opt.ProbeTimeout == 0 {
		opt.ProbeTimeout = 3 * time.Second
	}
	if opt.DockerTimeout == 0 {
		opt.DockerTimeout = 15 * time.Second
	}
	if opt.PullEvery == 0 {
		opt.PullEvery = 200 * time.Millisecond
	}
	if opt.ChatEvery == 0 {
		opt.ChatEvery = 50 * time.Millisecond
	}
	s := &Service{conns: conns, run: run, log: log, emit: emit, opt: opt, pulls: map[string]*pull{}, chats: map[string]context.CancelFunc{}}
	if s.opt.Dial == nil {
		s.opt.Dial = s.sshDial
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	return s
}

// UseRoot lets Find list containers through sudo when the docker socket
// refuses the user (ADR 0018).
func (s *Service) UseRoot(r Root) { s.root = r }

// Close ends every pull and chat.
func (s *Service) Close() { s.cancel() }

func (s *Service) sshDial(ctx context.Context, serverID, addr string) (net.Conn, error) {
	c, err := s.conns.Client(serverID)
	if err != nil {
		return nil, err
	}
	return c.DialContext(ctx, "tcp", addr)
}

// modelName is Ollama's name grammar, [host/][namespace/]model[:tag], kept
// to the characters it uses.
var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,254}$`)

// CheckModel refuses a name that is not a model name, before it reaches a
// request or a command line.
func CheckModel(name string) error {
	if !modelName.MatchString(name) {
		return apperr.New(apperr.InvalidInput, "not a model name: letters, digits and . _ : / - only")
	}
	return nil
}

// checkAddr allows an IP address or localhost, as tunnels do, and a port.
func checkAddr(host string, port int) error {
	if host != "localhost" && net.ParseIP(host) == nil {
		return apperr.New(apperr.InvalidInput, "host must be an IP address or localhost")
	}
	if port < 1 || port > 65535 {
		return apperr.New(apperr.InvalidInput, "port must be 1-65535")
	}
	return nil
}

func hostPort(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }

func baseURL(host string, port int) string { return "http://" + hostPort(host, port) }

// modelBody is the JSON body naming one model.
type modelBody struct {
	Model string `json:"model"`
}

func modelJSON(model string) string {
	b, _ := json.Marshal(modelBody{Model: model}) //nolint:errchkjson // a struct of one string
	return string(b)
}

// DeleteLine is the request Delete sends, written as the curl command
// that sends it from the server: what the confirmation and the Command
// log show.
func DeleteLine(host string, port int, model string) (string, error) {
	if err := checkAddr(host, port); err != nil {
		return "", err
	}
	if err := CheckModel(model); err != nil {
		return "", err
	}
	return shellx.Cmd("curl", "-X", "DELETE", baseURL(host, port)+"/api/delete", "-d", modelJSON(model)).String(), nil
}

// PullLine is the request Pull sends, as a curl command.
func PullLine(host string, port int, model string) (string, error) {
	if err := checkAddr(host, port); err != nil {
		return "", err
	}
	if err := CheckModel(model); err != nil {
		return "", err
	}
	return shellx.Cmd("curl", baseURL(host, port)+"/api/pull", "-d", modelJSON(model)).String(), nil
}
