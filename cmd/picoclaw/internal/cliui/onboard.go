package cliui

import "fmt"

// PrintOnboardComplete prints the post-onboard ready message and next steps.
func PrintOnboardComplete(logo string, encrypt bool, configPath string) {
	fmt.Printf("\n%s %s\n", logo, colorizeStdout(ansiGreen, "picoclaw is ready!"))
	fmt.Println("\n" + colorizeStdout(ansiBlue, "Next steps:"))
	if encrypt {
		fmt.Println("  1. Set your encryption passphrase before starting picoclaw:")
		fmt.Println("       export PICOCLAW_KEY_PASSPHRASE=<your-passphrase>   # Linux/macOS")
		fmt.Println("       set PICOCLAW_KEY_PASSPHRASE=<your-passphrase>      # Windows cmd")
		fmt.Println("")
		fmt.Println("  2. Add your API key to", configPath)
	} else {
		fmt.Println("  1. Add your API key to", configPath)
	}
	fmt.Println("")
	fmt.Println("     Recommended:")
	fmt.Println("     - OpenRouter: https://openrouter.ai/keys (access 100+ models)")
	fmt.Println("     - Ollama:     https://ollama.com (local, free)")
	fmt.Println("")
	fmt.Println("     See README.md for 17+ supported providers.")
	fmt.Println("")
	if encrypt {
		fmt.Println("  3. Chat: picoclaw agent -m \"Hello!\"")
	} else {
		fmt.Println("  2. Chat: picoclaw agent -m \"Hello!\"")
	}
}
