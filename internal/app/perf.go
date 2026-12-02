package app

// SetWebviewGPU records the Linux webview's GPU policy that main picked
// before the webview started (perf.DecideGPU). A plain function, not a
// method, so Wails does not bind it.
func SetWebviewGPU(a *App, policy string) {
	a.webviewGPU = policy
}

// WebviewGPU is the Linux webview's GPU policy for this run: always,
// ondemand or never, where never means WebKitGTK paints on the CPU. It is
// empty on macOS and Windows. The Auto performance check reads it, since
// idle frames look smooth even when the CPU paints (#360).
func (a *App) WebviewGPU() string {
	return a.webviewGPU
}
