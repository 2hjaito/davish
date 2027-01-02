// Command davish-web runs Davish without a window and serves its interface to
// a browser on the same computer (ADR 0061). The container image runs it;
// the published port must stay on 127.0.0.1.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"davish/internal/app"
	"davish/internal/bridge"
	"davish/internal/filevault"
	"davish/internal/store"
	"davish/internal/webui"
)

// buildVersion is the release, set at link time (-X main.buildVersion).
var buildVersion = "dev"

func main() {
	listen := flag.String("listen", "127.0.0.1:8787", "address to listen on; the image uses 0.0.0.0 inside the container")
	assets := flag.String("assets", "web", "folder of the built frontend")
	port := flag.String("port", "8787", "port in the printed link, when Docker publishes another one")
	health := flag.Bool("health", false, "ask a running davish-web whether it is up, and exit")
	forget := flag.Bool("forget-password", false, "move the saved secrets aside so a new password can be set, and exit")
	flag.Parse()
	if *health {
		os.Exit(checkHealth(*listen))
	}
	if *forget {
		if err := forgetPassword(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(*listen, *assets, *port); err != nil {
		slog.Error("davish-web", "err", err)
		os.Exit(1)
	}
}

func run(listen, assets, port string) error {
	if _, err := os.Stat(assets + "/index.html"); err != nil {
		return fmt.Errorf("no built frontend in %s: %w", assets, err)
	}
	loc, err := store.Locate()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The app reads its secrets as it starts, so it waits for the password.
	vault := filevault.New(loc.Dir)
	var srv *webui.Server
	var running atomic.Pointer[app.App]
	files, err := webui.NewSpool(ctx, filepath.Join(os.TempDir(), "davish"),
		func(name string, payload any) { srv.Emit(name, payload) }, slog.Default())
	if err != nil {
		return fmt.Errorf("no folder for passing files: %w", err)
	}
	srv = webui.New(webui.Config{
		Files:  files,
		Door:   vault,
		Assets: os.DirFS(assets),
		Start: func() (webui.Caller, func(http.Handler) http.Handler, error) {
			a, err := app.NewWithOptions(buildVersion, app.Options{ //nolint:contextcheck // StartHeadless takes it below
				Keyring:      vault,
				Events:       srv.Emit,
				DeviceName:   "Davish in Docker",
				NoSelfUpdate: true,
				Dialogs:      files,
				DownloadDir:  files.DownloadDir(),
			})
			if err != nil {
				return nil, nil, err
			}
			app.StartHeadless(ctx, a)
			running.Store(a)
			return bridge.New(a, app.ErrorFormatter(a), "Startup", "Shutdown"), app.MediaMiddleware(a), nil
		},
	})

	hs := &http.Server{Addr: listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- hs.ListenAndServe() }()
	fmt.Printf("\nDavish %s is ready. Open it on this computer:\n\n  http://localhost:%s\n\n", buildVersion, port)

	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	srv.Close()
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if a := running.Load(); a != nil {
		a.Shutdown(end)
	}
	if sErr := hs.Shutdown(end); err == nil && !errors.Is(sErr, context.DeadlineExceeded) {
		err = sErr
	}
	return err
}

// forgetPassword is a command and not a button on the page: what opens next
// has the server list and the keys in the data folder, so it takes someone
// who controls the container.
func forgetPassword() error {
	loc, err := store.Locate()
	if err != nil {
		return err
	}
	to, err := filevault.Forget(loc.Dir, time.Now())
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("no password is set in this data folder; is it the volume you start Davish with?")
	}
	if err != nil {
		return err
	}
	fmt.Printf(`The password is no longer needed. Start Davish and set a new one.

The server passwords and other secrets saved in Davish have to be typed again.
The server list, settings and keys were not touched.

The old secrets were not deleted. They are still encrypted, in
  %s
If you remember the password, rename that file back to %s.
`, to, filevault.FileName)
	return nil
}

// checkHealth is the image's HEALTHCHECK: it has no shell nor curl.
func checkHealth(listen string) int {
	c := http.Client{Timeout: 3 * time.Second}
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return 1
	}
	res, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return 1
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return 1
	}
	return 0
}
