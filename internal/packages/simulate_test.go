package packages

import (
	"context"
	"slices"
	"strings"
	"testing"

	"davish/internal/audit"
)

// The outputs below are what each manager prints when it is asked to play a
// removal and not make it: the shapes are the managers' own, and the parsing
// has to survive the wrapping, the rules and the chatter around the list.

const aptSimulated = `Reading package lists...
Building dependency tree...
Reading state information...
The following packages were automatically installed and are no longer required:
  libbrotli1 libgdbm6
Use 'apt autoremove' to remove them.
The following packages will be REMOVED:
  libnginx-mod-http-image-filter libnginx-mod-http-xslt-filter nginx nginx-common
  nginx-core
0 upgraded, 0 newly installed, 5 to remove and 3 not upgraded.
Purg nginx-common (1.18.0-6ubuntu14.4 Ubuntu:22.04/jammy-updates [all])
Purg nginx-core (1.18.0-6ubuntu14.4 Ubuntu:22.04/jammy-updates [amd64])
`

const dnfSimulated = `Last metadata expiration check: 0:01:12 ago on Wed Jan  2 12:00:00 2027.
Dependencies resolved.
================================================================================
 Package           Arch     Version              Repository     Size
================================================================================
Removing:
 nginx             x86_64   1:1.24.0-1.fc39      @fedora       1.6 M
 nginx-core        x86_64   1:1.24.0-1.fc39      @fedora        17 k
Removing dependent packages:
 nginx-all-modules x86_64   1:1.24.0-1.fc39      @fedora       6.8 k

Transaction Summary
================================================================================
Remove  3 Packages

Freed space: 1.6 M
Is this ok [y/N]: Operation aborted.
`

const zypperSimulated = `Loading repository data...
Reading installed packages...
Resolving package dependencies...

The following 2 packages are going to be REMOVED:
  nginx nginx-common

2 packages to remove.
After the operation, 2.3 MiB will be freed.
`

const zypperOneSimulated = `Loading repository data...
Reading installed packages...
Resolving package dependencies...

The following package is going to be REMOVED:
  nginx

1 package to remove.
`

const apkSimulated = `(1/2) Purging nginx (1.24.0-r15)
(2/2) Purging nginx-openrc (1.24.0-r15)
OK: 1204 MiB in 312 packages
`

func TestParseRemoval(t *testing.T) {
	tt := []struct {
		name    string
		manager string
		out     string
		want    []string
	}{
		{
			// apt wraps the names and prints the packages it would autoremove
			// under a heading of their own: those stay.
			name:    "apt lists every package, wrapped",
			manager: Apt,
			out:     aptSimulated,
			want: []string{
				"libnginx-mod-http-image-filter", "libnginx-mod-http-xslt-filter",
				"nginx", "nginx-common", "nginx-core",
			},
		},
		{
			// The dependencies are why the dialog exists: they go too, and apt
			// prints them in a section of their own.
			name:    "dnf lists the packages that depend on them",
			manager: Dnf,
			out:     dnfSimulated,
			want:    []string{"nginx", "nginx-core", "nginx-all-modules"},
		},
		{
			name:    "yum reads as dnf",
			manager: Yum,
			out:     dnfSimulated,
			want:    []string{"nginx", "nginx-core", "nginx-all-modules"},
		},
		{
			name:    "zypper lists them on one line",
			manager: Zypper,
			out:     zypperSimulated,
			want:    []string{"nginx", "nginx-common"},
		},
		{
			name:    "zypper says package in the singular for one",
			manager: Zypper,
			out:     zypperOneSimulated,
			want:    []string{"nginx"},
		},
		{
			// apk prints the version with the name; the dialog names packages.
			name:    "apk takes the version off",
			manager: Apk,
			out:     apkSimulated,
			want:    []string{"nginx", "nginx-openrc"},
		},
		{
			name:    "an output with no list says nothing rather than guessing",
			manager: Apt,
			out:     "E: Could not open lock file\n",
			want:    nil,
		},
	}
	for _, c := range tt {
		t.Run(c.name, func(t *testing.T) {
			got := parseRemoval(c.manager, c.out)
			if !slices.Equal(got, c.want) {
				t.Errorf("names = %v; want %v", got, c.want)
			}
		})
	}
}

// A package listed twice, or with an architecture, is one package going.
func TestParseRemovalDropsRepeatsAndArchitectures(t *testing.T) {
	out := `The following packages will be REMOVED:
  nginx:amd64 nginx nginx:amd64
`
	if got := parseRemoval(Apt, out); !slices.Equal(got, []string{"nginx"}) {
		t.Errorf("names = %v; want one nginx", got)
	}
}

