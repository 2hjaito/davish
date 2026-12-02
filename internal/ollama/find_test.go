package ollama

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name) //nolint:gosec // a fixture named by the test
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseOllamaHost(t *testing.T) {
	for _, c := range []struct {
		in   string
		host string
		port int
	}{
		{"", "127.0.0.1", 11434},
		{"0.0.0.0", "127.0.0.1", 11434},
		{"0.0.0.0:11435", "127.0.0.1", 11435},
		{":11435", "127.0.0.1", 11435},
		{"http://10.0.0.5:11434", "10.0.0.5", 11434},
		{"https://10.0.0.5", "10.0.0.5", 11434},
		{"[::]:11434", "127.0.0.1", 11434},
		{"127.0.0.1", "127.0.0.1", 11434},
		{"10.1.2.3:8000", "10.1.2.3", 8000},
		{"0.0.0.0:nope", "127.0.0.1", 11434},
	} {
		h, p := parseOllamaHost(c.in)
		if h != c.host || p != c.port {
			t.Errorf("%q: got %s:%d, want %s:%d", c.in, h, p, c.host, c.port)
		}
	}
}

func TestParseContainersPublished(t *testing.T) {
	got := parseContainers(fixture(t, "inspect-published.json"))
	want := []Instance{{ID: "container:ollama", Name: "ollama", Source: "container", Host: "127.0.0.1", Port: 11435}}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("got %+v", got)
	}
}

