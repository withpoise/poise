package stele

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
)

const (
	migrateCartPath    = "openspec/specs/cart/spec.md"
	migratePlainPath   = "openspec/specs/plain/spec.md"
	migrateChangePath  = "openspec/changes/grow/specs/cart/spec.md"
	migrateArchivePath = "openspec/changes/archive/2026-01-01-old/specs/cart/spec.md"
)

// migrationFixture writes a version 1 project: a targeted current
// specification with a Targets: line and a link, an unannotated one, a CRLF
// active change, and an archived change.
func migrationFixture(t *testing.T) (string, map[string]string) {
	t.Helper()
	root := fixtureRoot(t)
	files := map[string]string{
		migrateCartPath: "<!-- stele: spec v1; targets: ios, android -->\n# cart Specification\n\n## Requirements\n\n" +
			"### Requirement: Add items\nVerification-ID: req.cart.2b3c4d5e6f7a\nTargets: ios\n" +
			"The cart SHALL add an item.\n\n#### Scenario: Add one\nVerification-ID:   scn.cart.3c4d5e6f7a8b  \n" +
			"- **THEN** it holds it\n\n### Requirement: Remove items\nVerification-ID: req.cart.4d5e6f7a8b9c\n" +
			"Relies on: req.cart.2b3c4d5e6f7a (Add items)\nThe cart SHALL remove an item.\n\n" +
			"#### Scenario: Remove one\nVerification-ID: scn.cart.5e6f7a8b9c0d\n- **THEN** it is empty\n" +
			"Relies on: req.cart.2b3c4d5e6f7a stays text here\n",
		migratePlainPath: "# plain Specification\n\n### Requirement: Plain\nVerification-ID: req.plain.aaaaaaaaaaaa\n" +
			"The plain SHALL stay.\n",
		migrateChangePath: "<!-- stele: spec v1 -->\r\n## ADDED Requirements\r\n\r\n### Requirement: Clear\r\n" +
			"Verification-ID: req.cart.8b9c0d1e2f3a\r\nThe cart SHALL clear.\r\n\r\n#### Scenario: Clear\r\n" +
			"Verification-ID: scn.cart.9c0d1e2f3a4b\r\n- **THEN** it is empty",
		migrateArchivePath: "<!-- stele: spec v1 -->\n## ADDED Requirements\n### Requirement: Old\n" +
			"Verification-ID: req.cart.6f7a8b9c0d1e\n",
	}
	for path, content := range files {
		writeFixture(t, root, path, content)
	}
	return root, files
}

// @verifies scn.ids.2428e33398d4.unit
func TestMigrateConvertsCurrentSpecificationsAndActiveChanges(t *testing.T) {
	root, files := migrationFixture(t)
	code, stdout, stderr := runIdentities(t, "--root", root, "--migrate")
	if code != 0 || !strings.Contains(stdout, "migrated 3 specification files to format version 2") {
		t.Fatalf("migrate = %d, %q, %q", code, stdout, stderr)
	}
	want := map[string]string{
		migrateCartPath: strings.NewReplacer(
			"<!-- stele: spec v1;", "<!-- stele: spec v2;",
			"Verification-ID: req.cart.2b3c4d5e6f7a", "<!-- id: req.cart.2b3c4d5e6f7a -->",
			"Verification-ID:   scn.cart.3c4d5e6f7a8b  ", "<!-- id: scn.cart.3c4d5e6f7a8b -->",
			"Verification-ID: req.cart.4d5e6f7a8b9c", "<!-- id: req.cart.4d5e6f7a8b9c -->",
			"Relies on: req.cart.2b3c4d5e6f7a (Add items)", "<!-- relies-on: req.cart.2b3c4d5e6f7a (Add items) -->",
			"Verification-ID: scn.cart.5e6f7a8b9c0d", "<!-- id: scn.cart.5e6f7a8b9c0d -->",
		).Replace(files[migrateCartPath]),
		migratePlainPath: annotationCanonicalV2 + "\n" + strings.Replace(files[migratePlainPath],
			"Verification-ID: req.plain.aaaaaaaaaaaa", "<!-- id: req.plain.aaaaaaaaaaaa -->", 1),
		migrateChangePath: strings.NewReplacer("spec v1", "spec v2",
			"Verification-ID: req.cart.8b9c0d1e2f3a", "<!-- id: req.cart.8b9c0d1e2f3a -->",
			"Verification-ID: scn.cart.9c0d1e2f3a4b", "<!-- id: scn.cart.9c0d1e2f3a4b -->",
		).Replace(files[migrateChangePath]),
		migrateArchivePath: files[migrateArchivePath],
	}
	for path, content := range want {
		if got := readTestFile(t, root, path); got != content {
			t.Fatalf("%s =\n%q\nwant\n%q", path, got, content)
		}
	}
	if !strings.Contains(want[migrateCartPath], "Targets: ios\n") ||
		!strings.Contains(want[migrateCartPath], "\nRelies on: req.cart.2b3c4d5e6f7a stays text here\n") {
		t.Fatal("the fixture no longer keeps Targets: and a misplaced link visible")
	}
	code, stdout, _ = runIdentities(t, "--root", root, "--migrate", "--json")
	var result MigrationResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || code != 0 || len(result.Files) != 3 {
		t.Fatalf("second run = %d, %q, %v", code, stdout, err)
	}
	for _, file := range result.Files {
		if file.State != migrationUnchanged {
			t.Fatalf("second run changed %#v", file)
		}
	}
	if _, stdout, _ = runIdentities(t, "--root", root, "--migrate"); !strings.Contains(stdout,
		"every convertible specification file is format version 2 (3 files)") {
		t.Fatalf("human second run = %q", stdout)
	}
}

