package git

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	_ "embed"
	"encoding/pem"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Deploying from GitHub Actions on push (ADR 0012, M32): Davish makes a key
// pair in memory, adds its public half to the deploy user's authorized_keys
// with restrict and a comment naming the repo, and writes a workflow that
// reaches the server with ssh only. The person pastes the secrets into the
// repository's settings; Davish keeps none of them.

// repoName is a GitHub owner/name.
var repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)

// authorizedKeys is the deploy user's file, as a shell word: $HOME is
// expanded by the shell on the server.
const authorizedKeys = `"$HOME/.ssh/authorized_keys"`

// ActionsKey is a fresh key for one repository. Private is shown once and
// stored nowhere by Davish.
type ActionsKey struct {
	Private        string `json:"private"`
	AuthorizedLine string `json:"authorizedLine"`
	Comment        string `json:"comment"`
}

// ActionsComment is the comment that marks the repository's key line in
// authorized_keys: what adding writes and what listing and removing match.
func ActionsComment(repo string) (string, error) {
	if !repoName.MatchString(repo) || strings.Contains(repo, "..") {
		return "", apperr.New(apperr.InvalidInput, "a GitHub repository is owner/name")
	}
	return "davish-actions:" + repo, nil
}

// NewActionsKey makes an ed25519 pair in memory for repo.
func NewActionsKey(repo string) (ActionsKey, error) {
	comment, err := ActionsComment(repo)
	if err != nil {
		return ActionsKey{}, err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return ActionsKey{}, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return ActionsKey{}, err
	}
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return ActionsKey{}, err
	}
	line := "restrict " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " " + comment
	return ActionsKey{Private: string(pem.EncodeToMemory(block)), AuthorizedLine: line, Comment: comment}, nil
}

// AddKeyLine appends line to the deploy user's authorized_keys, making the
// folder and file this user's only if they are missing. A file that is a
// link is refused: the line would land wherever it points.
func AddKeyLine(line string) (string, error) {
	return addKeyLine(authorizedKeys, line)
}

func addKeyLine(file, line string) (string, error) {
	if !strings.HasPrefix(line, "restrict ssh-ed25519 ") || strings.ContainsAny(line, "\n\r\x00'") {
		return "", apperr.New(apperr.InvalidInput, "not a key line Davish made")
	}
	return `umask 077 && mkdir -p "$HOME/.ssh" && { [ ! -L ` + file + ` ] || { echo 'authorized_keys is a link' >&2; exit 3; }; } && ` +
		shellx.Cmd("printf", "%s\\n", line).String() + ` >> ` + file, nil
}

// keySelector is the awk test both listing and removing use: the line's last
// field is exactly the comment, so davish-actions:o/app-old is not
// davish-actions:o/app.
const keySelector = `$NF == c`

// ListKeysLine prints the authorized_keys lines Davish added for repo, with
// their numbers: what RemoveKeysLine would remove.
func ListKeysLine(repo string) (string, error) { return listKeysLine(authorizedKeys, repo) }

func listKeysLine(file, repo string) (string, error) {
	comment, err := ActionsComment(repo)
	if err != nil {
		return "", err
	}
	return `[ ! -e ` + file + ` ] || awk -v c=` + shellx.Quote(comment) + ` ` + shellx.Quote(keySelector+` { print NR ": " $0 }`) + ` ` + file, nil
}

// RemoveKeysLine removes those lines. It writes the kept lines back into the
// same file (its owner, mode and inode stay), and refuses a file that is a
// link.
func RemoveKeysLine(repo string) (string, error) { return removeKeysLine(authorizedKeys, repo) }

func removeKeysLine(file, repo string) (string, error) {
	comment, err := ActionsComment(repo)
	if err != nil {
		return "", err
	}
	tmp := `"$HOME/.ssh/.davish-authorized_keys.$$"`
	return `{ [ ! -L ` + file + ` ] || { echo 'authorized_keys is a link' >&2; exit 3; }; } && umask 077 && ` +
		`awk -v c=` + shellx.Quote(comment) + ` ` + shellx.Quote(`!(`+keySelector+`)`) + ` ` + file + ` > ` + tmp +
		` && cat ` + tmp + ` > ` + file + ` ; s=$?; rm -f ` + tmp + `; exit $s`, nil
}

// WorkflowInput is what the workflow needs: the branch that deploys, the
// folder of the app on the server and the steps of its recipe.
type WorkflowInput struct {
	Branch string `json:"branch"`
	Dir    string `json:"dir"`
	Steps  []Step `json:"steps"`
}

//go:embed deploy.yml.tmpl
var workflowTmpl string

var workflowT = template.Must(template.New("deploy.yml").Parse(workflowTmpl))

// workflowBranch is a git branch that can sit in YAML unquoted.
var workflowBranch = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)

// heredocEnd ends the script sent to the server; no step may be this line.
const heredocEnd = "DAVISH_DEPLOY_END"

// Workflow writes .github/workflows/deploy.yml: on a push to Branch (or by
// hand) the runner reaches the server with ssh only, the host key checked
// against DAVISH_KNOWN_HOSTS, and runs the steps in Dir, stopping at the
// first that fails. It sends no secret anywhere else and uses no action.
func Workflow(in WorkflowInput) (string, error) {
	if !validBranch(in.Branch) || !workflowBranch.MatchString(in.Branch) || strings.Contains(in.Branch, "..") {
		return "", apperr.New(apperr.InvalidInput, "not a branch name")
	}
	dir, err := checkDir(in.Dir)
	if err != nil {
		return "", err
	}
	var steps []string
	for _, s := range in.Steps {
		c := strings.TrimSpace(s.Command)
		if c == "" || strings.HasPrefix(c, "#") {
			continue
		}
		if strings.ContainsAny(c, "\n\r\x00") || c == heredocEnd {
			return "", apperr.New(apperr.InvalidInput, "a step is one line")
		}
		// GitHub evaluates ${{ … }} anywhere in a workflow before the
		// shell sees it: a step holding one could print a secret.
		if strings.Contains(c, "${{") {
			return "", apperr.New(apperr.InvalidInput, "a step cannot hold ${{ … }}, which GitHub evaluates")
		}
		steps = append(steps, c)
	}
	if len(steps) == 0 {
		return "", apperr.New(apperr.InvalidInput, "the recipe has no steps")
	}
	var b bytes.Buffer
	err = workflowT.Execute(&b, map[string]any{
		"Branch": in.Branch,
		"Cd":     shellx.Cmd("cd", "--", dir).String(),
		"Steps":  steps,
		"End":    heredocEnd,
		"Count":  strconv.Itoa(len(steps)),
	})
	return b.String(), err
}