func TestParseContainersHostNetwork(t *testing.T) {
	got := parseContainers(fixture(t, "inspect-hostnet.json"))
	if len(got) != 1 || got[0].Host != "127.0.0.1" || got[0].Port != 11435 || got[0].Name != "ollama-gpu" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseContainersUnpublished(t *testing.T) {
	got := parseContainers(fixture(t, "inspect-unpublished.json"))
	if len(got) != 1 || got[0].Host != "172.18.0.3" || got[0].Port != 11434 || got[0].ID != "container:ai-ollama-1" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseContainersIgnoresOthers(t *testing.T) {
	if got := parseContainers(fixture(t, "inspect-other.json")); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	if got := parseContainers([]byte("not json")); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseContainersSpecificBinding(t *testing.T) {
	in := strings.Replace(string(fixture(t, "inspect-published.json")), `"HostIp": "0.0.0.0"`, `"HostIp": "10.0.0.7"`, 1)
	in = strings.Replace(in, `{ "HostIp": "::", "HostPort": "11435" },`, "", 1)
	got := parseContainers([]byte(in))
	if len(got) != 1 || got[0].Host != "10.0.0.7" || got[0].Port != 11435 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseHostPart(t *testing.T) {
	for _, c := range []struct {
		name string
		out  string
		want []Instance
	}{
		{
			"systemd port", "#ps\n812\t0\t\n913\t1\t\n#systemd\nEnvironment=OLLAMA_HOST=0.0.0.0:11500 PATH=/usr/bin\n#docker\nyes\n",
			[]Instance{{ID: "host", Name: "host", Source: "host", Host: "127.0.0.1", Port: 11500}},
		},
		{"only a container's process", "#ps\n913\t1\t\n#systemd\n#docker\nyes\n", nil},
		{
			"macOS", "#ps\n77\t0\t\n#systemd\n#docker\n",
			[]Instance{{ID: "host", Name: "host", Source: "host", Host: "127.0.0.1", Port: 11434}},
		},
		{
			"its own environment wins", "#ps\n812\t0\t127.0.0.1:11600\n#systemd\nEnvironment=OLLAMA_HOST=0.0.0.0:11500\n#docker\n",
			[]Instance{{ID: "host", Name: "host", Source: "host", Host: "127.0.0.1", Port: 11600}},
		},
		{"nothing", "#ps\n#systemd\n#docker\n", nil},
	} {
		got := parseHostPart(c.out)
		if len(got) != len(c.want) {
			t.Errorf("%s: got %+v", c.name, got)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %+v want %+v", c.name, got[i], c.want[i])
			}
		}
	}
}

// socketDeniedMsg is what docker says to a user outside the docker group.
const socketDeniedMsg = "permission denied while trying to connect to the Docker daemon socket at " +
	"unix:///var/run/docker.sock: Get \"http://%2Fvar%2Frun%2Fdocker.sock/v1.47/containers/json\": " +
	"dial unix /var/run/docker.sock: connect: permission denied"

// fakeRun answers the find scripts.
type fakeRun struct {
	mu       sync.Mutex
	host     string
	docker   audit.Result
	asked    []string
	dockerIn bool
}

func (f *fakeRun) RunInput(_ context.Context, _, _, line string, _ []byte) (audit.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, line)
	if line == dockerLine {
		f.dockerIn = true
		return f.docker, nil
	}
	return audit.Result{Stdout: []byte(f.host)}, nil
}

type fakeRoot struct {
	res audit.Result
	err error
}

func (f fakeRoot) Run(context.Context, string, string, string, []byte) (audit.Result, error) {
	return f.res, f.err
}

func newFindService(t *testing.T, run *fakeRun, dial Dialer) *Service {
	t.Helper()
	rec := &recorder{}
	s := New(fakeConns{}, run, audit.New(rec), rec, Options{Dial: dial})
	t.Cleanup(s.Close)
	return s
}

func versionDialer(t *testing.T) Dialer {
	t.Helper()
	_, d, _, _ := newTestService(t, versionHandler("0.12.3"), Options{})
	return d.dial
}

func TestFindDedupesAndProbes(t *testing.T) {
	hostnet := strings.Replace(string(fixture(t, "inspect-hostnet.json")), "0.0.0.0:11435", "0.0.0.0:11434", 1)
	run := &fakeRun{
		host:   "#ps\n812\t0\t\n#systemd\n#docker\nyes\n",
		docker: audit.Result{Stdout: []byte(hostnet)},
	}
	s := newFindService(t, run, versionDialer(t))
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Docker != "ok" || len(found.Instances) != 1 {
		t.Fatalf("found %+v", found)
	}
	if i := found.Instances[0]; i.Source != "container" || i.Version != "0.12.3" || i.Error != "" || i.Port != 11434 {
		t.Fatalf("instance %+v", i)
	}
}

func TestFindContainersBeforeHost(t *testing.T) {
	run := &fakeRun{
		host:   "#ps\n812\t0\t\n#systemd\n#docker\nyes\n",
		docker: audit.Result{Stdout: fixture(t, "inspect-published.json")},
	}
	s := newFindService(t, run, versionDialer(t))
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Instances) != 2 || found.Instances[0].ID != "container:ollama" || found.Instances[1].ID != "host" {
		t.Fatalf("found %+v", found.Instances)
	}
}

func TestFindDockerNeedsPassword(t *testing.T) {
	run := &fakeRun{
		host:   "#ps\n812\t0\t\n#systemd\n#docker\nyes\n",
		docker: audit.Result{Exit: 1, Stderr: []byte(socketDeniedMsg)},
	}
	s := newFindService(t, run, versionDialer(t))
	s.UseRoot(fakeRoot{err: apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")})
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Docker != "password" || len(found.Instances) != 1 || found.Instances[0].ID != "host" {
		t.Fatalf("found %+v", found)
	}
}

func TestFindDockerThroughSudo(t *testing.T) {
	run := &fakeRun{
		host:   "#ps\n#systemd\n#docker\nyes\n",
		docker: audit.Result{Exit: 1, Stderr: []byte(socketDeniedMsg)},
	}
	s := newFindService(t, run, versionDialer(t))
	s.UseRoot(fakeRoot{res: audit.Result{Stdout: fixture(t, "inspect-published.json")}})
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Docker != "ok" || len(found.Instances) != 1 || found.Instances[0].Port != 11435 {
		t.Fatalf("found %+v", found)
	}
}

func TestFindDockerDenied(t *testing.T) {
	run := &fakeRun{
		host:   "#ps\n#systemd\n#docker\nyes\n",
		docker: audit.Result{Exit: 1, Stderr: []byte(socketDeniedMsg)},
	}
	s := newFindService(t, run, versionDialer(t))
	s.UseRoot(fakeRoot{err: apperr.New(apperr.CmdNeedsRoot, "this user cannot use sudo")})
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Docker != "denied" || found.Instances == nil || len(found.Instances) != 0 {
		t.Fatalf("found %+v", found)
	}
}

func TestFindNoDocker(t *testing.T) {
	run := &fakeRun{host: "#ps\n#systemd\n#docker\n"}
	s := newFindService(t, run, versionDialer(t))
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Docker != "none" || run.dockerIn {
		t.Fatalf("found %+v, docker asked %v", found, run.dockerIn)
	}
}

func TestFindProbeFailure(t *testing.T) {
	run := &fakeRun{host: "#ps\n812\t0\t\n#systemd\n#docker\n"}
	refuse := func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("connection refused") }
	s := newFindService(t, run, refuse)
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Instances) != 1 || found.Instances[0].Error != string(apperr.OllamaUnreachable) {
		t.Fatalf("found %+v", found)
	}
}

func TestFindNotConnected(t *testing.T) {
	rec := &recorder{}
	s := New(fakeConns{}, errRun{apperr.New(apperr.ConnNotConnected, "not connected")}, audit.New(rec), rec, Options{})
	t.Cleanup(s.Close)
	if _, err := s.Find(context.Background(), "srv1"); code(err) != apperr.ConnNotConnected {
		t.Fatalf("got %v", err)
	}
}

type errRun struct{ err error }

func (e errRun) RunInput(context.Context, string, string, string, []byte) (audit.Result, error) {
	return audit.Result{}, e.err
}

// blockRun answers the host script and blocks the docker one until its
// context ends, as a hung dockerd does.
type blockRun struct{ host string }

func (b blockRun) RunInput(ctx context.Context, _, _, line string, _ []byte) (audit.Result, error) {
	if line == dockerLine {
		<-ctx.Done()
		return audit.Result{}, apperr.New(apperr.CmdTimeout, "timed out")
	}
	return audit.Result{Stdout: []byte(b.host)}, nil
}

func TestFindDockerFailsKeepsHost(t *testing.T) {
	rec := &recorder{}
	run := errOnDocker{host: "#ps\n812\t0\t\n#systemd\n#docker\nyes\n", err: apperr.New(apperr.CmdTimeout, "docker did not answer")}
	s := New(fakeConns{}, run, audit.New(rec), rec, Options{Dial: versionDialer(t)})
	t.Cleanup(s.Close)
	found, err := s.Find(context.Background(), "srv1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Docker != "error" || len(found.Instances) != 1 || found.Instances[0].ID != "host" {
		t.Fatalf("found %+v", found)
	}
}

func TestFindDockerIsBounded(t *testing.T) {
	rec := &recorder{}
	run := blockRun{host: "#ps\n812\t0\t\n#systemd\n#docker\nyes\n"}
	s := New(fakeConns{}, run, audit.New(rec), rec, Options{Dial: versionDialer(t), DockerTimeout: 100 * time.Millisecond})
	t.Cleanup(s.Close)
	start := time.Now()
	found, err := s.Find(context.Background(), "srv1")
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("took %v", took)
	}
	if err != nil || found.Docker != "error" || len(found.Instances) != 1 {
		t.Fatalf("found %+v, err %v", found, err)
	}
}

type errOnDocker struct {
	host string
	err  error
}

func (e errOnDocker) RunInput(_ context.Context, _, _, line string, _ []byte) (audit.Result, error) {
	if line == dockerLine {
		return audit.Result{}, e.err
	}
	return audit.Result{Stdout: []byte(e.host)}, nil
}
