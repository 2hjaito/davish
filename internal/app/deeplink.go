package app

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/deeplink"
)

// Davish links (davish://): the OS hands one to Davish at launch, to the
// running Davish through a second launch, or through macOS's open URL
// event. It waits here until the frontend takes it, which then opens the
// Access app with it filled in; nothing is accepted by arriving.

// OpenLink keeps link for the frontend and tells it one came. A plain
// function, so Wails does not bind it: only the OS hands links over.
func OpenLink(a *App, link string) {
	if !deeplink.Valid(link) {
		return
	}
	a.linkMu.Lock()
	a.link = link
	a.linkMu.Unlock()
	emitter{a}.Emit("deeplink", nil)
}

// TakeLink returns the link waiting for the frontend, once; "" when none.
func (a *App) TakeLink() string {
	a.linkMu.Lock()
	defer a.linkMu.Unlock()
	link := a.link
	a.link = ""
	return link
}

// Reveal brings Davish's window forward, for a second launch that handed
// over a link. A plain function, so Wails does not bind it.
func Reveal(a *App) {
	if ctx := a.wails.Load(); ctx != nil {
		runtime.WindowUnminimise(*ctx)
		runtime.WindowShow(*ctx)
	}
}
