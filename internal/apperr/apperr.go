// Package apperr defines errors with stable codes that the frontend maps to
// user-facing messages.
package apperr

import (
	"errors"

	"golang.org/x/crypto/ssh"
)

// Code is a stable error identifier shared with the frontend.
type Code string

// Known error codes. Keep in sync with frontend/src/lib/api/errors.ts.
const (
	Internal           Code = "INTERNAL"
	ConnHostKeyChanged Code = "CONN_HOSTKEY_CHANGED"
	// ConnHostKeyOpenSSH: an entry in OpenSSH's known_hosts refuses the key, a
	// different key for the host or one marked @revoked. Davish never writes
	// that file, so there is nothing to replace from the app. A mismatch
	// carries the ssh-keygen -R command on Status.RemoveCommand; a revocation
	// does not.
	ConnHostKeyOpenSSH Code = "CONN_HOSTKEY_OPENSSH"
	ConnAuthFailed     Code = "CONN_AUTH_FAILED"
	ConnHostKeyUnknown Code = "CONN_HOSTKEY_UNKNOWN"
	ConnUnreachable    Code = "CONN_UNREACHABLE"
	ConnSecretMissing  Code = "CONN_SECRET_MISSING"
	// ConnAccessExpired: the Davish Access certificate for this server has
	// expired, or none was received yet (ADR 0051).
	ConnAccessExpired    Code = "CONN_ACCESS_EXPIRED"
	ConnAgentUnavailable Code = "CONN_AGENT_UNAVAILABLE"
	ConnKeyUnreadable    Code = "CONN_KEY_UNREADABLE"
	ConnKeyPPK           Code = "CONN_KEY_PPK"
	ConnPassphraseWrong  Code = "CONN_PASSPHRASE_WRONG"
	ConnNotConnected     Code = "CONN_NOT_CONNECTED"
	// ConnSessionLimit: the connection is up, but the server refused one more
	// session on it (sshd's MaxSessions, 10 by default).
	ConnSessionLimit  Code = "CONN_SESSION_LIMIT"
	ConnControlSocket Code = "CONN_CONTROL_SOCKET"
	// SFTPUnavailable: the server is connected but would not start SFTP,
	// which QNAP QTS ships turned off (#344).
	SFTPUnavailable Code = "SFTP_UNAVAILABLE"
	// SFTPOnly: the server is saved as SFTP-only, so Davish must not run a
	// command or hand out a client that could open a shell (#478).
	SFTPOnly Code = "SFTP_ONLY"
	// SFTPDirNotEmpty: an SFTP-only server cannot delete a folder that
	// still has something in it. Walking the names could follow a link
	// swapped in during the delete.
	SFTPDirNotEmpty Code = "SFTP_DIR_NONEMPTY"
	// RDPUnsupported: this computer has no supported way to open the system
	// Remote Desktop client (macOS, for now).
	RDPUnsupported Code = "RDP_UNSUPPORTED"
	// RDPClientMissing: Linux has no FreeRDP (xfreerdp) on PATH.
	RDPClientMissing Code = "RDP_CLIENT_MISSING"
	// RDPPasswordNeeded: Linux FreeRDP asks for a missing password on stdin.
	// Davish has no terminal to answer, so the launch is refused instead of
	// waiting. Windows Remote Desktop Connection asks in its own window.
	RDPPasswordNeeded Code = "RDP_PASSWORD_NEEDED"
	// WSLUnavailable: this server is a WSL distribution on this computer,
	// but this computer cannot run wsl.exe (not Windows, or WSL is not
	// installed or enabled).
	WSLUnavailable Code = "WSL_UNAVAILABLE"
	// WSLNoSSH: a WSL distribution is reached with wsl.exe and has no sshd,
	// so the apps that need a login cannot work on it: SFTP (Files, editor,
	// transfers), port forwarding and tunnels, and a terminal, which needs
	// a PTY.
	WSLNoSSH Code = "WSL_NO_SSH"
	// WSLDistroMissing: the saved distribution is not one wsl.exe lists any
	// more (it was renamed or unregistered).
	WSLDistroMissing Code = "WSL_DISTRO_MISSING"
	// ConnAgentSignTimeout: the SSH agent did not sign the login in time, for
	// instance because it waits for the person to confirm the key (#168).
	ConnAgentSignTimeout Code = "CONN_AGENT_SIGN_TIMEOUT"
	// ConnAgentSignFailed: the SSH agent was asked to sign the login and did
	// not: it refused, or it closed the connection while waiting (#332).
	ConnAgentSignFailed Code = "CONN_AGENT_SIGN_FAILED"
	// ConnLoginCheckTimeout: the server sent a sign-in link during login
	// (Tailscale SSH's check mode) and the sign-in did not finish in time
	// (#432).
	ConnLoginCheckTimeout Code = "CONN_LOGIN_CHECK_TIMEOUT"
	// ConnProxyUnconfirmed: the server reaches its host through a command
	// that runs on this computer and the user has not confirmed it (ADR 0031).
	ConnProxyUnconfirmed Code = "CONN_PROXY_UNCONFIRMED"
	TermClosed           Code = "TERM_CLOSED"
	FSPermissionDenied   Code = "FS_PERMISSION_DENIED"
	FSExists             Code = "FS_EXISTS"
	FSTooLarge           Code = "FS_TOO_LARGE"
	FSStale              Code = "FS_STALE"
	FSChanged            Code = "FS_CHANGED"
	FSReplaced           Code = "FS_REPLACED"
	FSProtected          Code = "FS_PROTECTED"
	FSSharedFolder       Code = "FS_SHARED_FOLDER"
	CmdNeedsRoot         Code = "CMD_NEEDS_ROOT"
	CmdMissing           Code = "CMD_MISSING"
	CmdTooOld            Code = "CMD_TOO_OLD"
	CmdFailed            Code = "CMD_FAILED"
	CmdTimeout           Code = "CMD_TIMEOUT"
	DockerDown           Code = "DOCKER_DOWN"
	// DockerNoEngine: the docker client is there and answered, but no engine
	// runs where it was asked. A WSL distribution where Docker Desktop's
	// client is the only docker: it works when Desktop has this distribution
	// switched on in its WSL integration, and there is neither a client nor a
	// socket otherwise.
	DockerNoEngine Code = "DOCKER_NO_ENGINE"
	// PackagesBusy: a package change already runs on this host. Two package
	// managers at once fight over dpkg's lock and leave the host half
	// configured.
	PackagesBusy        Code = "PACKAGES_BUSY"
	InvalidInput        Code = "INVALID_INPUT"
	NotFound            Code = "NOT_FOUND"
	StoreCorrupt        Code = "STORE_CORRUPT"
	KeychainUnavailable Code = "KEYCHAIN_UNAVAILABLE"
	AppLocked           Code = "APP_LOCKED"
	LockWrongPassword   Code = "LOCK_WRONG_PASSWORD"
	LockTooManyAttempts Code = "LOCK_TOO_MANY_ATTEMPTS"
	LockBiometricFailed Code = "LOCK_BIOMETRIC_FAILED"
	GitUnsafeOwner      Code = "GIT_UNSAFE_OWNER"
	GitDirty            Code = "GIT_DIRTY"
	PlatformUnsupported Code = "PLATFORM_UNSUPPORTED"
	// DesktopOnly: the binding opens a native dialog or quits the app, which
	// only the desktop app can do (not the phone's headless core).
	DesktopOnly Code = "DESKTOP_ONLY"
	// HandoffTooLarge: the server list for the phone does not fit in one
	// QR code; HandoffBad: a scanned code is not a Davish server list.
	HandoffTooLarge Code = "HANDOFF_TOO_LARGE"
	HandoffBad      Code = "HANDOFF_BAD"
	// A key handoff (ADR 0053) the davish.app relay could not pass.
	KeyxRelayFailed       Code = "KEYX_RELAY_FAILED"
	GitAuthFailed         Code = "GIT_AUTH_FAILED"
	GitNotFastForward     Code = "GIT_NOT_FAST_FORWARD"
	GitNoUpstream         Code = "GIT_NO_UPSTREAM"
	GitRemoteFailed       Code = "GIT_REMOTE_FAILED"
	ShortcutChanged       Code = "SHORTCUT_CHANGED"
	UpdateUnavailable     Code = "UPDATE_UNAVAILABLE"
	UpdateUnsigned        Code = "UPDATE_UNSIGNED"
	UpdateVersionMismatch Code = "UPDATE_VERSION_MISMATCH"
	UpdateBadSignature    Code = "UPDATE_BAD_SIGNATURE"
	UpdateNoWrite         Code = "UPDATE_NO_WRITE"
	UpdateBroken          Code = "UPDATE_BROKEN"
	UpdateDevBuild        Code = "UPDATE_DEV_BUILD"
	UpdateDownloadFailed  Code = "UPDATE_DOWNLOAD_FAILED"
	DBAuthRequired        Code = "DB_AUTH_REQUIRED"
	DBAuthFailed          Code = "DB_AUTH_FAILED"
	DBSystem              Code = "DB_SYSTEM"
	SudoPasswordRequired  Code = "SUDO_PASSWORD_REQUIRED"
	SudoPasswordWrong     Code = "SUDO_PASSWORD_WRONG"
	// Turning password logins off (ADR 0029): the key could not log in
	// before the change, or could not after it, which was then undone.
	SecKeyLoginFailed Code = "SEC_KEY_LOGIN_FAILED"
	SecKeyLoginLost   Code = "SEC_KEY_LOGIN_LOST"
	// Blocking or banning an address that would cut Davish off: too wide a
	// range, or the address Davish connects from.
	SecWouldLockOut Code = "SEC_WOULD_LOCK_OUT"
	// An Ansible inventory in YAML, or a script, which only INI import reads.
	InventoryYAMLUnsupported   Code = "INVENTORY_YAML_UNSUPPORTED"
	InventoryScriptUnsupported Code = "INVENTORY_SCRIPT_UNSUPPORTED"

	// Another app's config that cannot be imported: Tabby's file is encrypted
	// with a vault password, or is from before Tabby 1.0 (version < 3).
	ImportConfigEncrypted Code = "IMPORT_CONFIG_ENCRYPTED"
	ImportConfigOld       Code = "IMPORT_CONFIG_OLD"
	// The file is not in the format the import expects.
	ImportFormatUnknown Code = "IMPORT_FORMAT_UNKNOWN"
	// A Voltius export is encrypted and needs its passphrase, or the
	// passphrase does not open it (or the file is damaged).
	ImportPassphraseNeeded Code = "IMPORT_PASSPHRASE_NEEDED" //nolint:gosec // an error code, not a credential
	ImportPassphraseWrong  Code = "IMPORT_PASSPHRASE_WRONG"  //nolint:gosec // an error code, not a credential
	// The servers were imported, but the passwords brought along with them
	// could not be saved in the keychain (#459).
	ImportPasswordsNotSaved Code = "IMPORT_PASSWORDS_NOT_SAVED" //nolint:gosec // an error code, not a credential

	// A .davish file from a newer Davish than this one (ADR 0041).
	ImportFileNewer Code = "IMPORT_FILE_NEWER"
	// The export passphrase is too short.
	ExportPassphraseWeak Code = "EXPORT_PASSPHRASE_WEAK" //nolint:gosec // an error code, not a credential

	// The server's SSH refuses port forwarding (AllowTcpForwarding no), so
	// Davish cannot reach Ollama through it.
	OllamaNoForwarding Code = "OLLAMA_NO_FORWARDING"
	// Nothing answers at that address on the server, or it stopped answering.
	OllamaUnreachable Code = "OLLAMA_UNREACHABLE"
	// Something answers there, but it is not Ollama's API.
	OllamaNotOllama Code = "OLLAMA_NOT_OLLAMA"
	// Ollama answered with an error; the message is Ollama's own text.
	OllamaFailed Code = "OLLAMA_FAILED"
)

// Error is the only error type allowed to cross into the frontend.
// Message must never contain secrets or key paths.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	cause   error
}

// New creates an Error without an underlying cause.
func New(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Wrap creates an Error that keeps cause for errors.Is/As and logging,
// without exposing it to the frontend.
func Wrap(code Code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, cause: cause}
}

// Session names why a new session on a live connection could not open: the
// server's limit on sessions when it refused the channel (OpenSSH answers
// "open failed" past MaxSessions; some servers say administratively
// prohibited), else a connection that is gone.
func Session(err error) *Error {
	if oe, ok := errors.AsType[*ssh.OpenChannelError](err); ok &&
		(oe.Reason == ssh.ConnectionFailed || oe.Reason == ssh.Prohibited) {
		return Wrap(ConnSessionLimit, "the server allows no more sessions on this connection", err)
	}
	return Wrap(ConnNotConnected, "cannot open a session", err)
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

func (e *Error) Unwrap() error { return e.cause }

// Format converts any error into the payload sent to the frontend. Errors
// that are not *Error become Internal so system details do not leak.
func Format(err error) any {
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	return New(Internal, "internal error")
}
