package docker

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Volume is one docker volume.
type Volume struct {
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	Mountpoint string `json:"mountpoint"`
	Created    string `json:"created"`
	// Size is -1 when docker could not tell (another driver).
	Size int64 `json:"size"`
	// Containers is how many containers mount it, running or not.
	Containers int `json:"containers"`
	// Anonymous is a volume docker named with a hash for a container.
	Anonymous bool   `json:"anonymous"`
	Project   string `json:"project,omitempty"`
}

const volSep = "--davish-volumes--"

// volumesLine reads sizes and use counts (system df -v), then the creation
// times, which only volume inspect has. Podman will not write system df -v
// as JSON, so its text is read (ADR 0039).
func volumesLine(rt Runtime) string {
	df := rt.cmd("system", "df", "-v", "--format", "json").String()
	if rt.Podman {
		df = rt.cmd("system", "df", "-v").String()
	}
	return df + " && echo " + volSep + " && " + rt.cmd("volume", "ls", "-q").String() +
		" | xargs -r " + rt.cmd("volume", "inspect", "--format", "{{json .}}").String()
}

// Volumes lists the server's volumes, largest first.
func (s *Service) Volumes(ctx context.Context, serverID string) ([]Volume, error) {
	rt := s.runtime(ctx, serverID)
	res, err := s.read(ctx, serverID, shellx.Cmd("sh", "-c", volumesLine(rt)), volumeTimeout)
	if err != nil {
		return nil, err
	}
	if err := checkExit(res); err != nil {
		return nil, err
	}
	if rt.Podman {
		return parsePodmanVolumes(res.Stdout)
	}
	return parseVolumes(res.Stdout)
}

// parsePodmanVolumes reads podman system df -v's "Local Volumes" table
// (name, links, size), then volume inspect for the rest.
func parsePodmanVolumes(out []byte) ([]Volume, error) {
	df, insp, _ := strings.Cut(string(out), volSep+"\n")
	type usage struct {
		links int
		size  int64
	}
	used := map[string]usage{}
	in := false
	for line := range strings.SplitSeq(df, "\n") {
		f := strings.Fields(line)
		switch {
		case strings.HasPrefix(line, "Local Volumes"):
			in = true
		case !in || len(f) < 3 || (f[0] == "VOLUME" && f[1] == "NAME"):
		default:
			n, _ := strconv.Atoi(f[1])
			used[f[0]] = usage{links: n, size: size(f[2])}
		}
	}
	list := []Volume{}
	err := eachJSON([]byte(insp), func(line []byte) error {
		var v struct {
			Name, Driver, Mountpoint, CreatedAt string
			Labels                              json.RawMessage
		}
		if err := json.Unmarshal(line, &v); err != nil {
			return err
		}
		vol := Volume{
			Name: v.Name, Driver: v.Driver, Mountpoint: v.Mountpoint, Created: v.CreatedAt,
			Size: -1, Anonymous: hexName(v.Name), Project: labelsOf(v.Labels)["com.docker.compose.project"],
		}
		if u, ok := used[v.Name]; ok {
			vol.Size, vol.Containers = u.size, u.links
		}
		list = append(list, vol)
		return nil
	})
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "unexpected podman volume inspect output", err)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Size > list[j].Size })
	return list, nil
}

// hexName is how docker names an anonymous volume: 64 hex digits.
func hexName(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}

func parseVolumes(out []byte) ([]Volume, error) {
	df, insp, _ := strings.Cut(string(out), volSep+"\n")
	var sys struct {
		Volumes []struct{ Name, Driver, Mountpoint, Links, Size, Labels string }
	}
	df = strings.TrimSpace(df)
	if !strings.HasPrefix(df, "{") {
		// Before Docker 23, --format json is not understood.
		return nil, apperr.New(apperr.CmdTooOld, "listing volumes needs Docker 23 or newer")
	}
	if err := json.Unmarshal([]byte(df), &sys); err != nil {
		return nil, apperr.Wrap(apperr.Internal, "unexpected docker system df output", err)
	}
	created := map[string]string{}
	err := eachJSON([]byte(insp), func(line []byte) error {
		var v struct{ Name, CreatedAt string }
		if err := json.Unmarshal(line, &v); err != nil {
			return err
		}
		created[v.Name] = v.CreatedAt
		return nil
	})
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "unexpected docker volume inspect output", err)
	}
	list := make([]Volume, 0, len(sys.Volumes))
	for _, v := range sys.Volumes {
		vol := Volume{
			Name: v.Name, Driver: v.Driver, Mountpoint: v.Mountpoint, Created: created[v.Name],
			Size: -1, Anonymous: hexName(v.Name), Project: label(v.Labels, "com.docker.compose.project"),
		}
		if v.Size != "" && v.Size != "N/A" {
			vol.Size = size(v.Size)
		}
		vol.Containers, _ = strconv.Atoi(v.Links)
		list = append(list, vol)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Size > list[j].Size })
	return list, nil
}

// VolumePlan is what the UI shows before removing a volume.
type VolumePlan struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

// PlanVolume gives the command that removes a volume with the server's runtime.
func (s *Service) PlanVolume(ctx context.Context, serverID, name string) (VolumePlan, error) {
	return planVolume(s.runtime(ctx, serverID), name)
}

// planVolume gives the command that removes a volume. Never forced: a
// volume in use stays, and the runtime says which container holds it.
func planVolume(rt Runtime, name string) (VolumePlan, error) {
	if err := CheckName(name); err != nil {
		return VolumePlan{}, err
	}
	return VolumePlan{Name: name, Command: rt.cmd("volume", "rm", name).String()}, nil
}

// RemoveVolume runs docker volume rm after the user confirmed command.
func (s *Service) RemoveVolume(ctx context.Context, serverID, name, command string) error {
	rt := s.runtime(ctx, serverID)
	p, err := planVolume(rt, name)
	if err != nil {
		return err
	}
	if command != p.Command {
		return apperr.New(apperr.InvalidInput, "command does not match what was confirmed")
	}
	res, err := s.exec(ctx, serverID, rt.cmd("volume", "rm", name))
	if err != nil {
		return err
	}
	if res.Exit != 0 && strings.Contains(string(res.Stderr), "in use") {
		return apperr.New(apperr.CmdFailed, strings.TrimSpace(string(res.Stderr)))
	}
	return checkExit(res)
}
