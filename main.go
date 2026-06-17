package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/c-bata/go-prompt"
)

// Terminal struct now stores the path to the config file
type Terminal struct {
	Config     map[string]string
	Restricted map[string]string
	Warnings   map[string]string
	ConfigPath string
}

type ConfigData struct {
	Aliases    map[string]string `json:"aliases"`
	Restricted map[string]string `json:"restricted"`
	Warnings   map[string]string `json:"warnings"`
}

// SaveConfig writes the current state back to the JSON file
func (t *Terminal) SaveConfig() {
	data := ConfigData{
		Aliases:    t.Config,
		Restricted: t.Restricted,
		Warnings:   t.Warnings,
	}

	file, err := json.MarshalIndent(data, "", "    ")
	if err != nil {
		fmt.Println("Error encoding config:", err)
		return
	}

	err = os.WriteFile(t.ConfigPath, file, 0644)
	if err != nil {
		fmt.Println("Error writing config file:", err)
	} else {
		fmt.Println("Configuration saved successfully.")
	}
}

func (t *Terminal) Executor(text string) {
	text = strings.TrimSpace(text)

	if text == "" {
		return
	}

	input := strings.Fields(text)
	command := input[0]

	switch command {
	case "exit", "quit":
		fmt.Println("Goodbye!")
		os.Exit(0)

	case "help":
		t.printHelp()
		return

	case "config":
		t.handleConfig(input)
		return
	}

	// Resolve alias
	if val, ok := t.Config[command]; ok {
		aliasParts := strings.Fields(val)
		input = append(aliasParts, input[1:]...)
		command = input[0]
	}

	// Check restriction
	if reason, isRestricted := t.Restricted[command]; isRestricted {
		fmt.Printf("❌ Command '%s' is restricted: %s\n", command, reason)
		return
	}

	// Show warning but still allow execution
	if warningMsg, isWarning := t.Warnings[command]; isWarning {
		fmt.Printf("⚠️  Warning: %s\n", warningMsg)
		fmt.Print("Proceed? [y/N] ")
		var confirm string
		fmt.Scanln(&confirm)
		if strings.ToLower(confirm) != "y" {
			fmt.Println("Aborted.")
			return
		}
	}

	// Built-in cd (must be handled in-process)
	if command == "cd" {
		var targetPath string
		if len(input) < 2 {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Println("Error getting home directory:", err)
				return
			}
			targetPath = home
		} else {
			targetPath = input[1]
		}
		if err := os.Chdir(targetPath); err != nil {
			fmt.Printf("cd: %s: %v\n", targetPath, err)
		}
		return
	}

	// Execute command
	fullCommand := strings.Join(input, " ")
	cmd := exec.Command("sh", "-c", fullCommand)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		// Exit errors are normal (non-zero exit codes); suppress noise
		if _, ok := err.(*exec.ExitError); !ok {
			fmt.Println("Error:", err)
		}
	}
}

func (t *Terminal) handleConfig(input []string) {
	if len(input) < 2 {
		fmt.Println("Usage: config <view|alias|restrict|warn|remove>")
		return
	}

	action := input[1]

	switch action {
	case "view":
		data := ConfigData{Aliases: t.Config, Restricted: t.Restricted, Warnings: t.Warnings}
		bytes, _ := json.MarshalIndent(data, "", "    ")
		fmt.Println(string(bytes))

	case "alias", "restrict", "warn":
		if len(input) < 4 {
			fmt.Printf("Usage: config %s <name> <value...>\n", action)
			return
		}
		key := input[2]
		val := strings.Join(input[3:], " ")
		switch action {
		case "alias":
			t.Config[key] = val
			fmt.Printf("✅ Alias '%s' → '%s'\n", key, val)
		case "restrict":
			t.Restricted[key] = val
			fmt.Printf("🚫 Restricted '%s': %s\n", key, val)
		case "warn":
			t.Warnings[key] = val
			fmt.Printf("⚠️  Warning set for '%s': %s\n", key, val)
		}
		t.SaveConfig()

	case "remove":
		if len(input) < 4 {
			fmt.Println("Usage: config remove <alias|restrict|warn> <name>")
			return
		}
		category := input[2]
		key := input[3]
		switch category {
		case "alias":
			delete(t.Config, key)
		case "restrict":
			delete(t.Restricted, key)
		case "warn":
			delete(t.Warnings, key)
		default:
			fmt.Println("Unknown category. Use: alias, restrict, or warn")
			return
		}
		fmt.Printf("🗑️  Removed %s '%s'\n", category, key)
		t.SaveConfig()

	default:
		fmt.Printf("Unknown config action '%s'. Use: view, alias, restrict, warn, remove\n", action)
	}
}

