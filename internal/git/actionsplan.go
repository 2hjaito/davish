package git

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// ActionsPlan is everything the "Deploy on push" dialog shows: the secrets to
// paste once, the exact command that adds the key, and the workflow file.
type ActionsPlan struct {
	Repo string `json:"repo"`
	// Secrets are the five values to paste into the repository's Actions
	// secrets, DAVISH_SSH_KEY first; shown once, kept nowhere by Davish.
	Secrets []ActionsSecret `json:"secrets"`
	// AddCommand appends the key line to the deploy user's authorized_keys.
	AddCommand string `json:"addCommand"`
	// AuthorizedLine is the line AddCommand writes, sent back to add it.
	AuthorizedLine string `json:"authorizedLine"`
	Workflow       string `json:"workflow"`
	// WorkflowPath is where the file goes in the repository on the server.
	WorkflowPath string `json:"workflowPath"`
	// WorkflowExists is set when that file is already there.
	WorkflowExists bool `json:"workflowExists"`
	// Sudo is set when a step runs sudo, which nobody can answer on Actions.
	Sudo       bool   `json:"sudo"`
	SecretsURL string `json:"secretsURL"`
}

// ActionsSecret is one secret to paste.
type ActionsSecret struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// githubRemote reads owner/name from a GitHub remote URL, https or ssh.
var githubRemote = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// GitHubRepo returns owner/name of dir's origin when it is on GitHub.
func (s *Service) GitHubRepo(ctx context.Context, serverID, dir string) (string, error) {
	dir, err := checkDir(dir)
	if err != nil {
		return "", err
	}
	res, err := s.run.RunLine(ctx, serverID, app, shellx.Cmd("git", "-C", dir, "remote", "get-url", "origin").String())
	if err != nil {
		return "", err
	}
	m := githubRemote.FindStringSubmatch(strings.TrimSpace(string(res.Stdout)))
	if res.Exit != 0 || m == nil {
		return "", apperr.New(apperr.InvalidInput, "the repository's origin is not on GitHub")
	}
	return m[1], nil
}

const workflowRel = ".github/workflows/deploy.yml"

// PlanActions makes a fresh key and the workflow for deploying dir from
// GitHub Actions; host, port, user and the known_hosts lines are how Davish
// reaches the server, which the runner uses too. Nothing runs on the server
// but reading whether the workflow file exists.
func (s *Service) PlanActions(ctx context.Context, serverID, dir, branch string, steps []Step, host string, port int, user string, known []string) (ActionsPlan, error) {
	if len(known) == 0 {
		return ActionsPlan{}, apperr.New(apperr.InvalidInput, "Davish has no pinned host key for this server yet: connect to it first")
	}
	repo, err := s.GitHubRepo(ctx, serverID, dir)
	if err != nil {
		return ActionsPlan{}, err
	}
	wf, err := Workflow(WorkflowInput{Branch: branch, Dir: dir, Steps: steps})
	if err != nil {
		return ActionsPlan{}, err
	}
	key, err := NewActionsKey(repo)
	if err != nil {
		return ActionsPlan{}, err
	}
	add, err := AddKeyLine(key.AuthorizedLine)
	if err != nil {
		return ActionsPlan{}, err
	}
	dir, _ = checkDir(dir)
	file := strings.TrimSuffix(dir, "/") + "/" + workflowRel
	res, err := s.run.RunLine(ctx, serverID, app, shellx.Cmd("test", "-e", file).String())
	if err != nil {
		return ActionsPlan{}, err
	}
	sudo := false
	for _, st := range steps {
		if sudoWord.MatchString(st.Command) {
			sudo = true
		}
	}
	return ActionsPlan{
		Repo: repo,
		Secrets: []ActionsSecret{
			{Name: "DAVISH_SSH_KEY", Value: key.Private},
			{Name: "DAVISH_SSH_HOST", Value: host},
			{Name: "DAVISH_SSH_PORT", Value: strconv.Itoa(port)},
			{Name: "DAVISH_SSH_USER", Value: user},
			{Name: "DAVISH_KNOWN_HOSTS", Value: strings.Join(known, "\n")},
		},
		AddCommand: add, AuthorizedLine: key.AuthorizedLine,
		Workflow: wf, WorkflowPath: file, WorkflowExists: res.Exit == 0,
		Sudo: sudo, SecretsURL: "https://github.com/" + repo + "/settings/secrets/actions",
	}, nil
}

