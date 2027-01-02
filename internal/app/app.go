// Package app is the thin facade bound to the Wails runtime. It only
// receives parameters, calls services and returns results.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/ssh"

	"davish/internal/access"
	"davish/internal/apperr"
	"davish/internal/applog"
	"davish/internal/assistant"
	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/cron"
	"davish/internal/database"
	"davish/internal/diag"
	"davish/internal/disk"
	"davish/internal/docker"
	"davish/internal/fleet"
	"davish/internal/fs"
	"davish/internal/git"
	"davish/internal/keybindings"
	"davish/internal/keyfile"
	"davish/internal/keyx"
	"davish/internal/localmon"
	"davish/internal/lock"
	"davish/internal/logs"
	"davish/internal/mcp"
	"davish/internal/media"
	"davish/internal/nginx"
	"davish/internal/notify"
	"davish/internal/ollama"
	"davish/internal/packages"
	"davish/internal/ports"
	"davish/internal/security"
	"davish/internal/shortcut"
	"davish/internal/sshkeys"
	"davish/internal/store"
	"davish/internal/sudo"
	"davish/internal/svc"
	davsync "davish/internal/sync"
	"davish/internal/sync/engine"
	"davish/internal/sysmon"
	"davish/internal/term"
	"davish/internal/transfer"
	"davish/internal/update"
	"davish/internal/users"
	"davish/internal/wallpaper"
)

// App is bound to the frontend; every exported method becomes a binding.
type App struct {
	ctx context.Context
	// wails is the runtime context for events from background goroutines;
	// nil until Startup, and EventsEmit aborts the process on any other ctx.
	wails atomic.Pointer[context.Context]
	// link is a davish:// link waiting for the frontend (deeplink.go).
	linkMu sync.Mutex
	link   string

	// keyring holds the secrets: the OS keychain, or the phone's (Options).
	keyring store.Keyring
	// events replaces the Wails events when set (Options.Events).
	events func(name string, payload any)
	// dialogs replaces the native file dialogs when set (Options.Dialogs).
	dialogs Dialogs
	// device names this device for davish.app (Options.DeviceName).
	device string

	// location is where the data lives: the config folder or a portable one.
	location store.Location

	store       *store.Store
	settings    *store.Settings
	wallpaper   *wallpaper.Store
	keybindings *keybindings.Store
	secrets     *store.Secrets
	conns       *conn.Manager
	// hostKeys are the keys Davish pinned, read for the Actions known_hosts.
	hostKeys  *conn.HostKeys
	terms     *term.Service
	sysmon    *sysmon.Service
	files     *fs.Service
	media     *media.Server
	transfers *transfer.Service
	audit     *audit.Log
	shortcuts *shortcut.Service
	services  *svc.Service
	sudo      *sudo.Keeper
	docker    *docker.Service
	logs      *logs.Service
	logSearch *logs.Searcher
	cron      *cron.Service
	nginx     *nginx.Service
	lock      *lock.Service
	keys      *sshkeys.Service
	packages  *packages.Service
	notify    *notify.Service
	fleet     *fleet.Service
	git       *git.Service
	databases *database.Service
	ollama    *ollama.Service
	ports     *ports.Lister
	tunnels   *ports.Tunnels
	browser   *ports.Browser
	disk      *disk.Service
	security  *security.Service
	// access is Davish Access: certificates for time-limited logins (ADR 0051).
	access  *access.Service
	users   *users.Service
	updates *update.Service
	diag    *diag.Service
	// sync is the davish.app sign-in; idle unless sync is turned on.
	sync     *davsync.Auth
	keyx     *keyx.Service
	keyxOnce sync.Once
	// keyfiles counts wrong codes per sealed key file this session.
	keyfiles keyfile.Opener
	// syncKeys turns sync on and unlocks it on this computer.
	syncKeys *davsync.Keys
	// syncLink links this computer with the account the first time.
	syncLink *davsync.Linking
	// syncer runs the background engine once this computer can sync.
	syncer *davsync.Syncer
	// mcp serves read-only tools to the user's AI agent (ADR 0048).
	mcp *mcp.Controller
	// assistant runs the Assistant app's agent (ADR 0049).
	assistant *assistant.Manager
	// logFile is the app log, nil when it could not be opened.
	logFile *applog.Writer
	log     *slog.Logger
	// keychainWarn logs an unreadable keychain once, not on every list.
	keychainWarn sync.Once
	version      string
	// webviewGPU is the Linux webview's GPU policy, empty elsewhere.
	webviewGPU string
}

