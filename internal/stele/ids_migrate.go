package stele

import (
	"fmt"
	"io"
	"strings"
)

// Migration states of a specification file.
const (
	migrationMigrated  = "migrated"
	migrationUnchanged = "unchanged"
	migrationLeft      = "left"
)

// MigrationFile is one specification file of a `stele ids --migrate` run.
// State is migrated, unchanged, or left; a left file names why and where.
type MigrationFile struct {
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Line   int    `json:"line,omitempty"`
}

// MigrationResult reports a migration to format version 2. In check mode a
// migrated file is one the migration would change.
type MigrationResult struct {
	SchemaVersion int             `json:"schemaVersion"`
	Mode          string          `json:"mode"`
	Verdict       string          `json:"verdict"`
	Files         []MigrationFile `json:"files"`
}

// plannedMigration is a file's migration entry and, when it changes, its new
// content.
type plannedMigration struct {
	file    string
	entry   MigrationFile
	content string
}

// migrateIdentities converts every specification file of the scopes to
// format version 2: each Verification-ID and link line becomes its comment on
// the same line, and the annotation declares v2. A file it cannot convert
// whole is left unchanged. It writes nothing when checking, and only after
// every file was planned otherwise.
//
// @implements req.ids.66fdbdbfb71a
func migrateIdentities(root string, scopes []verificationScope, check bool) (MigrationResult, error) {
	result := MigrationResult{
		SchemaVersion: 1, Mode: choose(check, "check", "write"), Verdict: "pass", Files: []MigrationFile{},
	}
	planned := make([]plannedMigration, 0)
	for _, scope := range scopes {
		for _, file := range scope.spec().SpecFiles(root, scope) {
			plan, err := planMigration(root, scope, file)
			if err != nil {
				return result, err
			}
			planned = append(planned, plan)
			result.Files = append(result.Files, plan.entry)
			if plan.entry.State == migrationLeft || (check && plan.entry.State == migrationMigrated) {
				result.Verdict = "fail"
			}
		}
	}
	if check {
		return result, nil
	}
	for _, plan := range planned {
		if plan.entry.State != migrationMigrated {
			continue
		}
		if err := writeSpecFile(plan.file, []byte(plan.content), 0o644); err != nil {
			return result, err
		}
	}
	return result, nil
}

// planMigration plans the conversion of one file.
func planMigration(root string, scope verificationScope, file string) (plannedMigration, error) {
	content, err := readSpecFile(file)
	if err != nil {
		return plannedMigration{}, err
	}
	name, _, _ := scopeName(scope)
	path := repositoryPath(root, file)
	plan := plannedMigration{file: file, entry: MigrationFile{Scope: name, Path: path, State: migrationUnchanged}}
	classifier := classifyAnnotation(path, string(content))
	annotation := classifier.result()
	switch annotation.State {
	case annotationMalformed, annotationUnsupported:
		plan.entry.State, plan.entry.Reason, plan.entry.Line = migrationLeft, annotationProblem[annotation.State], 1
		return plan, nil
	case annotationMisplaced:
		plan.entry.State, plan.entry.Reason = migrationLeft, annotationProblem[annotation.State]
		plan.entry.Line = classifier.misplaced[0]
		return plan, nil
	}
	converted, _, left := convertMetadataForm(string(content), metadataHidden)
	if len(left) > 0 {
		plan.entry.State, plan.entry.Line = migrationLeft, left[0]
		plan.entry.Reason = "holds a Verification-ID or link whose value contains `--`, which a comment cannot hold"
		return plan, nil
	}
	switch {
	case annotation.State == annotationMissing:
		targets := capabilityTargets(root, scope, scope.spec().Capability(scope, path))
		converted = insertTargetedAnnotation(converted, targets, annotationVersionV2)
	case annotation.Version != annotationVersionV2:
		converted = setAnnotationVersion(converted, annotationVersionV2)
	}
	if converted != string(content) {
		plan.entry.State, plan.content = migrationMigrated, converted
	}
	return plan, nil
}

// setAnnotationVersion replaces the version of a valid first-line annotation,
// keeping every other byte of the line and the file.
func setAnnotationVersion(content, version string) string {
	body := strings.TrimPrefix(content, byteOrderMark)
	bom := content[:len(content)-len(body)]
	first := lineText(splitLinesKeepEnds(body)[0])
	match := annotationPattern.FindStringSubmatchIndex(first)
	return bom + first[:match[2]] + version + body[match[3]:]
}

func identityMigrationCommand(parsed options, stdout, stderr io.Writer) int {
	result, err := migrateIdentities(parsed.root, everyScope(parsed.root, parsed.baseScope()), parsed.check)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.json {
		writeMachineJSON(stdout, result)
	} else {
		renderMigration(stdout, result)
	}
	return resultExitCode(result.Verdict == "pass")
}

func renderMigration(stdout io.Writer, result MigrationResult) {
	migrated := 0
	for _, file := range result.Files {
		if file.State == migrationMigrated {
			migrated++
		}
	}
	switch {
	case result.Mode == "check" && migrated > 0:
		_, _ = fmt.Fprintf(stdout, "✗ %d specification files are not format version 2 yet\n", migrated)
	case migrated > 0:
		_, _ = fmt.Fprintf(stdout, "✓ migrated %d specification files to format version 2\n", migrated)
	default:
		_, _ = fmt.Fprintf(stdout, "✓ every convertible specification file is format version 2 (%d files)\n",
			len(result.Files))
	}
	for _, file := range result.Files {
		switch file.State {
		case migrationMigrated:
			_, _ = fmt.Fprintf(stdout, "  %s %s\n", choose(result.Mode == "check", "WOULD MIGRATE", "migrated"),
				file.Path)
		case migrationLeft:
			_, _ = fmt.Fprintf(stdout, "  LEFT %s:%d %s\n", file.Path, file.Line, file.Reason)
		}
	}
	if result.Verdict == "fail" && result.Mode == "write" {
		_, _ = fmt.Fprintln(stdout, "✗ some specification files were left unchanged; fix them and run again")
	}
}
