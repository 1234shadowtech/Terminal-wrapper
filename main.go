package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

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

	if command == "exit" || command == "quit" {
		fmt.Println("Thanks for using the terminal wrapper")
		os.Exit(0)
	}
	if command == "config" {
		if len(input) < 2 {
			fmt.Println("Usage: config <view|alias|restrict|warn|remove>")
			return
		}

		action := input[1]

		if action == "view" {
			data := ConfigData{Aliases: t.Config, Restricted: t.Restricted, Warnings: t.Warnings}
			bytes, _ := json.MarshalIndent(data, "", "    ")
			fmt.Println(string(bytes))
			return
		}

		if len(input) < 4 {
			if action == "remove" && len(input) == 4 {

			} else {
				fmt.Println("Invalid arguments. Usage examples:")
				fmt.Println("  config alias mycmd \"cd /var/www\"")
				fmt.Println("  config restrict rm \"No deleting!\"")
				return
			}
		}
		if action == "alias" {
			key := input[2]
			val := strings.Join(input[3:], " ")
			t.Config[key] = val
			fmt.Printf("Set alias '%s' to '%s'\n", key, val)
			t.SaveConfig()
			return
		}

		if action == "restrict" {
			key := input[2]
			reason := strings.Join(input[3:], " ")
			t.Restricted[key] = reason
			fmt.Printf("Restricted command '%s'. Reason: %s\n", key, reason)
			t.SaveConfig()
			return
		}

		if action == "warn" {
			key := input[2]
			msg := strings.Join(input[3:], " ")
			t.Warnings[key] = msg
			fmt.Printf("Added warning for '%s': %s\n", key, msg)
			t.SaveConfig()
			return
		}

		if action == "remove" {
			category := input[2]
			key := input[3]

			if category == "alias" {
				delete(t.Config, key)
			} else if category == "restrict" {
				delete(t.Restricted, key)
			} else if category == "warn" {
				delete(t.Warnings, key)
			} else {
				fmt.Println("Unknown category. Use: alias, restrict, or warn")
				return
			}
			fmt.Printf("Removed %s '%s'\n", category, key)
			t.SaveConfig()
			return
		}

		return
	}

	if val, ok := t.Config[input[0]]; ok {
		aliasParts := strings.Fields(val)
		input = append(aliasParts, input[1:]...)
	}

	command = input[0]


	if reason, isRestricted := t.Restricted[command]; isRestricted {
		fmt.Printf("Error: Command '%s' is restricted. Reason: %s\n", command, reason)
		return
	}


	if warningMsg, isWarning := t.Warnings[command]; isWarning {
		fmt.Printf("Warning: %s\n", warningMsg)
	}

	if command == "cd" {
		var targetpath string
		if len(input) < 2 {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Println("error getting home directory:", err)
				return
			}
			targetpath = home
		} else {
			targetpath = input[1]
		}
		os.Chdir(targetpath)
		return
	}

	full_command := strings.Join(input, " ")
	cmd := exec.Command("sh", "-c", full_command)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	cmd.Run()
}

func (t *Terminal) LinterCompleter(d prompt.Document) []prompt.Suggest {
	input := strings.Fields(d.Text)
	if len(input) == 0 {
		return []prompt.Suggest{}
	}

	currentCommand := input[0]

	if val, ok := t.Config[currentCommand]; ok {
		aliasParts := strings.Fields(val)
		if len(aliasParts) > 0 {
			currentCommand = aliasParts[0]
		}
	}

	if reason, isRestricted := t.Restricted[currentCommand]; isRestricted {
		return []prompt.Suggest{
			{Text: input[0], Description: "❌ Error: " + reason},
		}
	}

	if msg, isWarning := t.Warnings[currentCommand]; isWarning {
		return []prompt.Suggest{
			{Text: input[0], Description: "⚠️  Warning: " + msg},
		}
	}

	var suggestions []prompt.Suggest

	// Add config command to suggestions
	suggestions = append(suggestions, prompt.Suggest{Text: "config", Description: "Manage aliases and rules"})

	for key, val := range t.Config {
		suggestions = append(suggestions, prompt.Suggest{Text: key, Description: "Alias for " + val})
	}
	
	suggestions = append(suggestions, prompt.Suggest{Text: "exit", Description: "Exit the wrapper"})
	suggestions = append(suggestions, prompt.Suggest{Text: "cd", Description: "Change directory"})

	files, err := os.ReadDir(".")
	if err == nil {
		for _, file := range files {
			des := "File"
			if file.IsDir() {
				des = "Folder"
			}
			suggestions = append(suggestions, prompt.Suggest{Text: file.Name(), Description: des})
		}
	}

	return prompt.FilterHasPrefix(suggestions, d.GetWordBeforeCursor(), true)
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
		fmt.Println("Config file not found. Creating default at:", configPath)
		configData = ConfigData{
			Aliases: map[string]string{
				"show": "ls -la",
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
	if configData.Aliases == nil { configData.Aliases = make(map[string]string) }
	if configData.Restricted == nil { configData.Restricted = make(map[string]string) }
	if configData.Warnings == nil { configData.Warnings = make(map[string]string) }

	term := &Terminal{
		Config:     configData.Aliases,
		Restricted: configData.Restricted,
		Warnings:   configData.Warnings,
		ConfigPath: configPath,
	}

	fmt.Println("Terminal Wrapper Ready.")
	fmt.Println("Config file loaded from:", configPath)
	fmt.Println("Type 'exit' to close.")

	p := prompt.New(
		term.Executor,
		term.LinterCompleter,
		prompt.OptionPrefix(">>> "),
		prompt.OptionLivePrefix(func() (string, bool) {
			dir, _ := os.Getwd()
			return dir + " >>> ", true
		}),
		prompt.OptionSuggestionBGColor(prompt.DarkGray),
		prompt.OptionDescriptionBGColor(prompt.DarkGray),
		prompt.OptionSelectedSuggestionBGColor(prompt.Red),
		prompt.OptionSelectedDescriptionBGColor(prompt.Red),
		prompt.OptionSelectedSuggestionTextColor(prompt.White),
	)

	p.Run()
}