// lockOptions adds what seals the saved passwords to the lock's options. The
// lock calls ServerIDs with its mutex held, so it reads the server store and
// never the lock.
func lockOptions(st *store.Store, secrets *store.Secrets, o lock.Options) lock.Options {
	o.Sealer = secrets
	o.ServerIDs = func() ([]string, error) {
		servers, err := st.Servers(context.Background())
		if err != nil {
			return nil, err
		}
		ids := make([]string, len(servers))
		for i, s := range servers {
			ids[i] = s.ID
		}
		// The saved credentials' secrets are sealed like the servers'
		// (ADR 0045).
		creds, err := st.CredentialSecretIDs(context.Background())
		if err != nil {
			return nil, err
		}
		return append(ids, creds...), nil
	}
	return o
}

// Options are what differs between the desktop app and the phone's headless
// core (cmd/mobilecore, ADR 0050). The zero value is the desktop.
type Options struct {
	// Keyring holds the secrets; nil is the OS keychain (go-keyring), which
	// does not exist on a phone.
	Keyring store.Keyring
	// Biometric unlocks the app lock; nil is Touch ID on macOS, none elsewhere.
	Biometric lock.Biometric
	// Events receives every event the services emit; nil sends them to the
	// Wails webview once Startup ran.
	Events func(name string, payload any)
	// DeviceName is how this device appears in the davish.app device list;
	// empty is the host name (deviceName).
	DeviceName string
	// NoSelfUpdate is set in a build an app store updates (F-Droid): it
	// never asks GitHub for a new version nor downloads one.
	NoSelfUpdate bool
	// Dialogs replaces the native file dialogs, which need a window.
	Dialogs Dialogs
	// DownloadDir is where the Files app saves; empty is ~/Downloads.
	DownloadDir string
}

// New wires the services with their config under os.UserConfigDir()/davish,
// or in the portable folder next to the executable (store.Locate).
func New(version string) (*App, error) {
	return NewWithOptions(version, Options{})
}

