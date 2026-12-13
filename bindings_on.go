//go:build bindings

package main

// generatingBindings is set when Wails runs the app to write the frontend's
// bindings (wails build, wails generate module): no window opens then, so the
// display check is skipped.
const generatingBindings = true
