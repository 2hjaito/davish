package packages

import (
	"context"
	"testing"

	"davish/internal/audit"
)

func TestPlanSetup(t *testing.T) {
	tests := []struct {
		m, tool string
		want    string
	}{
		{Apt, ToolDocker, `sudo apt-get update && sudo apt-get install docker.io && { sudo apt-get install docker-compose-v2 || sudo apt-get install docker-compose || true; } && sudo systemctl enable --now docker && sudo usermod -aG docker "$USER"`},
		{Dnf, ToolDocker, `sudo dnf install moby-engine && { sudo dnf install docker-compose || true; } && sudo systemctl enable --now docker && sudo usermod -aG docker "$USER"`},
		{Yum, ToolDocker, `sudo yum install docker && sudo systemctl enable --now docker && sudo usermod -aG docker "$USER"`},
		{Apk, ToolDocker, `sudo apk update && sudo apk add docker && { sudo apk add docker-cli-compose || true; } && sudo rc-update add docker && sudo rc-service docker start && sudo addgroup "$USER" docker`},

		{Apt, ToolNginx, "sudo apt-get update && sudo apt-get install nginx && sudo systemctl enable --now nginx"},
		{Dnf, ToolNginx, "sudo dnf install nginx && sudo systemctl enable --now nginx"},
		{Yum, ToolNginx, "sudo yum install nginx && sudo systemctl enable --now nginx"},
		{Apk, ToolNginx, "sudo apk update && sudo apk add nginx && sudo rc-update add nginx && sudo rc-service nginx start"},

		{Apt, ToolGit, "sudo apt-get update && sudo apt-get install git"},
		{Dnf, ToolGit, "sudo dnf install git"},
		{Yum, ToolGit, "sudo yum install git"},
		{Apk, ToolGit, "sudo apk update && sudo apk add git"},

		{Apt, ToolMariaDB, "sudo apt-get update && sudo apt-get install mariadb-server && sudo systemctl enable --now mariadb"},
		{Dnf, ToolMariaDB, "sudo dnf install mariadb-server && sudo systemctl enable --now mariadb"},
		{Yum, ToolMariaDB, "sudo yum install mariadb-server && sudo systemctl enable --now mariadb"},
		{Apk, ToolMariaDB, "sudo apk update && sudo apk add mariadb mariadb-client && sudo rc-service mariadb setup && sudo rc-update add mariadb && sudo rc-service mariadb start"},

		{Apt, ToolPostgres, "sudo apt-get update && sudo apt-get install postgresql && sudo systemctl enable --now postgresql"},
		{Dnf, ToolPostgres, "sudo dnf install postgresql-server && sudo postgresql-setup --initdb && sudo systemctl enable --now postgresql"},
		{Yum, ToolPostgres, "sudo yum install postgresql-server && sudo postgresql-setup --initdb && sudo systemctl enable --now postgresql"},
		{Apk, ToolPostgres, "sudo apk update && sudo apk add postgresql && sudo rc-update add postgresql && sudo rc-service postgresql start"},

		{Apt, ToolCertbot, "sudo apt-get update && sudo apt-get install certbot python3-certbot-nginx"},
		{Dnf, ToolCertbot, "sudo dnf install certbot python3-certbot-nginx && sudo systemctl enable --now certbot-renew.timer"},
		{Yum, ToolCertbot, "sudo yum install certbot python3-certbot-nginx && sudo systemctl enable --now certbot-renew.timer"},
		{Apk, ToolCertbot, "sudo apk update && sudo apk add certbot certbot-nginx"},

		{Apt, ToolSQLite, "sudo apt-get update && sudo apt-get install sqlite3"},
		{Dnf, ToolSQLite, "sudo dnf install sqlite"},
		{Yum, ToolSQLite, "sudo yum install sqlite"},
		{Apk, ToolSQLite, "sudo apk update && sudo apk add sqlite"},

		{Apt, ToolSmart, "sudo apt-get update && sudo apt-get install smartmontools"},
		{Dnf, ToolSmart, "sudo dnf install smartmontools"},
		{Yum, ToolSmart, "sudo yum install smartmontools"},
		{Apk, ToolSmart, "sudo apk update && sudo apk add smartmontools"},
	}
	for _, tt := range tests {
		got, err := PlanSetup(tt.m, tt.tool, false)
		if err != nil || got.Command != tt.want {
			t.Errorf("%s %s = %q, %v; want %q", tt.m, tt.tool, got.Command, err, tt.want)
		}
		if got.Tool != tt.tool || got.Manager != tt.m || got.Relogin != (tt.tool == ToolDocker) {
			t.Errorf("%s %s = %+v", tt.m, tt.tool, got)
		}
	}
}