func TestSimulationCommand(t *testing.T) {
	tt := []struct {
		manager string
		names   []string
		want    string
	}{
		{Apt, []string{"nginx"}, "apt-get -s remove nginx"},
		{Dnf, []string{"nginx", "curl"}, "dnf remove --assumeno nginx curl"},
		{Yum, []string{"nginx"}, "yum remove --assumeno nginx"},
		{Zypper, []string{"nginx"}, "zypper --non-interactive --dry-run remove nginx"},
		{ZypperDup, []string{"nginx"}, "zypper --non-interactive --dry-run remove nginx"},
		{Apk, []string{"nginx"}, "apk --simulate del nginx"},
		// A name that is not a package name never reaches a shell.
		{Apt, []string{"nginx; rm -rf /"}, ""},
		{Apt, nil, ""},
		{manager: "portage", names: []string{"nginx"}},
	}
	for _, c := range tt {
		got, err := simulationCommand(c.manager, c.names)
		if c.want == "" {
			if err == nil {
				t.Errorf("%s %v = %q; want a refused name or manager", c.manager, c.names, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %v: %v", c.manager, c.names, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s %v = %q; want %q", c.manager, c.names, got, c.want)
		}
	}
}

// A name apt would read as an option is quoted, so the simulation asks about
// that package and not about something else.
func TestSimulationCommandQuotesNames(t *testing.T) {
	got, err := simulationCommand(Apt, []string{"libc++1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "libc++1") || !strings.HasPrefix(got, "apt-get -s remove ") {
		t.Errorf("command = %q; want the name quoted after -s remove", got)
	}
}

// refusal keeps what the host said and drops the chatter above it, so the
// dialog can show the reason rather than a screenful of apt's own notes.
func TestRefusal(t *testing.T) {
	stderr := []byte("Reading package lists...\nE: Could not get lock /var/lib/dpkg/lock\n")
	if got := refusal(nil, stderr); got != "E: Could not get lock /var/lib/dpkg/lock" {
		t.Errorf("why = %q", got)
	}
	if got := refusal([]byte("nothing here\n"), nil); got != "nothing here" {
		t.Errorf("why = %q", got)
	}
}

// simulated stands in for the runner: it keeps the command it was given and
// answers with what the host would have printed.
type simulated struct {
	line string
	res  audit.Result
	err  error
}

func (s *simulated) RunLine(_ context.Context, _, _, line string) (audit.Result, error) {
	s.line = line
	return s.res, s.err
}

// A removal is played before anything is removed, and the dialog is given every
// package it would take away: the named one, and the library that goes with it.
func TestPreviewPlaysTheRemovalAndListsEverything(t *testing.T) {
	run := &simulated{res: audit.Result{Stdout: []byte(aptSimulated)}}
	s := New(run, discardEmitter{})

	got, err := s.Preview(context.Background(), "srv", Apt, OpRemove, []string{"nginx"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Failed {
		t.Fatalf("preview failed: %q", got.Why)
	}
	want := []string{
		"libnginx-mod-http-image-filter", "libnginx-mod-http-xslt-filter",
		"nginx", "nginx-common", "nginx-core",
	}
	if !slices.Equal(got.Packages, want) {
		t.Errorf("packages = %v; want %v", got.Packages, want)
	}
	// The command played is the read-only twin of the one that would run: same
	// manager, same selector, same names.
	if got.Command != "apt-get -s remove nginx" || run.line != got.Command {
		t.Errorf("played %q (command %q); want apt-get -s remove nginx", run.line, got.Command)
	}
}

// A host that cannot say what would go says that, and keeps its own words, so
// the dialog shows what was asked for and does not pretend it is the whole list.
func TestPreviewSaysWhenTheHostCannotTell(t *testing.T) {
	run := &simulated{res: audit.Result{
		Stdout: []byte("E: Could not get lock /var/lib/dpkg/lock-frontend\n"),
		Exit:   100,
	}}
	s := New(run, discardEmitter{})

	got, err := s.Preview(context.Background(), "srv", Apt, OpRemove, []string{"nginx"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Failed || len(got.Packages) != 0 {
		t.Errorf("preview = %+v; want a failure and no guessed names", got)
	}
	if !strings.Contains(got.Why, "Could not get lock") {
		t.Errorf("why = %q; want the host's own words", got.Why)
	}
}

// An output with no list is not an empty list: it is a manager that could not
// say, and a dialog that showed nothing would be saying nothing goes.
func TestPreviewFailsOnAnEmptyAnswer(t *testing.T) {
	run := &simulated{res: audit.Result{Stdout: []byte("")}}
	s := New(run, discardEmitter{})

	got, _ := s.Preview(context.Background(), "srv", Dnf, OpRemove, []string{"nginx"})
	if !got.Failed {
		t.Errorf("preview = %+v; want a failure", got)
	}
}

// Every manager is asked in its own way, and only a removal is played.
func TestPreviewCommands(t *testing.T) {
	tt := []struct {
		manager string
		want    string
	}{
		{Apt, "apt-get -s remove nginx"},
		{Dnf, "dnf remove --assumeno nginx"},
		{Zypper, "zypper --non-interactive --dry-run remove nginx"},
		{Apk, "apk --simulate del nginx"},
	}
	for _, c := range tt {
		run := &simulated{res: audit.Result{Stdout: []byte(apkSimulated)}}
		s := New(run, discardEmitter{})
		if _, err := s.Preview(context.Background(), "srv", c.manager, OpRemove, []string{"nginx"}); err != nil {
			t.Fatalf("%s: %v", c.manager, err)
		}
		if run.line != c.want {
			t.Errorf("%s played %q; want %q", c.manager, run.line, c.want)
		}
	}

	// An install takes nothing away that was not named, so nothing is played.
	run := &simulated{}
	s := New(run, discardEmitter{})
	if got, err := s.Preview(context.Background(), "srv", Apt, OpInstall, []string{"nginx"}); err != nil || run.line != "" {
		t.Errorf("install preview = %+v, %v, ran %q; want nothing played", got, err, run.line)
	}
}
