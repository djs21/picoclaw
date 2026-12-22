// Package cliui renders human-oriented CLI output using plain line-oriented
// text with optional ANSI 16-color escapes on interactive terminals.
// Use --no-color, NO_COLOR, or TERM=dumb to disable colors.
package cliui

import (
	"os"
	"sync/atomic"

	"golang.org/x/term"
)

const (
	ansiReset = "\033[0m"
	ansiRed   = "\033[31m"
	ansiGreen = "\033[32m"
	ansiBlue  = "\033[34m"
	ansiGray  = "\033[90m"
)

var colorsDisabled atomic.Bool

// Init configures ANSI color output for this process. When disableAnsiColors
// is true (e.g. --no-color, NO_COLOR, or TERM=dumb), no escape codes are emitted.
func Init(disableAnsiColors bool) {
	colorsDisabled.Store(disableAnsiColors)
}

func useColor(f *os.File) bool {
	if colorsDisabled.Load() {
		return false
	}
	return f != nil && term.IsTerminal(int(f.Fd()))
}

func colorize(code, s string, enabled bool) string {
	if !enabled || s == "" {
		return s
	}
	return code + s + ansiReset
}

func useStdoutColor() bool {
	return useColor(os.Stdout)
}

func colorizeStdout(code, s string) string {
	return colorize(code, s, useStdoutColor())
}

func colorizeStderr(code, s string) string {
	return colorize(code, s, useColor(os.Stderr))
}