// @verifies scn.ids.5db1e2400079.unit
func TestMigrateLeavesFilesItCannotConvert(t *testing.T) {
	root, files := migrationFixture(t)
	unsupported := "<!-- stele: spec v3 -->\n## ADDED Requirements\n"
	stuck := "<!-- stele: spec v1 -->\n### Requirement: Wish\nVerification-ID: req.wish.1e2f3a4b5c6d\n" +
		"Relies on: req.cart.2b3c4d5e6f7a (Add -- items)\n"
	misplaced := "# misplaced\n" + annotationCanonical + "\n"
	writeFixture(t, root, "openspec/changes/grow/specs/newer/spec.md", unsupported)
	writeFixture(t, root, "openspec/specs/wish/spec.md", stuck)
	writeFixture(t, root, "openspec/specs/moved/spec.md", misplaced)
	code, stdout, stderr := runIdentities(t, "--root", root, "--migrate", "--json")
	var result MigrationResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || code != 1 || result.Verdict != "fail" {
		t.Fatalf("migrate = %d, %q, %q", code, stdout, stderr)
	}
	states := map[string]MigrationFile{}
	for _, file := range result.Files {
		states[file.Path] = file
	}
	for path, want := range map[string]MigrationFile{
		"openspec/changes/grow/specs/newer/spec.md": {State: migrationLeft, Line: 1},
		"openspec/specs/wish/spec.md":               {State: migrationLeft, Line: 4},
		"openspec/specs/moved/spec.md":              {State: migrationLeft, Line: 2},
		migrateCartPath:                             {State: migrationMigrated},
		migrateChangePath:                           {State: migrationMigrated},
	} {
		got := states[path]
		if got.State != want.State || got.Line != want.Line || (want.State == migrationLeft) == (got.Reason == "") {
			t.Fatalf("%s = %#v", path, got)
		}
	}
	for path, content := range map[string]string{
		"openspec/changes/grow/specs/newer/spec.md": unsupported, "openspec/specs/wish/spec.md": stuck,
		"openspec/specs/moved/spec.md": misplaced, migrateArchivePath: files[migrateArchivePath],
	} {
		if readTestFile(t, root, path) != content {
			t.Fatalf("migrate changed %s", path)
		}
	}
	_, stdout, _ = runIdentities(t, "--root", root, "--migrate")
	if !strings.Contains(stdout, "LEFT openspec/specs/wish/spec.md:4") ||
		!strings.Contains(stdout, "some specification files were left unchanged") {
		t.Fatalf("human output = %q", stdout)
	}
}

func TestMigrateReportsFilesystemFailures(t *testing.T) {
	root, _ := migrationFixture(t)
	original := writeSpecFile
	t.Cleanup(func() { writeSpecFile = original })
	writeSpecFile = func(string, []byte, fs.FileMode) error { return errors.New("disk full") }
	if code, _, stderr := runIdentities(t, "--root", root, "--migrate"); code != 2 ||
		!strings.Contains(stderr, "disk full") {
		t.Fatalf("a failed write = %d, %q", code, stderr)
	}
	writeSpecFile = original
	originalRead := readSpecFile
	t.Cleanup(func() { readSpecFile = originalRead })
	readSpecFile = func(string) ([]byte, error) { return nil, errors.New("unreadable") }
	if _, err := migrateIdentities(root, everyScope(root, verificationScope{}), false); err == nil {
		t.Fatal("an unreadable file did not fail the migration")
	}
	renderMigration(io.Discard, MigrationResult{Mode: "check"})
}

// @verifies scn.specsources.68c011533a0d.unit
func TestMigrateConvertsSourceLines(t *testing.T) {
	root := fixtureRoot(t)
	path := "openspec/changes/hold/specs/holds/spec.md"
	original := visibleSpec(sourceSpecV2(
		[]string{"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->"}, nil))
	original = strings.ReplaceAll(original, "\n", "\r\n")
	writeFixture(t, root, path, original)
	if code, stdout, stderr := runIdentities(t, "--root", root, "--migrate"); code != 0 {
		t.Fatalf("migrate = %d, %q, %q", code, stdout, stderr)
	}
	want := strings.NewReplacer(
		"<!-- stele: spec v1 -->", "<!-- stele: spec v2 -->",
		"Verification-ID: req.holds.333333333333", "<!-- id: req.holds.333333333333 -->",
		"Verification-ID: scn.holds.444444444444", "<!-- id: scn.holds.444444444444 -->",
		"Source: legacy reserve rule legacy:app/models/hold.rb#L10-L42",
		"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->",
	).Replace(original)
	if migrated := readTestFile(t, root, path); migrated != want {
		t.Fatalf("migrated:\n%q\nwant:\n%q", migrated, want)
	}
	parsed, err := parseScopeSpecs(root, changeScope("hold"))
	if err != nil {
		t.Fatal(err)
	}
	if sources := parsed.Requirements[0].Sources; len(sources) != 1 || sources[0].Reference != "reserve rule" ||
		sources[0].Locator != "app/models/hold.rb#L10-L42" {
		t.Fatalf("sources after migration = %#v", sources)
	}
}
