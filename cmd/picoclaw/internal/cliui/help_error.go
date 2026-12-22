package cliui

import (
	"strings"

	"github.com/spf13/cobra"
)

// FormatCLIError formats CLI errors as plain text with optional ANSI color on stderr.
func FormatCLIError(msg string, ctx *cobra.Command) string {
	msg = strings.TrimRight(msg, "\n")
	s := colorizeStderr(ansiRed, "Error:") + " " + msg + "\n"
	if ctx != nil && showErrHint(msg) {
		s += "\n" + plainCommandHelp(ctx)
	}
	return s
}

func plainCommandHelp(c *cobra.Command) string {
	desc := c.Long
	if desc == "" {
		desc = c.Short
	}
	desc = strings.TrimRight(desc, " \t\n\r")
	var b strings.Builder
	if desc != "" {
		b.WriteString(desc)
		b.WriteString("\n\n")
	}
	if c.Runnable() || c.HasSubCommands() {
		b.WriteString(c.UsageString())
	}
	return b.String()
}

func showErrHint(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "unknown flag") ||
		strings.Contains(m, "unknown shorthand flag") ||
		strings.Contains(m, "flag needs an argument") ||
		strings.Contains(m, "invalid argument") ||
		strings.Contains(m, "required flag") ||
		strings.Contains(m, "usage:")
}