// A login that is already root takes no sudo in any step, and no docker group.
func TestPlanSetupAsRoot(t *testing.T) {
	tests := []struct {
		m, tool string
		want    string
	}{
		{Apt, ToolDocker, "apt-get update && apt-get install docker.io && { apt-get install docker-compose-v2 || apt-get install docker-compose || true; } && systemctl enable --now docker"},
		{Apk, ToolDocker, "apk update && apk add docker && { apk add docker-cli-compose || true; } && rc-update add docker && rc-service docker start"},
		{Dnf, ToolPostgres, "dnf install postgresql-server && postgresql-setup --initdb && systemctl enable --now postgresql"},
		{Apt, ToolNginx, "apt-get update && apt-get install nginx && systemctl enable --now nginx"},
	}
	for _, tt := range tests {
		got, err := PlanSetup(tt.m, tt.tool, true)
		if err != nil || got.Command != tt.want || got.Relogin {
			t.Errorf("%s %s = %+v, %v; want %q", tt.m, tt.tool, got, err, tt.want)
		}
	}
}

func TestPlanSetupUnknown(t *testing.T) {
	got, err := PlanSetup("pacman", ToolNginx, false)
	if err != nil || got.Command != "" || got.Manager != "pacman" {
		t.Errorf("unknown manager = %+v, %v", got, err)
	}
	got, err = PlanSetup("", ToolDocker, false)
	if err != nil || got.Command != "" || got.Relogin {
		t.Errorf("no manager = %+v, %v", got, err)
	}
	if got, err := PlanSetup(Apt, "rm -rf /", false); err == nil {
		t.Errorf("unknown tool planned %+v", got)
	}
}

// fakeRunner answers each command in turn.
type fakeRunner struct {
	outs  []string
	calls int
}

func (f *fakeRunner) RunLine(context.Context, string, string, string) (audit.Result, error) {
	out := ""
	if f.calls < len(f.outs) {
		out = f.outs[f.calls]
	}
	f.calls++
	return audit.Result{Stdout: []byte(out)}, nil
}

func TestServiceSetup(t *testing.T) {
	run := &fakeRunner{outs: []string{"dnf\n", "1000\ndeploy wheel\n"}}
	s := New(run, nil)
	got, err := s.Setup(context.Background(), "srv", ToolGit)
	if err != nil || got.Command != "sudo dnf install git" || !got.CanInstall || got.Installed {
		t.Errorf("setup = %+v, %v", got, err)
	}
	if _, err := s.Setup(context.Background(), "srv", "nope"); err == nil || run.calls != 2 {
		t.Errorf("unknown tool: err %v, %d calls", err, run.calls)
	}
	run = &fakeRunner{outs: []string{"apt\n", "1000\ndeploy\n" + installedMark + "\n"}}
	if got, err := New(run, nil).Setup(context.Background(), "srv", ToolCertbot); err != nil || !got.Installed || got.CanInstall {
		t.Errorf("installed = %+v, %v", got, err)
	}
	run = &fakeRunner{outs: []string{"apt-get\n", "0\nroot\n"}}
	if got, err := New(run, nil).Setup(context.Background(), "srv", ToolGit); err != nil || got.Command != "apt-get update && apt-get install git" || !got.CanInstall {
		t.Errorf("as root = %+v, %v", got, err)
	}
	// No command to run: the user cannot install it through Davish, but
	// it may be there already.
	run = &fakeRunner{outs: []string{"\n", "0\nroot\n" + installedMark + "\n"}}
	if got, err := New(run, nil).Setup(context.Background(), "srv", ToolGit); err != nil || got.CanInstall || !got.Installed {
		t.Errorf("no manager = %+v, %v", got, err)
	}
}

func TestParsePriv(t *testing.T) {
	tests := []struct {
		out  string
		want bool
	}{
		{"0\nroot\n", true},
		{"1000\ndeploy sudo docker\n", true},
		{"1000\ndeploy wheel\n", true},
		{"1000\ndeploy admin\n", true},
		{"1000\ndeploy\nsudo-ok\n", true},
		{"1000\ndeploy www-data sudoers\n", false},
		{"1000\ndeploy\n", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := parsePriv([]byte(tt.out)); got != tt.want {
			t.Errorf("%q = %v, want %v", tt.out, got, tt.want)
		}
	}
}