// AddActionsKey runs AddKeyLine for line, a line PlanActions made.
func (s *Service) AddActionsKey(ctx context.Context, serverID, line string) error {
	cmd, err := AddKeyLine(line)
	if err != nil {
		return err
	}
	return s.runChecked(ctx, serverID, cmd, nil)
}

// ActionsKeys lists the authorized_keys lines Davish added for repo: what
// RemoveActionsKeys removes.
func (s *Service) ActionsKeys(ctx context.Context, serverID, repo string) ([]string, error) {
	cmd, err := ListKeysLine(repo)
	if err != nil {
		return nil, err
	}
	res, err := s.run.RunLine(ctx, serverID, app, cmd)
	if err != nil {
		return nil, err
	}
	if res.Exit != 0 {
		return nil, apperr.New(apperr.CmdFailed, strings.TrimSpace(string(res.Stderr)))
	}
	var out []string
	for l := range strings.SplitSeq(strings.TrimSpace(string(res.Stdout)), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}

// RemoveActionsKeys removes repo's lines, only if they are still exactly the
// ones the person saw listed (shown); otherwise nothing is removed.
func (s *Service) RemoveActionsKeys(ctx context.Context, serverID, repo string, shown []string) error {
	now, err := s.ActionsKeys(ctx, serverID, repo)
	if err != nil {
		return err
	}
	if strings.Join(now, "\n") != strings.Join(shown, "\n") {
		return apperr.New(apperr.FSStale, "authorized_keys changed since it was listed")
	}
	if len(now) == 0 {
		return nil
	}
	cmd, err := RemoveKeysLine(repo)
	if err != nil {
		return err
	}
	return s.runChecked(ctx, serverID, cmd, nil)
}

// WriteWorkflow writes the workflow into dir's .github/workflows. An existing
// file is replaced only when replace is set, after the person confirmed.
func (s *Service) WriteWorkflow(ctx context.Context, serverID, dir, content string, replace bool) error {
	dir, err := checkDir(dir)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(content, "# Written by Davish") || len(content) > 64<<10 {
		return apperr.New(apperr.InvalidInput, "not a workflow Davish wrote")
	}
	file := strings.TrimSuffix(dir, "/") + "/" + workflowRel
	write := "set -C; "
	if replace {
		write = ""
	}
	cmd := shellx.Cmd("mkdir", "-p", "--", strings.TrimSuffix(dir, "/")+"/.github/workflows").String() + " && { " +
		write + "cat > " + shellx.Quote(file) + "; }"
	res, err := s.run.RunInput(ctx, serverID, app, cmd, []byte(content))
	if err != nil {
		return err
	}
	if res.Exit != 0 {
		if !replace && strings.Contains(string(res.Stderr), "exist") {
			return apperr.New(apperr.FSExists, "the repository already has "+workflowRel)
		}
		return apperr.New(apperr.CmdFailed, strings.TrimSpace(string(res.Stderr)))
	}
	return nil
}

func (s *Service) runChecked(ctx context.Context, serverID, cmd string, stdin []byte) error {
	res, err := s.run.RunInput(ctx, serverID, app, cmd, stdin)
	if err != nil {
		return err
	}
	if res.Exit != 0 {
		return apperr.New(apperr.CmdFailed, strings.TrimSpace(string(res.Stderr)))
	}
	return nil
}
