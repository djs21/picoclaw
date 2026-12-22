package cliui

import "fmt"

// PrintVersion prints version, optional build info, and Go toolchain line.
func PrintVersion(logo, versionLine string, build, goVer string) {
	fmt.Printf("%s %s\n", logo, colorizeStdout(ansiBlue, versionLine))
	if build != "" {
		fmt.Printf("  %s %s\n", colorizeStdout(ansiGray, "Build:"), build)
	}
	if goVer != "" {
		fmt.Printf("  %s %s\n", colorizeStdout(ansiGray, "Go:"), goVer)
	}
}
