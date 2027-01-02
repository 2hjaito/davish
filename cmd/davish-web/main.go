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
	"syscall"
	"time"

	"davish/internal/app"
	"davish/internal/bridge"
	"davish/internal/webui"
)

// buildVersion is the release, set at link time (-X main.buildVersion).
var buildVersion = "dev"

func main() {
	listen := flag.String("listen", "127.0.0.1:8787", "address to listen on; the image uses 0.0.0.0 inside the container")
	assets := flag.String("assets", "web", "folder of the built frontend")
	port := flag.String("port", "8787", "port in the printed link, when Docker publishes another one")
	health := flag.Bool("health", false, "ask a running davish-web whether it is up, and exit")
	flag.Parse()
	if *health {
		os.Exit(checkHealth(*listen))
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
	token, err := webui.NewToken()
	if err != nil {
		return err
	}
	srv, err := webui.New(webui.Config{Token: token, Assets: os.DirFS(assets)})
	if err != nil {
		return err
	}
	a, err := app.NewWithOptions(buildVersion, app.Options{
		Keyring:      newMemoryKeyring(),
		Events:       srv.Emit,
		DeviceName:   "Davish in Docker",
		NoSelfUpdate: true,
	})
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app.StartHeadless(ctx, a)
	srv.Bind(bridge.New(a, app.ErrorFormatter(a), "Startup", "Shutdown"), app.MediaMiddleware(a))

	hs := &http.Server{Addr: listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- hs.ListenAndServe() }()
	// The fragment never leaves the browser. Printed, not logged: the log
	// file in the data folder must not hold it.
	fmt.Printf("\nDavish %s is ready. Open this link on this computer:\n\n  http://localhost:%s/#token=%s\n\n", buildVersion, port, token)

	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	srv.Close()
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.Shutdown(end)
	if sErr := hs.Shutdown(end); err == nil && !errors.Is(sErr, context.DeadlineExceeded) {
		err = sErr
	}
	return err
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
