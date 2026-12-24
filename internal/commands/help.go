package commands

import (
	"fmt"
	"strings"

	"github.com/concertalis/console"
)

type helpOption struct {
	Name     string `json:"name"`
	Usage    string `json:"usage"`
	Default  string `json:"default"`
	Required bool   `json:"required"`
}

type helpCommand struct {
	Name    string       `json:"name"`
	Summary string       `json:"summary"`
	Options []helpOption `json:"options"`
}

//nolint:govet // fieldalignment: JSON field order is the wire format
type helpData struct {
	SchemaVersion int           `json:"schema_version"`
	Kind          string        `json:"kind"`
	Commands      []helpCommand `json:"commands"`
}

func buildHelpData(root *console.TypedCommand, target string) (helpData, error) {
	data := helpData{
		SchemaVersion: schemaVersion,
		Kind:          "help",
		Commands:      []helpCommand{},
	}
	commandTree := root.Command()
	trimmed := strings.TrimSpace(target)
	if trimmed == "" || trimmed == root.Name {
		collectCommands(&data.Commands, root.Name, nil, commandTree)
		return data, nil
	}
	trimmed = strings.TrimPrefix(trimmed, root.Name+" ")
	var segments []string
	switch {
	case strings.Contains(trimmed, ":"):
		segments = strings.Split(trimmed, ":")
	case strings.ContainsAny(trimmed, " \t"):
		segments = strings.Fields(trimmed)
	default:
		segments = []string{trimmed}
	}
	current := commandTree
	var path []string
	for _, segment := range segments {
		sub, ok := findCommand(current, segment)
		if !ok {
			return helpData{}, fmt.Errorf("unknown command %q", target)
		}
		current = sub
		path = append(path, segment)
	}
	collectCommands(&data.Commands, root.Name, path, current)
	return data, nil
}

func findCommand(command console.Command, name string) (console.Command, bool) {
	for _, sub := range command.Subcommands {
		if sub.Name == name {
			return sub, true
		}
	}
	return console.Command{}, false
}

func collectCommands(out *[]helpCommand, rootName string, path []string, command console.Command) {
	options := make([]helpOption, 0, len(command.Flags))
	for _, flag := range command.Flags {
		options = append(options, helpOption{
			Name:     flag.Name,
			Usage:    flag.Usage,
			Default:  flag.Default,
			Required: flag.Required,
		})
	}
	*out = append(*out, helpCommand{
		Name:    displayName(rootName, path),
		Summary: command.Summary,
		Options: options,
	})
	for _, sub := range command.Subcommands {
		nextPath := append(append([]string(nil), path...), sub.Name)
		collectCommands(out, rootName, nextPath, sub)
	}
}

func displayName(rootName string, path []string) string {
	if len(path) == 0 {
		return rootName
	}
	return rootName + " " + strings.Join(path, ":")
}

// extractHelp turns a --help or -h flag anywhere before -- into the help
// command for the command before it. It returns argv unchanged when no help
// flag is present.
func extractHelp(root console.TypedCommand, argv []string) ([]string, bool) {
	positionalOnly := false
	found := false
	for _, token := range argv {
		if !positionalOnly && token == "--" {
			positionalOnly = true
			continue
		}
		if !positionalOnly && (token == "--help" || token == "-h") {
			found = true
			break
		}
	}
	if !found {
		return argv, false
	}
	commandTree := root.Command()
	current := commandTree
	var path []string
	skipNext := false
	for _, token := range argv {
		if skipNext {
			skipNext = false
			continue
		}
		if token == "--help" || token == "-h" {
			continue
		}
		if token == "--" {
			break
		}
		if rest, ok := strings.CutPrefix(token, "--"); ok {
			if !strings.Contains(rest, "=") {
				switch rest {
				case "format", "dir", "package":
					skipNext = true
				}
			}
			continue
		}
		if strings.HasPrefix(token, "-") {
			continue
		}
		sub, ok := findCommand(current, token)
		if !ok {
			break
		}
		current = sub
		path = append(path, token)
	}
	result := []string{"help"}
	if len(path) > 0 {
		result = append(result, strings.Join(path, ":"))
	}
	return result, true
}
