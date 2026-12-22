package cliui

import (
	"fmt"
	"strings"
)

// ProviderRow holds one provider's display name and status value.
type ProviderRow struct {
	Name string
	Val  string
}

// StatusReport is a structured status view for PrintStatus.
type StatusReport struct {
	Logo          string
	Version       string
	Build         string
	ConfigPath    string
	ConfigOK      bool
	WorkspacePath string
	WorkspaceOK   bool
	Model         string
	Providers     []ProviderRow
	OAuthLines    []string // each full line "provider (method): state"
}

// PrintStatus renders picoclaw status as plain text with optional ANSI 16-color accents.
func PrintStatus(r StatusReport) {
	fmt.Printf("%s %s\n", r.Logo, colorizeStdout(ansiRed, "picoclaw Status"))
	fmt.Printf("%s %s\n", colorizeStdout(ansiBlue, "Version:"), r.Version)
	if r.Build != "" {
		fmt.Printf("%s %s\n", colorizeStdout(ansiBlue, "Build:"), r.Build)
	}
	fmt.Println()

	printPathLine("Config", r.ConfigPath, r.ConfigOK)
	printPathLine("Workspace", r.WorkspacePath, r.WorkspaceOK)

	if r.ConfigOK {
		fmt.Printf("%s %s\n", colorizeStdout(ansiBlue, "Model:"), r.Model)
		for _, p := range r.Providers {
			val := p.Val
			if val == "✓" || strings.HasPrefix(val, "✓ ") {
				val = colorizeStdout(ansiGreen, val)
			} else if val == "not set" {
				val = colorizeStdout(ansiGray, val)
			}
			fmt.Printf("%s: %s\n", colorizeStdout(ansiBlue, p.Name), val)
		}
		if len(r.OAuthLines) > 0 {
			fmt.Println("\n" + colorizeStdout(ansiBlue, "OAuth/Token Auth:"))
			for _, line := range r.OAuthLines {
				fmt.Printf("  %s\n", line)
			}
		}
	}
}

func printPathLine(label, path string, ok bool) {
	mark := colorizeStdout(ansiRed, "✗")
	if ok {
		mark = colorizeStdout(ansiGreen, "✓")
	}
	fmt.Println(colorizeStdout(ansiBlue, label+":") , path, mark)
}
