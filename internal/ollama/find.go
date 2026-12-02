package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"

	"davish/internal/apperr"
	"davish/internal/docker"
)

// defaultPort is where Ollama listens unless OLLAMA_HOST says otherwise.
const defaultPort = 11434

// Instance is an Ollama Find saw on the server.
type Instance struct {
	// ID is "container:<name>" or "host".
	ID string `json:"id"`
	// Name is the container's name, or "host".
	Name string `json:"name"`
	// Source is "container" or "host".
	Source string `json:"source"`
	// Host and Port are where the server reaches it.
	Host string `json:"host"`
	Port int    `json:"port"`
	// Version is set when it answered.
	Version string `json:"version,omitempty"`
	// Error is the apperr code of why it did not answer.
	Error string `json:"error,omitempty"`
}

// Found is what Find saw.
type Found struct {
	Instances []Instance `json:"instances"`
	// Docker is "ok" when containers were looked at, "none" without a
	// usable docker, "password" when only sudo with a password would let
	// Davish look, "denied" when this user cannot look at all, "error"
	// when docker did not answer in time or failed.
	Docker string `json:"docker"`
}

// hostLine reads, as the user, the ollama processes (whether each runs in
// a container, and its OLLAMA_HOST when readable), the ollama systemd
// unit's environment, and whether docker is installed. It changes nothing.
const hostLine = `echo '#ps'
ps -eo pid=,comm= 2>/dev/null | while read -r pid comm; do
  [ "${comm##*/}" = ollama ] || continue
  c=$(grep -c -E 'docker|containerd|libpod|kubepods|lxc' /proc/"$pid"/cgroup 2>/dev/null)
  e=$(tr '\0' '\n' < /proc/"$pid"/environ 2>/dev/null | sed -n 's/^OLLAMA_HOST=//p')
  printf '%s\t%s\t%s\n' "$pid" "${c:-0}" "$e"
done
echo '#systemd'
command -v systemctl >/dev/null 2>&1 && systemctl show ollama -p Environment 2>/dev/null
echo '#docker'
command -v docker >/dev/null 2>&1 && echo yes
true`

// dockerLine lists the running containers in full, read-only.
const dockerLine = `ids=$(docker ps -q --no-trunc) || exit 1
[ -z "$ids" ] && echo '[]' && exit 0
docker inspect $ids`

// Find looks for Ollama in the server's containers and as a process on
// the server itself, and asks each one its version. It never waits on
// sudo: when the docker socket needs a password Davish does not have,
// Docker says so and the containers are left out. Docker failing or
// hanging only leaves the containers out too, after DockerTimeout at most:
// the host instance and those added by hand stay usable.
func (s *Service) Find(ctx context.Context, serverID string) (Found, error) {
	res, err := s.run.RunInput(ctx, serverID, app, hostLine, nil)
	if err != nil {
		return Found{}, err
	}
	out := string(res.Stdout)
	found := Found{Instances: []Instance{}, Docker: "none"}
	var list []Instance
	if strings.TrimSpace(section(out, "#docker")) == "yes" {
		dctx, cancel := context.WithTimeout(ctx, s.opt.DockerTimeout)
		containers, docker, err := s.findContainers(dctx, serverID)
		cancel()
		if err != nil {
			docker = "error"
		}
		found.Docker = docker
		list = append(list, containers...)
	}
	list = append(list, parseHostPart(out)...)
	seen := map[string]bool{}
	for _, i := range list {
		if k := hostPort(i.Host, i.Port); !seen[k] {
			seen[k] = true
			found.Instances = append(found.Instances, i)
		}
	}
	s.probe(ctx, serverID, found.Instances)
	return found, nil
}

func (s *Service) findContainers(ctx context.Context, serverID string) ([]Instance, string, error) {
	res, err := s.run.RunInput(ctx, serverID, app, dockerLine, nil)
	if err != nil {
		return nil, "", err
	}
	if res.Exit != 0 && docker.SocketDenied(res) {
		if s.root == nil {
			return nil, "denied", nil
		}
		rres, rerr := s.root.Run(ctx, serverID, app, dockerLine, nil)
		switch errCode(rerr) {
		case "":
			if rerr != nil {
				return nil, "", rerr
			}
			res = rres
		case apperr.SudoPasswordRequired, apperr.SudoPasswordWrong:
			return nil, "password", nil
		case apperr.CmdNeedsRoot:
			return nil, "denied", nil
		default:
			return nil, "", rerr
		}
	}
	if res.Exit != 0 {
		// Installed but not answering, such as a stopped daemon.
		return nil, "none", nil
	}
	return parseContainers(res.Stdout), "ok", nil
}

// probe asks every instance its version at once.
func (s *Service) probe(ctx context.Context, serverID string, list []Instance) {
	var wg sync.WaitGroup
	for i := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pctx, cancel := context.WithTimeout(ctx, s.opt.ProbeTimeout)
			defer cancel()
			v, err := s.version(pctx, serverID, list[i].Host, list[i].Port)
			if err != nil {
				c := errCode(err)
				if c == "" {
					c = apperr.OllamaUnreachable
				}
				list[i].Error = string(c)
				return
			}
			list[i].Version = v
		}()
	}
	wg.Wait()
}