// NewWithOptions is New with the keychain, biometric unlock and event sink
// replaced, for an App that runs without Wails. A plain function, so Wails
// does not bind it.
func NewWithOptions(version string, opts Options) (*App, error) {
	if opts.Keyring == nil {
		opts.Keyring = store.OSKeyring{}
	}
	if opts.Biometric == nil {
		opts.Biometric = lock.NewBiometric()
	}
	loc, err := store.Locate()
	if err != nil {
		return nil, err
	}
	dir := loc.Dir
	// The lock's marker goes with the keychain that holds its password, so it
	// stays on this computer even when the data travels in a portable folder.
	markerDir := dir
	if loc.Portable {
		if markerDir, err = store.LocalDir(); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(markerDir, 0o700); err != nil {
			return nil, fmt.Errorf("create config dir: %w", err)
		}
	}
	a := &App{ctx: context.Background(), version: version, location: loc, keyring: opts.Keyring, events: opts.Events, dialogs: opts.Dialogs, device: opts.DeviceName}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if logDir, err := applog.DefaultDir(); err == nil {
		if w, err := applog.Open(logDir); err == nil {
			a.logFile, log = w, applog.New(w)
		}
	}
	a.log = log
	log.Info("davish started", "version", version, "os", goruntime.GOOS, "arch", goruntime.GOARCH, "portable", loc.Portable)
	a.secrets = store.NewSecrets(a.keyring)
	a.store = store.New(dir, a.secrets)
	a.lock = lock.New(a.keyring, opts.Biometric, emitter{a}, log,
		func() error {
			a.databases.ForgetLogins()
			return a.store.ForgetSecrets(context.Background())
		}, lockOptions(a.store, a.secrets, lock.Options{EndSessions: a.endSessions, MarkerPath: filepath.Join(markerDir, "lock.on")}))
	a.settings = store.NewSettings(dir, log)
	a.wallpaper = wallpaper.New(dir)
	a.keybindings = keybindings.New(dir)
	// OpenSSH's files are read-only second sources for host keys.
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	hostKeys := conn.NewHostKeys(filepath.Join(dir, "known_hosts"), opensshKnownHosts(goruntime.GOOS, home)...)
	hostKeys.LogTo(log)
	a.hostKeys = hostKeys
	a.conns = conn.NewManager(a.store, a.secrets, hostKeys, emitter{a}, log, conn.Options{
		AccessSigner: func(s conn.SecretSource, id string, now time.Time) (ssh.Signer, error) {
			return access.Signer(s, id, now)
		},
		Ready: func(id, distro string) { a.syncer.Used(id, distro) },
	})
	a.terms = term.New(a.conns, emitter{a}, log)
	a.sysmon = sysmon.New(a.conns, emitter{a}, log, sysmon.Options{Local: localmon.New()})
	a.audit = audit.New(emitter{a})
	runner := audit.NewRunner(a.conns, a.audit)
	runner.LogTo(log)
	a.files = fs.New(a.conns, runner, log)
	a.media = media.New(a.conns, a.lock, log)
	// The emitter passes it every event, so it forgets a password when the
	// session ends.
	a.sudo = sudo.New(runner)
	a.files.UseRoot(a.sudo)
	a.services = svc.New(runner)
	a.services.UseRoot(a.sudo)
	a.docker = docker.New(runner)
	a.docker.UseConns(a.conns)
	a.docker.UseRoot(a.sudo)
	a.cron = cron.New(runner, a.conns)
	a.cron.UseRoot(a.sudo)
	a.nginx = nginx.New(runner, a.conns, emitter{a})
	a.nginx.UseRoot(a.sudo)
	a.nginx.UseEngine(a.docker)
	a.keys = sshkeys.New(a.conns, runner)
	a.packages = packages.New(runner, emitter{a})
	a.notify = notify.New(a.conns, runner)
	a.fleet = fleet.New(a.terms, a.audit, emitter{a}, log)
	a.git = git.New(runner)
	a.shortcuts = shortcut.New(a.files, a.audit)
	a.databases = database.New(runner)
	a.databases.UseReveal(a.reveal)
	a.databases.UseRoot(a.sudo)
	a.databases.UseLogins(a.secrets)
	a.databases.UseServerFiles(a.files)
	a.ollama = ollama.New(a.conns, runner, a.audit, emitter{a}, ollama.Options{})
	a.ollama.UseRoot(a.sudo)
	// The app replaced by the last update is no longer needed. A phone app
	// is updated by the OS, and its executable is the system's app_process.
	if goruntime.GOOS != "android" && goruntime.GOOS != "ios" {
		update.Cleanup(goruntime.GOOS, os.Executable)
	}
	upd := update.Options{Off: opts.NoSelfUpdate}
	if goruntime.GOOS == "android" {
		// The phone's shell opens Android's installer on the verified APK
		// (frontend/src/mobile, the DavishCore plugin's installApk).
		upd.Handoff = func(path string) error {
			emitter{a}.Emit("update:install", path)
			return nil
		}
	}
	a.updates = update.New(version, emitter{a}, log, upd)
	a.ports = ports.NewLister(runner)
	a.ports.UseRoot(a.sudo)
	a.disk = disk.New(runner, a.files)
	a.disk.UseRoot(a.sudo)
	a.security = security.New(runner)
	a.security.UseRoot(a.sudo)
	a.security.UseKeys(a.conns)
	if a.access, err = access.NewService(a.sudo, a.conns, a.keyring, a.secrets, a.store, hostKeys, opts.Biometric, filepath.Join(dir, "access.json")); err != nil {
		return nil, err
	}
	a.users = users.New(a.sudo)
	a.users.UsePlain(runner)
	a.diag = diag.New(runner, a.conns)
	a.tunnels = ports.NewTunnels(a.conns, emitter{a}, log)
	a.browser = ports.NewBrowser(a.conns, log)
	a.logs = logs.New(a.conns, a.audit, emitter{a}, log)
	a.logs.UseRoot(a.sudo)
	a.logSearch = logs.NewSearcher(runner)
	if a.transfers, err = transfer.New(a.conns, emitter{a}, log, transfer.Options{DownloadDir: opts.DownloadDir, Reveal: a.reveal}); err != nil {
		return nil, err
	}
	a.sync = a.newSyncAuth()
	a.access.UseMailbox(accessMailbox{davsync.NewMailbox(a.sync)})
	a.syncKeys = davsync.NewKeys(a.sync)
	a.syncLink = davsync.NewLinking(davsync.LinkingConfig{
		Auth: a.sync, Keys: a.syncKeys, Dir: dir,
		Store: a.store, Settings: a.settings, Secrets: a.secrets, Log: log,
	})
	a.syncer = davsync.NewSyncer(davsync.SyncerConfig{
		Auth: a.sync, Keys: a.syncKeys, Dir: dir, Store: a.store, Settings: a.settings, Secrets: a.secrets, Log: log,
		Emit:    func(s engine.Status) { emitter{a}.Emit("sync:engine", s) },
		Deleted: func(d []engine.Deletion) { emitter{a}.Emit("sync:deleted", d) },
	})
	a.mcp = a.newMCP(dir, runner)
	a.assistant = a.newAssistant(dir)
	return a, nil
}

// Startup is called by Wails once the webview is ready.
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	a.wails.Store(&ctx)
	a.lock.Watch(ctx)
	a.watchAccess(ctx)
}

