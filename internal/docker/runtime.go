package docker

import (
	"context"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Runtime is the container CLI the Docker app talks to on a server
// (ADR 0039): docker, or podman, whose JSON differs in shape but which the
// parsers read either way.
type Runtime struct {
	// Bin is the command run: "docker" or "podman".
	Bin string `json:"bin"`
	// Podman is set when Bin answers as Podman, a "docker" from the
	// podman-docker package included.
	Podman bool `json:"podman"`
}

// The runtimes a server can have.
var (
	RuntimeDocker = Runtime{Bin: "docker"}
	// RuntimeDockerPodman is "docker" from the podman-docker package.
	RuntimeDockerPodman = Runtime{Bin: "docker", Podman: true}
	RuntimePodman       = Runtime{Bin: "podman", Podman: true}
)

// cmd is the command line running the runtime with args.
func (r Runtime) cmd(args ...string) shellx.Command { return shellx.Cmd(r.Bin, args...) }

// Runtimes is what a server has, and which one the app uses.
type Runtimes struct {
	Available []Runtime `json:"available"`
	Current   Runtime   `json:"current"`
}

// detectLine asks which runtimes the server has; it changes nothing.
// docker --version says "podman version …" for podman-docker.
const detectLine = `command -v docker >/dev/null 2>&1 && { docker --version 2>/dev/null || echo docker; } | head -n 1
echo '#'
command -v podman >/dev/null 2>&1 && echo podman
true`

// parseRuntimes reads detectLine's answer: Docker first, as the app has
// always used it, then Podman. A docker that is Podman is left out when
// podman itself is there, as the same thing twice.
func parseRuntimes(out string) []Runtime {
	dockerPart, podmanPart, _ := strings.Cut(out, "#")
	dockerLine := strings.TrimSpace(dockerPart)
	hasPodman := strings.TrimSpace(podmanPart) == "podman"
	list := []Runtime{}
	switch {
	case dockerLine == "":
	case strings.Contains(strings.ToLower(dockerLine), "podman"):
		if !hasPodman {
			list = append(list, RuntimeDockerPodman)
		}
	default:
		list = append(list, RuntimeDocker)
	}
	if hasPodman {
		list = append(list, RuntimePodman)
	}
	return list
}

// pick is the runtime to use: the one chosen when the server has it, else
// the first it has; docker when it has none, so errors say docker is missing.
func pick(avail []Runtime, chosen string) Runtime {
	for _, r := range avail {
		if r.Bin == chosen {
			return r
		}
	}
	if len(avail) > 0 {
		return avail[0]
	}
	return RuntimeDocker
}

// Runtimes asks the server which runtimes it has, and says which one the
// app uses for it.
func (s *Service) Runtimes(ctx context.Context, serverID string) (Runtimes, error) {
	// Straight through the runner, never with sudo: `command -v` needs no
	// root, and asking for a password just to look would be wrong.
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	res, err := s.run.Run(ctx, serverID, app, shellx.Cmd("sh", "-c", detectLine))
	if err != nil {
		return Runtimes{}, err
	}
	avail := parseRuntimes(string(res.Stdout))
	s.mu.Lock()
	s.avail[serverID] = avail
	cur := pick(avail, s.chosen[serverID])
	s.mu.Unlock()
	return Runtimes{Available: avail, Current: cur}, nil
}

// UseRuntime makes the app use bin ("docker" or "podman") on the server,
// when it has it.
func (s *Service) UseRuntime(serverID, bin string) error {
	if bin != RuntimeDocker.Bin && bin != RuntimePodman.Bin {
		return apperr.New(apperr.InvalidInput, "unknown container runtime")
	}
	s.mu.Lock()
	s.chosen[serverID] = bin
	s.mu.Unlock()
	return nil
}

// runtime is the runtime to run a command with on the server, asking the
// server once when the app has not yet.
func (s *Service) runtime(ctx context.Context, serverID string) Runtime {
	s.mu.Lock()
	avail, ok := s.avail[serverID]
	chosen := s.chosen[serverID]
	s.mu.Unlock()
	if !ok {
		rts, err := s.Runtimes(ctx, serverID)
		if err != nil {
			return RuntimeDocker
		}
		return rts.Current
	}
	return pick(avail, chosen)
}

// notYetOnPodman refuses what the Docker app does not do with Podman yet
// (ADR 0039, step 2), rather than running a docker command it would not
// show.
func notYetOnPodman(rt Runtime) error {
	if rt.Podman {
		return apperr.New(apperr.PodmanUnsupported, "not available with Podman yet")
	}
	return nil
}
