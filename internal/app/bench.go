package app

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// BenchConfig is what the render bench (scripts/bench.sh --render) asks of
// this run. Outside a bench both fields are zero and nothing else here does
// anything: DAVISH_BENCH is set by the script, never by the app.
type BenchConfig struct {
	// Render is true when the frontend should run the render scenarios.
	Render bool `json:"render"`
	// Preset is the performance preset to measure: beautiful, balanced or light.
	Preset string `json:"preset"`
	// Widgets is how many widgets to put on the desktop before measuring.
	Widgets int `json:"widgets"`
	// Picture is true when a picture should be the desktop wallpaper while measuring.
	Picture bool `json:"picture"`
	// TerminalTabs is how many tabs Terminal opens at once, for the memory
	// bench's "several shells with long output" scenario; 0 leaves Terminal
	// as it is.
	TerminalTabs int `json:"terminalTabs"`
}

// BenchConfig reads the bench variables the script set for this process.
func (a *App) BenchConfig() BenchConfig {
	mode := os.Getenv("DAVISH_BENCH")
	if mode == "" {
		return BenchConfig{}
	}
	c := BenchConfig{TerminalTabs: benchCount(os.Getenv("DAVISH_BENCH_TABS"), 1, maxBenchTabs)}
	if mode != "render" {
		return c
	}
	c.Render = true
	c.Preset = os.Getenv("DAVISH_BENCH_PRESET")
	c.Widgets = benchWidgets(os.Getenv("DAVISH_BENCH_WIDGETS"))
	c.Picture = os.Getenv("DAVISH_BENCH_PICTURE") == "1"
	return c
}

// maxBenchTabs bounds the Terminal tabs a bench may ask for.
const maxBenchTabs = 10

// maxBenchWidgets is as many as one desktop holds.
const maxBenchWidgets = 12

// benchWidgets reads the number of widgets the script asked for: a whole
// number from 0 to maxBenchWidgets, and 0 for anything else.
func benchWidgets(v string) int {
	return benchCount(v, 0, maxBenchWidgets)
}

// benchCount reads a whole number from lo to hi, and 0 for anything else.
func benchCount(v string, lo, hi int) int {
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0
	}
	return n
}

// BenchReport writes one result line of the render bench to stderr, where the
// script reads it. It does nothing unless a bench is running.
func (a *App) BenchReport(line string) {
	if os.Getenv("DAVISH_BENCH") == "" {
		return
	}
	fmt.Fprintln(os.Stderr, benchLine(line))
}

// maxBenchLine bounds a result line; the numbers need far less.
const maxBenchLine = 400

// benchLine is line as one "davish-bench ..." line: no line breaks inside it
// and no more than maxBenchLine bytes, so a stray value cannot forge a second
// line for the script to read.
func benchLine(line string) string {
	line = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, line)
	if len(line) > maxBenchLine {
		line = line[:maxBenchLine]
	}
	return "davish-bench " + line
}
