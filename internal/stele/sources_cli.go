package stele

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

var errSourcesUsage = errors.New("usage: stele sources resolve|refresh [--source NAME]|accept SOURCE LOCATOR|" +
	"record SOURCE LOCATOR|conformance [--root PATH] [--json]")

// sourcesOptions are the parsed arguments of a sources command.
type sourcesOptions struct {
	root      string
	json      bool
	source    string
	arguments []string
}

// parseSourcesOptions reads --root, --json, and --source anywhere among the
// arguments, and keeps the others as positional arguments.
func parseSourcesOptions(arguments []string) (sourcesOptions, error) {
	root, err := currentWorkingDirectory()
	if err != nil {
		return sourcesOptions{}, err
	}
	options := sourcesOptions{root: root, arguments: []string{}}
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		name, value, inline := strings.Cut(argument, "=")
		switch {
		case argument == "--json":
			options.json = true
		case name == "--root" || name == "--source":
			if !inline {
				if index+1 >= len(arguments) {
					return options, fmt.Errorf("%s needs a value; %w", name, errSourcesUsage)
				}
				index++
				value = arguments[index]
			}
			if name == "--root" {
				options.root = value
			} else {
				options.source = value
			}
		case strings.HasPrefix(argument, "--"):
			return options, fmt.Errorf("unknown option %s; %w", argument, errSourcesUsage)
		default:
			options.arguments = append(options.arguments, argument)
		}
	}
	options.root, err = absolutePath(options.root)
	return options, err
}

// sourcesCommand runs `stele sources`: resolve, refresh, accept, record, and
// conformance.
//
// @implements req.specsources.96f55b00e24d
func sourcesCommand(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		return writeCommandError(stderr, errSourcesUsage)
	}
	if arguments[0] == "conformance" {
		return sourceConformanceCommand(arguments[1:], stdout, stderr)
	}
	options, err := parseSourcesOptions(arguments[1:])
	if err != nil {
		return writeCommandError(stderr, err)
	}
	positional := map[string]int{"resolve": 0, "refresh": 0, "accept": 2, "record": 2}
	want, known := positional[arguments[0]]
	if !known || len(options.arguments) != want || (options.source != "" && arguments[0] != "refresh") {
		return writeCommandError(stderr, errSourcesUsage)
	}
	workspace, err := loadSourceWorkspace(options.root)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	var result SourceCommandResult
	switch arguments[0] {
	case "resolve":
		result, err = resolveSources(workspace)
	case "refresh":
		result, err = refreshSources(workspace, options.source)
	case "accept":
		result, err = acceptSourceDrift(workspace, options.arguments[0], options.arguments[1])
	default:
		input, readErr := io.ReadAll(standardInput)
		if readErr != nil {
			return writeCommandError(stderr, readErr)
		}
		result, err = recordSource(workspace, options.arguments[0], options.arguments[1], input)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if options.json {
		writeMachineJSON(stdout, result)
	} else {
		writeSourceCommandResult(stdout, result)
	}
	return resultExitCode(result.Passed)
}

// writeSourceCommandResult prints what a sources command did.
func writeSourceCommandResult(stdout io.Writer, result SourceCommandResult) {
	lines := make([]string, 0)
	for _, group := range []struct {
		label string
		keys  []SourceKey
	}{
		{"added", result.Added},
		{"removed", result.Removed},
		{"updated", result.Updated},
		{"drifted", result.Drifted},
		{"needs stele sources record", result.NeedsRecord},
	} {
		for _, key := range group.keys {
			lines = append(lines, fmt.Sprintf("  %s: %s %s", group.label, key.Source, key.Locator))
		}
	}
	for _, problem := range result.Unresolved {
		lines = append(lines, fmt.Sprintf("  not resolved: %s %s: %s", problem.Source, problem.Locator,
			problem.Problem))
	}
	verdict := choose(result.Passed, "✓", "✗")
	_, _ = fmt.Fprintf(stdout, "%s stele sources %s\n", verdict, result.Command)
	if len(lines) == 0 {
		_, _ = fmt.Fprintln(stdout, "  the lock is unchanged")
		return
	}
	_, _ = fmt.Fprintln(stdout, strings.Join(lines, "\n"))
}
