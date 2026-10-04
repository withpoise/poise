package stele

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// Reviewer annotations are notes a person leaves on a change, requirement,
// scenario, step, or text while reviewing, as context a coding agent picks
// up while it works. The host holds them in the user's state directory, per
// project; they are never in the repository, and nothing deterministic
// reads them: an annotation changes no digest, verdict, or stage.

const (
	noteSchemaVersion = 1
	noteTextLimit     = 4000
	noteQuoteLimit    = 2000
	noteContextLimit  = 500

	// noteNotice says what an annotation is, on every listing.
	noteNotice = "An annotation is context for an agent, never a decision. It changes no stage."
)

// Anchor kinds.
const (
	anchorChange      = "change"
	anchorRequirement = "requirement"
	anchorScenario    = "scenario"
	anchorStep        = "step"
	anchorText        = "text"
)

var noteKinds = []string{anchorChange, anchorRequirement, anchorScenario, anchorStep, anchorText}

// Statuses of a resolved anchor.
const (
	anchorMatches = "matches"
	anchorMoved   = "moved"
	anchorChanged = "changed"
	anchorMissing = "missing"
)

// NoteAnchor is what an annotation points at: the Verification-ID it
// belongs to, a file, and the text with the text around it.
type NoteAnchor struct {
	Kind   string `json:"kind"`
	ID     string `json:"id,omitempty"`
	Path   string `json:"path"`
	Line   int    `json:"line,omitempty"`
	Quote  string `json:"quote,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Suffix string `json:"suffix,omitempty"`
}

// ReviewerNote is one stored note.
type ReviewerNote struct {
	ID        string     `json:"id"`
	Change    string     `json:"change,omitempty"`
	Anchor    NoteAnchor `json:"anchor"`
	Note      string     `json:"note"`
	Author    string     `json:"author"`
	CreatedAt string     `json:"createdAt"`
}

// noteDocument is the stored form of a project's annotations.
type noteDocument struct {
	SchemaVersion int            `json:"schemaVersion"`
	Annotations   []ReviewerNote `json:"annotations"`
}

// NoteCurrent is where an annotation's text is now.
type NoteCurrent struct {
	Status   string `json:"status"`
	Path     string `json:"path,omitempty"`
	Line     int    `json:"line,omitempty"`
	Text     string `json:"text"`
	Fallback string `json:"fallback,omitempty"`
}

// ListedNote is an annotation with where its text is now.
type ListedNote struct {
	ReviewerNote
	Current NoteCurrent `json:"current"`
}

// NoteList is what the hosts, `stele annotations --json`, and MCP
// answer.
type NoteList struct {
	SchemaVersion int          `json:"schemaVersion"`
	Notice        string       `json:"notice"`
	Annotations   []ListedNote `json:"annotations"`
}

// NoteRefusedError refuses an annotation operation; nothing was
// written.
type NoteRefusedError struct{ Reason string }

func (refused *NoteRefusedError) Error() string { return refused.Reason }

func refuseNote(format string, arguments ...any) error {
	return &NoteRefusedError{Reason: fmt.Sprintf(format, arguments...)}
}

// NoteNotFoundError names an annotation ID that is not stored.
type NoteNotFoundError struct{ ID string }

func (missing *NoteNotFoundError) Error() string {
	return fmt.Sprintf("no annotation %q; nothing was removed", missing.ID)
}

// noteClock, newNoteID, and createNoteDirectory are replaced by tests.
var (
	createNoteDirectory = os.MkdirAll
	noteClock           = time.Now
	newNoteID           = func() string {
		var random [8]byte
		_, _ = rand.Read(random[:]) // Reading from the system's random source does not fail.
		return "ann-" + hex.EncodeToString(random[:])
	}
)

// noteDirectory is the user's state directory for annotations; tests
// replace it.
var noteDirectory = defaultNoteDirectory

// defaultNoteDirectory is the state directory of the user running Stele.
func defaultNoteDirectory() (string, error) {
	home, _ := os.UserHomeDir()     // Without a home the directory below is not absolute and is refused.
	config, _ := os.UserConfigDir() // The same.
	directory := noteDirectoryIn(runtime.GOOS, home, config, os.Getenv("XDG_STATE_HOME"))
	if !filepath.IsAbs(directory) {
		return "", errors.New("there is no user state directory for annotations; set HOME")
	}
	return directory, nil
}

// noteDirectoryIn is where annotations live on a platform: the
// application support directory on macOS (the user configuration
// directory), the XDG state directory on Linux, and the user configuration
// directory elsewhere.
//
// @implements req.reviewerannotations.33e524f14215
func noteDirectoryIn(goos, home, config, stateHome string) string {
	if goos == "linux" {
		if !filepath.IsAbs(stateHome) {
			stateHome = filepath.Join(home, ".local", "state")
		}
		return filepath.Join(stateHome, "stele", "annotations")
	}
	return filepath.Join(config, "Stele", "annotations")
}

// notePath is the document of a project: the digest of its absolute
// root with symbolic links resolved, in the state directory.
func notePath(root string) (string, error) {
	canonical, err := canonicalRoot(root)
	if err != nil {
		return "", err
	}
	directory, err := noteDirectory()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(canonical))
	return filepath.Join(directory, hex.EncodeToString(digest[:])+".json"), nil
}

// canonicalRoot is a project's absolute root with symbolic links resolved.
func canonicalRoot(root string) (string, error) {
	absolute, err := absolutePath(root)
	if err != nil {
		return "", err
	}
	if canonical, resolveErr := filepath.EvalSymlinks(absolute); resolveErr == nil {
		absolute = canonical
	}
	return absolute, nil
}

// loadNotes reads a project's document, or an empty one when it has
// none. A document that cannot be read is refused by name, never replaced.
func loadNotes(path string) (noteDocument, error) {
	empty := noteDocument{SchemaVersion: noteSchemaVersion, Annotations: []ReviewerNote{}}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	var document noteDocument
	if err == nil {
		err = decodeStrict(content, &document)
	}
	if err == nil && document.SchemaVersion != noteSchemaVersion {
		err = fmt.Errorf("schema version %d is not supported", document.SchemaVersion)
	}
	if err != nil {
		return empty, fmt.Errorf("the annotation document %s cannot be read, so it was left unchanged: %w", path, err)
	}
	if document.Annotations == nil {
		document.Annotations = []ReviewerNote{}
	}
	return document, nil
}

// changeNotes applies one change to a project's document under the
// annotation lock, through a temporary file and a rename. Nothing is written
// when the change returns an error.
//
// @implements req.reviewerannotations.33e524f14215
func changeNotes(root string, change func(*noteDocument) error) error {
	path, err := notePath(root)
	if err != nil {
		return err
	}
	release, err := lockProject(root, "annotations", syscall.LOCK_EX)
	if err != nil {
		return err
	}
	defer release()
	document, err := loadNotes(path)
	if err != nil {
		return err
	}
	if err := change(&document); err != nil {
		return err
	}
	if err := createNoteDirectory(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeJSON(path, document)
}

// NoteCreation is a note a person made, by the surface they used.
type NoteCreation struct {
	Root   string
	Change string
	Anchor NoteAnchor
	Note   string
	Author string
}

// validNoteText accepts 1 to limit characters of plain text without
// control characters other than line breaks and tabs.
func validNoteText(field, text string, limit int) error {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || len([]rune(trimmed)) > limit ||
		strings.ContainsFunc(trimmed, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return refuseNote("the %s must be 1 to %d characters of plain text", field, limit)
	}
	return nil
}

// validateNoteFields checks what needs no file: kind, text limits,
// and the shape of the path and line.
func validateNoteFields(creation NoteCreation) error {
	anchor := creation.Anchor
	if !slices.Contains(noteKinds, anchor.Kind) {
		return refuseNote("unknown anchor kind %q; use %s", anchor.Kind, strings.Join(noteKinds, ", "))
	}
	if err := validateReviewer(creation.Author); err != nil {
		return refuseNote("the author is not valid: %s", err)
	}
	if err := validNoteText("note", creation.Note, noteTextLimit); err != nil {
		return err
	}
	if len([]rune(anchor.Quote)) > noteQuoteLimit {
		return refuseNote("the quote must be at most %d characters", noteQuoteLimit)
	}
	if len([]rune(anchor.Prefix)) > noteContextLimit || len([]rune(anchor.Suffix)) > noteContextLimit {
		return refuseNote("the prefix and the suffix must be at most %d characters", noteContextLimit)
	}
	if anchor.Line < 0 {
		return refuseNote("the line must be a positive whole number")
	}
	if !filepath.IsLocal(filepath.FromSlash(anchor.Path)) {
		return refuseNote("the path %q must be a path inside the project", anchor.Path)
	}
	return nil
}

// insideProject reports whether a project-relative path stays inside the
// project, also through symbolic links: the nearest existing part of the
// path must resolve below the project's root.
func insideProject(root, path string) bool {
	canonical, _ := canonicalRoot(root) // Validated paths are inside a root that exists.
	current := filepath.Join(canonical, filepath.FromSlash(path))
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			relative, _ := filepath.Rel(canonical, resolved) // Both are absolute.
			return filepath.IsLocal(relative)
		}
		current = filepath.Dir(current)
	}
}

// CreateNote stores a note whose anchor names a Verification-ID that
// exists and a path inside the project, and answers it with where its text
// is now.
//
// @implements req.reviewerannotations.1f52e798d1f0
func CreateNote(creation NoteCreation) (ListedNote, error) {
	if err := validateNoteFields(creation); err != nil {
		return ListedNote{}, err
	}
	project, err := loadNoteProject(creation.Root)
	if err != nil {
		return ListedNote{}, err
	}
	if err := project.validate(creation); err != nil {
		return ListedNote{}, err
	}
	creation.Anchor.Path = filepath.ToSlash(filepath.Clean(filepath.FromSlash(creation.Anchor.Path)))
	annotation := ReviewerNote{
		ID: newNoteID(), Change: creation.Change, Anchor: creation.Anchor,
		Note: strings.TrimSpace(creation.Note), Author: strings.TrimSpace(creation.Author),
		CreatedAt: noteClock().UTC().Format(eventTimeLayout),
	}
	err = changeNotes(creation.Root, func(document *noteDocument) error {
		document.Annotations = append(document.Annotations, annotation)
		return nil
	})
	if err != nil {
		return ListedNote{}, err
	}
	return project.list(annotation), nil
}

// NoteSelection says which annotations to remove: a change's, or the
// named ones.
type NoteSelection struct {
	Change string
	IDs    []string
}

// ClearNotes removes a change's annotations or the named ones and
// returns the IDs it removed. A named ID that is not stored refuses the
// whole call.
//
// @implements req.reviewerannotations.33e524f14215
func ClearNotes(root string, selection NoteSelection) ([]string, error) {
	if (selection.Change == "") == (len(selection.IDs) == 0) {
		return nil, refuseNote("name exactly one of a change or annotation IDs")
	}
	cleared := []string{}
	err := changeNotes(root, func(document *noteDocument) error {
		kept := make([]ReviewerNote, 0, len(document.Annotations))
		for _, id := range selection.IDs {
			if !slices.ContainsFunc(document.Annotations,
				func(annotation ReviewerNote) bool { return annotation.ID == id }) {
				return &NoteNotFoundError{ID: id}
			}
		}
		for _, annotation := range document.Annotations {
			named := slices.Contains(selection.IDs, annotation.ID)
			if named || (selection.Change != "" && annotation.Change == selection.Change) {
				cleared = append(cleared, annotation.ID)
			} else {
				kept = append(kept, annotation)
			}
		}
		document.Annotations = kept
		return nil
	})
	return cleared, err
}

// ListNotes lists the project's annotations, or a change's, oldest
// first, each with where its text is now.
//
// @implements req.reviewerannotations.00552ac9c79a
// @implements req.reviewerannotations.d9fc0d8a4669
func ListNotes(root, change string) (NoteList, error) {
	path, err := notePath(root)
	if err != nil {
		return NoteList{}, err
	}
	document, err := loadNotes(path)
	if err != nil {
		return NoteList{}, err
	}
	list := NoteList{SchemaVersion: 1, Notice: noteNotice, Annotations: []ListedNote{}}
	project, err := loadNoteProject(root)
	if err != nil {
		return NoteList{}, err
	}
	for _, annotation := range document.Annotations {
		if change == "" || annotation.Change == change {
			list.Annotations = append(list.Annotations, project.list(annotation))
		}
	}
	return list, nil
}
