package stele

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	canonicalProjectJSON = CanonicalProjectJSON
	writeProjectJSON     = writeProjectFile
)

// errProjectScope rejects the scope options: the project snapshot always
// covers the current specifications and every active change.
var errProjectScope = errors.New(
	"stele project covers the current specifications and every active change; " +
		"it does not accept --change, --specs, or --all",
)

// projectCommand prints the canonical project snapshot, or names the
// invalid selection and prints nothing.
//
// @implements req.projectsnapshot.fbb9089aee79
func projectCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	var request ProjectRequest
	var outputPath, changeID string
	var specs, all, jsonOutput bool
	flags := flag.NewFlagSet("project", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", root, "project root")
	flags.StringVar(&outputPath, "output-file", "", "project snapshot path")
	flags.BoolVar(&jsonOutput, "json", false, "JSON output, the only format")
	flags.BoolVar(&request.Outline, "outline", false, "list capabilities without their requirements")
	flags.Var(listFlag{&request.Capabilities}, "capability", "capabilities to present in full")
	flags.StringVar(&changeID, "change", "", "rejected")
	flags.BoolVar(&specs, "specs", false, "rejected")
	flags.BoolVar(&all, "all", false, "rejected")
	if err := flags.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	if flags.NArg() > 0 {
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(flags.Args(), " ")))
	}
	if changeID != "" || specs || all {
		return writeCommandError(stderr, errProjectScope)
	}
	snapshot, err := ComposeProjectSnapshot(root, request)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	content, err := canonicalProjectJSON(snapshot)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if outputPath == "" {
		_, _ = stdout.Write(content)
		return 0
	}
	if err := writeProjectJSON(resolveWithin(root, outputPath), content); err != nil {
		return writeCommandError(stderr, fmt.Errorf("writing the project snapshot: %w", err))
	}
	return 0
}

// writeProjectFile writes the snapshot bytes atomically, creating the
// directory first.
func writeProjectFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, content)
}
