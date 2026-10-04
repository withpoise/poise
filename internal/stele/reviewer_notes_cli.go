package stele

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// NotesCleared is what clearing annotations answers: the IDs it
// removed.
type NotesCleared struct {
	SchemaVersion int      `json:"schemaVersion"`
	Cleared       []string `json:"cleared"`
}

// annotationsCommand runs `stele annotations`: list the project's reviewer
// notes, or clear a change's or the named ones.
//
// @implements req.reviewerannotations.229328f3af60
func annotationsCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	clearing := len(arguments) > 0 && arguments[0] == "clear"
	if clearing {
		arguments = arguments[1:]
	}
	var selection NoteSelection
	var jsonOutput bool
	flags := flag.NewFlagSet("annotations", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", root, "project root")
	flags.StringVar(&selection.Change, "change", "", "a change's annotations")
	flags.Var(listFlag{values: &selection.IDs}, "id", "annotation ID to clear")
	flags.BoolVar(&jsonOutput, "json", false, "JSON output")
	if err := flags.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	switch {
	case flags.NArg() > 0:
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(flags.Args(), " ")))
	case !clearing && len(selection.IDs) > 0:
		return writeCommandError(stderr, errors.New("--id belongs to `stele annotations clear`"))
	case clearing:
		return clearAnnotationsCommand(root, selection, jsonOutput, stdout, stderr)
	}
	list, err := ListNotes(root, selection.Change)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if jsonOutput {
		writeMachineJSON(stdout, list)
		return 0
	}
	renderNotes(stdout, list)
	return 0
}

// clearAnnotationsCommand removes annotations: exit 1 for an unknown ID, 2
// for an invalid invocation.
func clearAnnotationsCommand(
	root string, selection NoteSelection, jsonOutput bool, stdout, stderr io.Writer,
) int {
	cleared, err := ClearNotes(root, selection)
	var missing *NoteNotFoundError
	switch {
	case errors.As(err, &missing):
		_, _ = fmt.Fprintf(stderr, "stele: %s\n", err)
		return 1
	case err != nil:
		return writeCommandError(stderr, err)
	case jsonOutput:
		writeMachineJSON(stdout, NotesCleared{SchemaVersion: 1, Cleared: cleared})
	default:
		_, _ = fmt.Fprintf(stdout, "Cleared %d %s.\n", len(cleared), choose(len(cleared) == 1, "annotation",
			"annotations"))
	}
	return 0
}

// renderNotes prints each annotation on two lines, and says when its
// text no longer matches.
func renderNotes(stdout io.Writer, list NoteList) {
	if len(list.Annotations) == 0 {
		_, _ = fmt.Fprintln(stdout, "No annotations.")
		return
	}
	for _, annotation := range list.Annotations {
		anchor := annotation.Anchor
		where := anchor.Kind
		if anchor.ID != "" {
			where += " " + anchor.ID
		}
		if annotation.Change != "" {
			where += " of " + annotation.Change
		}
		_, _ = fmt.Fprintf(stdout, "%s  %s  %s  by %s%s\n", annotation.ID, where, noteLocation(annotation),
			annotation.Author, noteStatusLabel(annotation.Current))
		_, _ = fmt.Fprintf(stdout, "  %s\n", strings.ReplaceAll(annotation.Note, "\n", "\n  "))
	}
}

// noteLocation is where an annotation's text is now, as path:line.
func noteLocation(annotation ListedNote) string {
	current := annotation.Current
	if current.Status == anchorMissing {
		return annotation.Anchor.Path
	}
	if current.Line > 0 {
		return fmt.Sprintf("%s:%d", current.Path, current.Line)
	}
	return current.Path
}

// noteStatusLabel marks an annotation whose text is no longer where it
// was.
func noteStatusLabel(current NoteCurrent) string {
	switch current.Status {
	case anchorMoved:
		return "  (text moved)"
	case anchorChanged:
		return "  (text changed" + choose(current.Fallback != "", ", showing the "+current.Fallback, "") + ")"
	case anchorMissing:
		return "  (missing)"
	}
	return ""
}