func errCode(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// section is the text under a "#name" line, up to the next one.
func section(out, name string) string {
	var b strings.Builder
	in := false
	for l := range strings.Lines(out) {
		l = strings.TrimRight(l, "\r\n")
		if strings.HasPrefix(l, "#") && (l == "#ps" || l == "#systemd" || l == "#docker") {
			in = l == name
			continue
		}
		if in {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// parseHostPart is the Ollama running outside containers, if any: its
// address from its own OLLAMA_HOST when readable, else the systemd unit's.
func parseHostPart(out string) []Instance {
	running, env := false, ""
	for l := range strings.Lines(section(out, "#ps")) {
		f := strings.Split(strings.TrimRight(l, "\n"), "\t")
		if len(f) < 2 || f[1] != "0" {
			continue
		}
		running = true
		if len(f) > 2 && f[2] != "" && env == "" {
			env = f[2]
		}
	}
	if !running {
		return nil
	}
	if env == "" {
		env = systemdOllamaHost(section(out, "#systemd"))
	}
	h, p := parseOllamaHost(env)
	return []Instance{{ID: "host", Name: "host", Source: "host", Host: h, Port: p}}
}

// systemdOllamaHost reads OLLAMA_HOST from `systemctl show -p Environment`.
func systemdOllamaHost(out string) string {
	for l := range strings.Lines(out) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Environment=")
		if !ok {
			continue
		}
		for _, f := range strings.Fields(rest) {
			if v, ok := strings.CutPrefix(strings.Trim(f, `"`), "OLLAMA_HOST="); ok {
				return v
			}
		}
	}
	return ""
}

// parseOllamaHost turns OLLAMA_HOST into where the server reaches it: a
// wildcard, empty or named host is 127.0.0.1, a missing port 11434.
func parseOllamaHost(v string) (string, int) {
	v = strings.TrimSpace(v)
	if _, rest, ok := strings.Cut(v, "://"); ok {
		v = rest
	}
	v, _, _ = strings.Cut(v, "/")
	host, port := v, ""
	if h, p, err := net.SplitHostPort(v); err == nil {
		host, port = h, p
	}
	host = strings.Trim(host, "[]")
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		n = defaultPort
	}
	return dialHost(host), n
}

// dialHost is where the server reaches a socket bound to host.
func dialHost(host string) string {
	switch host {
	case "", "0.0.0.0", "::", "localhost":
		return "127.0.0.1"
	}
	if net.ParseIP(host) == nil {
		return "127.0.0.1"
	}
	return host
}

// inspect is the part of `docker inspect` Find reads.
type inspect struct {
	Name   string `json:"Name"`
	Config struct {
		Image string   `json:"Image"`
		Env   []string `json:"Env"`
	} `json:"Config"`
	HostConfig struct {
		NetworkMode string `json:"NetworkMode"`
	} `json:"HostConfig"`
	NetworkSettings struct {
		Ports map[string][]struct {
			HostIP   string `json:"HostIp"`
			HostPort string `json:"HostPort"`
		} `json:"Ports"`
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// parseContainers is the containers of an ollama image, each at the
// address the server reaches it: the host's port that publishes Ollama's,
// the host itself for host networking, else the container's own IP.
func parseContainers(b []byte) []Instance {
	var all []inspect
	if json.Unmarshal(b, &all) != nil {
		return nil
	}
	var out []Instance
	for _, c := range all {
		if !strings.Contains(strings.ToLower(c.Config.Image), "ollama") {
			continue
		}
		env := ""
		for _, e := range c.Config.Env {
			if v, ok := strings.CutPrefix(e, "OLLAMA_HOST="); ok {
				env = v
			}
		}
		inHost, inPort := parseOllamaHost(env)
		name := strings.TrimPrefix(c.Name, "/")
		i := Instance{ID: "container:" + name, Name: name, Source: "container"}
		switch {
		case c.HostConfig.NetworkMode == "host":
			i.Host, i.Port = inHost, inPort
		case len(c.NetworkSettings.Ports[strconv.Itoa(inPort)+"/tcp"]) > 0:
			binds := c.NetworkSettings.Ports[strconv.Itoa(inPort)+"/tcp"]
			bind := binds[0]
			for _, b := range binds {
				if ip := net.ParseIP(b.HostIP); b.HostIP == "" || (ip != nil && ip.To4() != nil) {
					bind = b
					break
				}
			}
			p, err := strconv.Atoi(bind.HostPort)
			if err != nil {
				continue
			}
			i.Host, i.Port = dialHost(bind.HostIP), p
		default:
			nets := make([]string, 0, len(c.NetworkSettings.Networks))
			for n := range c.NetworkSettings.Networks {
				nets = append(nets, n)
			}
			sort.Strings(nets)
			for _, n := range nets {
				if ip := c.NetworkSettings.Networks[n].IPAddress; ip != "" {
					i.Host, i.Port = ip, inPort
					break
				}
			}
			if i.Host == "" {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}
