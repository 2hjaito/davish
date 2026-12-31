package nginx

import (
	"context"
	"errors"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// Root runs a command as root for a user who is not (sudo.Keeper).
type Root interface {
	Run(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
}

// UseRoot lets what the server refuses for lack of root run again as root
// through r (ADR 0018). certbot stays in a terminal: it may ask questions.
func (s *Service) UseRoot(r Root) { s.root = r }

// asRoot runs line again as root after the server refused it. ok is false
// when there is no way to root, so the caller keeps its own answer and the
// UI offers a terminal; err is sudo's, such as SUDO_PASSWORD_REQUIRED for
// the UI to ask.
func (s *Service) asRoot(ctx context.Context, serverID, line string) (res audit.Result, ok bool, err error) {
	if s.root == nil {
		return audit.Result{}, false, nil
	}
	res, err = s.root.Run(ctx, serverID, app, line, nil)
	if codeOf(err) == apperr.CmdNeedsRoot {
		return res, false, nil
	}
	return res, err == nil, err
}

// ArgsRoot runs one command as root without a shell around it
// (sudo.Keeper.RunArgs), so a sudoers rule naming that command matches.
type ArgsRoot interface {
	RunArgs(ctx context.Context, serverID, app string, args []string, stdin []byte) (audit.Result, error)
}

// asRootArgs is asRoot for one command, handed to sudo as it is when the
// root runner can: an account the Users app allowed "nginx -t" and
// "systemctl reload nginx.service" (ADR 0057) can then use these buttons.
func (s *Service) asRootArgs(ctx context.Context, serverID string, args []string) (res audit.Result, ok bool, err error) {
	r, can := s.root.(ArgsRoot)
	if !can {
		return s.asRoot(ctx, serverID, shellx.Cmd(args[0], args[1:]...).String())
	}
	res, err = r.RunArgs(ctx, serverID, app, args, nil)
	if codeOf(err) == apperr.CmdNeedsRoot {
		return res, false, nil
	}
	return res, err == nil, err
}

func codeOf(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