// StartHeadless is Startup for an App that runs without Wails, such as the
// phone's core: ctx carries no webview, so the bindings that open native
// dialogs or quit answer DESKTOP_ONLY. A plain function, so Wails does not
// bind it.
func StartHeadless(ctx context.Context, a *App) {
	a.ctx = ctx
	a.lock.Watch(ctx)
	a.watchAccess(ctx)
}

// desktop is the Wails context the native dialogs and Quit need. The Wails
// runtime aborts the whole process when it is given any other context, so
// a headless App gets DESKTOP_ONLY instead.
func (a *App) desktop() (context.Context, error) {
	if ctx := a.wails.Load(); ctx != nil {
		return *ctx, nil
	}
	return nil, apperr.New(apperr.DesktopOnly, "only the desktop app can do this")
}

// Shutdown is called by Wails before the process exits.
func (a *App) Shutdown(_ context.Context) {
	a.assistant.StopAll()
	a.mcp.Close()
	a.syncer.Stop()
	a.sync.Close()
	a.lock.Close()
	a.sysmon.Close()
	a.logs.Close()
	a.transfers.Close()
	a.ollama.Close()
	a.fleet.StopAll()
	a.terms.CloseAll()
	a.tunnels.Close()
	a.browser.Close()
	a.conns.Close()
}

// endSessions closes what a locked Davish left open: connections, shells,
// tunnels, Browser proxies and fleet runs. "Forgot password?" runs it
// before it unlocks, or the person resetting would get back every root
// shell that was open. The services stay usable, unlike at Shutdown.
func (a *App) endSessions() {
	a.fleet.StopAll()
	a.terms.CloseAll()
	a.tunnels.Close()
	a.browser.Close()
	a.conns.DisconnectAll()
}

// ErrorFormatter turns binding errors into what the frontend reads, and
// logs the ones without a code: the UI shows those only as "something went
// wrong", so the log is the one place their cause survives. It is a plain
// function because Wails binds every exported method of App.
//
// The payload is JSON text, not the error itself: the Wails runtime rejects
// with new Error(payload), which keeps only text, so an object would reach
// the frontend as "[object Object]" without its code. The frontend reads
// the code back out of the Error's message (frontend/src/lib/api/errors.ts).
func ErrorFormatter(a *App) func(error) any {
	return func(err error) any {
		var ae *apperr.Error
		if !errors.As(err, &ae) {
			a.log.Warn("unclassified error", "err", err)
		}
		b, mErr := json.Marshal(apperr.Format(err))
		if mErr != nil {
			return `{"code":"INTERNAL","message":"internal error"}`
		}
		return string(b)
	}
}

// emitter lets services push events. It is a separate type because Wails
// binds every exported method of App, and the frontend must not be able to
// forge events such as conn:status.
type emitter struct{ a *App }

func (e emitter) Emit(name string, payload any) {
	// A dropped connection or a locked app wipes sudo passwords and the
	// Viewer's media tokens.
	if e.a.sudo != nil {
		e.a.sudo.Observe(name, payload)
	}
	if e.a.media != nil {
		e.a.media.Observe(name, payload)
	}
	if e.a.assistant != nil {
		e.a.assistant.Observe(name, payload)
	}
	if e.a.events != nil {
		e.a.events(name, payload)
		return
	}
	if ctx := e.a.wails.Load(); ctx != nil {
		runtime.EventsEmit(*ctx, name, payload)
	}
}

// change is the context for an action binding: the commands it runs are
// marked as changing the server, for the Command log's script export
// (.claude/docs/adr/0022).
func (a *App) change() context.Context { return audit.Changing(a.ctx) }

// LogInfo writes one line to the app log, for what main decides before
// the app starts (such as the Linux webview GPU policy). A plain function,
// not a method, so Wails does not bind it.
func LogInfo(a *App, msg string, args ...any) {
	a.log.Info(msg, args...)
}

// InitAgentEnv resolves SSH_AUTH_SOCK from the user's login shell when
// launched as a desktop GUI app outside a terminal. A plain function, not a
// method, so Wails does not bind it.
func InitAgentEnv(a *App) {
	conn.InitAgentEnv(a.log)
}

// opensshKnownHosts lists OpenSSH's known_hosts files on goos: the user's,
// and the system-wide one where it has a fixed place. Windows has none: a
// path without a drive letter names a folder on whatever drive is current.
func opensshKnownHosts(goos, home string) []string {
	var files []string
	if home != "" {
		files = append(files, filepath.Join(home, ".ssh", "known_hosts"))
	}
	if goos != "windows" {
		files = append(files, "/etc/ssh/ssh_known_hosts")
	}
	return files
}
