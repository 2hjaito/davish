package database

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

// PostgreSQL in a container (#676): when the server has no postgres system
// user and runs exactly one container from the official postgres image (or
// PostGIS, built on it), psql runs inside that container through docker
// exec, as the container's POSTGRES_USER. The official image trusts local
// connections inside the container, so there is no password to ask for or
// to keep. Davish only reads there for now: no dump, restore, new database
// or drop.

// pgContainerProbe prints HOSTUSER when the server has a postgres system
// user (a package install: the usual ways in apply), else DOCKER and one
// "name<TAB>image" line per running container, when docker answers the
// user as the Docker app reaches it (no sudo). It only reads.
const pgContainerProbe = `getent passwd postgres >/dev/null 2>&1 && { echo HOSTUSER; exit 0; }; ` +
	`out=$(docker ps --format '{{.Names}}\t{{.Image}}' 2>/dev/null) && { echo DOCKER; printf '%s\n' "$out"; }; exit 0`

// pgImage is an image taken for PostgreSQL: postgres or postgis/postgis,
// from any registry, with any tag or digest. Images that set up their own
// logins (bitnami/postgresql and the like) are left out on purpose.
var pgImage = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+(?::[0-9]+)?/)*(?:postgres|postgis)(?::[A-Za-z0-9._-]+)?(?:@sha256:[0-9a-f]{64})?$`)

// containerName is what Docker allows in a container's name.
var containerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// pgUser is a role name Davish passes on as PGUSER.
var pgUser = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,62}$`)

// parsePGContainers reads pgContainerProbe's answer: the docker command
// and the PostgreSQL containers it runs. via is nil when the server has a
// postgres user or docker did not answer.
func parsePGContainers(out string) (via []string, names []string) {
	for l := range strings.Lines(out) {
		l = strings.TrimRight(l, "\r\n")
		switch {
		case l == "HOSTUSER":
			return nil, nil
		case l == "DOCKER":
			via = []string{"docker"}
		case via != nil:
			name, image, ok := strings.Cut(l, "\t")
			if ok && containerName.MatchString(name) && pgImage.MatchString(image) {
				names = append(names, name)
			}
		}
	}
	if via == nil {
		return nil, nil
	}
	return via, names
}

// containerWay finds the way in to PostgreSQL in a container, or nil when
// there is none to take: the server has a postgres user, no docker answers,
// or not exactly one PostgreSQL container runs (with two, Davish does not
// pick one for the person).
func (s *Service) containerWay(ctx context.Context, serverID string) []string {
	res, err := s.run.RunInput(ctx, serverID, app, pgContainerProbe, nil)
	if err != nil || res.Exit != 0 {
		return nil
	}
	via, names := parsePGContainers(string(res.Stdout))
	if len(names) != 1 {
		return nil
	}
	name := names[0]
	user := "postgres"
	res, err = s.run.RunInput(ctx, serverID, app, withPrefix(via, "exec", name, "printenv", "POSTGRES_USER"), nil)
	if err != nil {
		return nil
	}
	if u := strings.TrimSpace(string(res.Stdout)); res.Exit == 0 && u != "" {
		user = u
	}
	if !pgUser.MatchString(user) {
		return nil
	}
	return append(slices.Clone(via), "exec", "-i", "-e", "PGUSER="+user, name)
}

// containerOf names the container a way in runs in; "" for the others.
func containerOf(p []string) string {
	i := slices.Index(p, "exec")
	if i < 1 || p[i-1] != "docker" || len(p) < i+2 {
		return ""
	}
	return p[len(p)-1]
}

// containerClient opens psql in the container for a terminal: the same
// docker exec, with a terminal.
func containerClient(p []string) string {
	q := slices.Clone(p)
	if i := slices.Index(q, "-i"); i >= 0 {
		q[i] = "-it"
	}
	return withPrefix(q, "psql")
}
