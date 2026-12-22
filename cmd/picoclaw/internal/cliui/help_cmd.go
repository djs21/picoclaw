package cliui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	flag "github.com/spf13/pflag"
)

// RenderCommandHelp renders plain command help with optional ANSI 16-color accents.
func RenderCommandHelp(c *cobra.Command) string {
	desc := c.Long
	if desc == "" {
		desc = c.Short
	}
	desc = strings.TrimRight(desc, " \t\n\r")
	var b strings.Builder
	if desc != "" {
		fmt.Fprintln(&b, colorizeStdout(ansiBlue, desc))
		fmt.Fprintln(&b)
	}
	if c.Runnable() || c.HasSubCommands() {
		b.WriteString(c.UsageString())
	}
	return b.String()
}

// styleUsageTokens highlights command tokens in blue and <placeholders>/[groups] in red.
func styleUsageTokens(s string) string {
	use := useStdoutColor()
	var b strings.Builder
	for len(s) > 0 {
		ia := strings.Index(s, "<")
		ib := strings.Index(s, "[")
		next, kind := -1, 0 // 1 = angle, 2 = bracket
		switch {
		case ia >= 0 && (ib < 0 || ia < ib):
			next, kind = ia, 1
		case ib >= 0:
			next, kind = ib, 2
		}
		if next < 0 {
			b.WriteString(colorize(ansiBlue, s, use))
			break
		}
		if next > 0 {
			b.WriteString(colorize(ansiBlue, s[:next], use))
		}
		s = s[next:]
		if kind == 1 {
			j := strings.Index(s, ">")
			if j < 0 {
				b.WriteString(colorize(ansiBlue, s, use))
				break
			}
			b.WriteString(colorize(ansiRed, s[:j+1], use))
			s = s[j+1:]
			continue
		}
		j := strings.Index(s, "]")
		if j < 0 {
			b.WriteString(colorize(ansiBlue, s, use))
			break
		}
		b.WriteString(colorize(ansiRed, s[:j+1], use))
		s = s[j+1:]
	}
	return b.String()
}

func collectFlagRows(fs *flag.FlagSet) [][2]string {
	var names []string
	seen := map[string][2]string{}
	fs.VisitAll(func(f *flag.Flag) {
		if f.Hidden {
			return
		}
		left := formatFlagLeft(f)
		right := f.Usage
		if f.Deprecated != "" {
			right += " (deprecated: " + f.Deprecated + ")"
		}
		names = append(names, f.Name)
		seen[f.Name] = [2]string{left, right}
	})
	sort.Strings(names)
	rows := make([][2]string, 0, len(names))
	for _, n := range names {
		rows = append(rows, seen[n])
	}
	return rows
}

func formatFlagLeft(f *flag.Flag) string {
	if len(f.Shorthand) > 0 {
		return "-" + f.Shorthand + ", --" + f.Name
	}
	return "--" + f.Name
}
