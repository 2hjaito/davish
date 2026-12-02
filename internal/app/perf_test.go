package app

import "testing"

func TestWebviewGPUIsEmptyUntilStartupSetsIt(t *testing.T) {
	a := &App{}
	if got := a.WebviewGPU(); got != "" {
		t.Fatalf("WebviewGPU() = %q before startup set it, want empty (macOS, Windows)", got)
	}
	SetWebviewGPU(a, "never")
	if got := a.WebviewGPU(); got != "never" {
		t.Fatalf("WebviewGPU() = %q, want never", got)
	}
}