func (t *Terminal) printHelp() {
	fmt.Println(`
Terminal Wrapper — Built-in Commands:
  help                              Show this help
  exit / quit                       Exit the terminal
  cd [path]                         Change directory

  config view                       Show all config
  config alias <name> <cmd>         Create an alias
  config restrict <cmd> <reason>    Block a command
  config warn <cmd> <message>       Add a warning to a command
  config remove <alias|restrict|warn> <name>   Remove an entry
`)
}

func (t *Terminal) Completer(d prompt.Document) []prompt.Suggest {
	word := d.GetWordBeforeCursor()
	input := strings.Fields(d.Text)

	// Resolve alias for inline warning/restriction display
	currentCommand := ""
	if len(input) > 0 {
		currentCommand = input[0]
		if val, ok := t.Config[currentCommand]; ok {
			if parts := strings.Fields(val); len(parts) > 0 {
				currentCommand = parts[0]
			}
		}
	}

	// If a restricted command is typed, show only the restriction notice
	if currentCommand != "" {
		if reason, ok := t.Restricted[currentCommand]; ok {
			return []prompt.Suggest{
				{Text: input[0], Description: "❌ Restricted: " + reason},
			}
		}
		if msg, ok := t.Warnings[currentCommand]; ok {
			return []prompt.Suggest{
				{Text: input[0], Description: "⚠️  Warning: " + msg},
			}
		}
	}

	var suggestions []prompt.Suggest

	// Built-ins
	suggestions = append(suggestions,
		prompt.Suggest{Text: "exit", Description: "Exit the terminal wrapper"},
		prompt.Suggest{Text: "help", Description: "Show help"},
		prompt.Suggest{Text: "cd", Description: "Change directory"},
		prompt.Suggest{Text: "config", Description: "Manage aliases, restrictions, warnings"},
	)

	// Aliases
	for key, val := range t.Config {
		suggestions = append(suggestions, prompt.Suggest{
			Text:        key,
			Description: "→ " + val,
		})
	}

	// Files in current directory
	files, err := os.ReadDir(".")
	if err == nil {
		for _, file := range files {
			desc := "File"
			if file.IsDir() {
				desc = "📁 Dir"
			}
			suggestions = append(suggestions, prompt.Suggest{
				Text:        file.Name(),
				Description: desc,
			})
		}
	}

	return prompt.FilterHasPrefix(suggestions, word, true)
}

// watchResize listens for terminal resize signals and re-renders the prompt.
// go-prompt doesn't handle SIGWINCH natively; printing a blank line forces
// the internal buffer to recalculate against the new terminal width.
func watchResize() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	go func() {
		for range ch {
			// A bare newline nudges go-prompt to redraw on the updated width.
			fmt.Print("\n")
		}
	}()
}

func main() {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		panic("Could not find user home directory")
	}
	configPath := homeDir + "/.myterm_config.json"

	var configData ConfigData
	configFile, err := os.ReadFile(configPath)
	if err == nil {
		json.Unmarshal(configFile, &configData)
	} else {
		fmt.Println("No config found. Creating defaults at:", configPath)
		configData = ConfigData{
			Aliases: map[string]string{
				"show":   "ls -la",
				"update": "sudo apt update",
			},
			Restricted: map[string]string{
				"rm": "Deletion is prohibited!",
			},
			Warnings: map[string]string{
				"ping": "This will generate network traffic",
			},
		}
		file, _ := json.MarshalIndent(configData, "", "    ")
		os.WriteFile(configPath, file, 0644)
	}

	if configData.Aliases == nil {
		configData.Aliases = make(map[string]string)
	}
	if configData.Restricted == nil {
		configData.Restricted = make(map[string]string)
	}
	if configData.Warnings == nil {
		configData.Warnings = make(map[string]string)
	}

	term := &Terminal{
		Config:     configData.Aliases,
		Restricted: configData.Restricted,
		Warnings:   configData.Warnings,
		ConfigPath: configPath,
	}

	// Start resize watcher
	watchResize()

	fmt.Println("Terminal Wrapper Ready. Type 'help' for commands.")

	p := prompt.New(
		term.Executor,
		term.Completer,
		prompt.OptionPrefix(">>> "),
		prompt.OptionLivePrefix(func() (string, bool) {
			dir, _ := os.Getwd()
			// Truncate long paths so they don't break prompt line calculation
			const maxLen = 40
			if len(dir) > maxLen {
				dir = "…" + dir[len(dir)-maxLen+1:]
			}
			return dir+" >>> ", true
		}),
		// Suggestion colours
		prompt.OptionSuggestionBGColor(prompt.DarkGray),
		prompt.OptionDescriptionBGColor(prompt.DarkGray),
		prompt.OptionSelectedSuggestionBGColor(prompt.Red),
		prompt.OptionSelectedDescriptionBGColor(prompt.Red),
		prompt.OptionSelectedSuggestionTextColor(prompt.White),
		// Limiting suggestion count prevents the list from overflowing on small terminals
		prompt.OptionMaxSuggestion(8),
	)

	p.Run()
}