package app

import "net/http"

// MediaURL returns the URL the webview loads serverID's picture, video or
// audio file at path from; the asset server reads it over SFTP (internal/media).
func (a *App) MediaURL(serverID, path string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.media.URL(serverID, path)
}

// MediaRelease forgets a URL from MediaURL once nothing shows it.
func (a *App) MediaRelease(url string) {
	a.media.Release(url)
}

// MediaMiddleware routes /media/ to the media server ahead of the assets;
// main.go takes it. A function rather than a method, so Wails does not
// bind it.
func MediaMiddleware(a *App) func(http.Handler) http.Handler {
	return a.media.Middleware
}
