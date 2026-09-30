package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const annotatedSpecBody = `## ADDED Requirements

### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the stored value.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb

- **WHEN** a value is stored
- **THEN** it is returned
`

const exampleSpecPath = "openspec/changes/example/specs/demo/spec.md"

// parseExample writes one delta spec with the given first lines and parses it.
func parseExample(t *testing.T, head string) ParsedSpecs {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, exampleSpecPath, head+annotatedSpecBody)
	parsed, err := ParseSpecs(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Requirements) != 1 || parsed.Requirements[0].ID != "req.demo.aaaaaaaaaaaa" ||
		len(parsed.Requirements[0].Scenarios) != 1 {
		t.Fatalf("the annotation changed how the file is read: %#v", parsed.Requirements)
	}
	return parsed
}

func annotationDiagnostics(parsed ParsedSpecs) []Diagnostic {
	found := make([]Diagnostic, 0)
	for _, item := range parsed.Diagnostics {
		if strings.HasPrefix(item.Code, "SPEC_ANNOTATION_") {
			found = append(found, item)
		}
	}
	return found
}

func onlyAnnotation(t *testing.T, parsed ParsedSpecs) SpecAnnotation {
	t.Helper()
	if len(parsed.Annotations) != 1 || parsed.Annotations[0].Path != exampleSpecPath {
		t.Fatalf("annotations = %#v", parsed.Annotations)
	}
	return parsed.Annotations[0]
}

// @verifies scn.specannotation.0de8bd2cbe54.unit
func TestRecognizesTheCanonicalAnnotation(t *testing.T) {
	parsed := parseExample(t, "<!-- stele: spec v1 -->\n")
	if annotation := onlyAnnotation(t, parsed); annotation.State != annotationAnnotated || annotation.Version != "v1" {
		t.Fatalf("canonical annotation = %#v", annotation)
	}
	if found := annotationDiagnostics(parsed); len(found) != 0 {
		t.Fatalf("canonical annotation reports %#v", found)
	}
}

// @verifies scn.specannotation.0de8bd2cbe54.unit
func TestRecognizesTheVersion2Annotation(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, exampleSpecPath, hideMetadata(annotationCanonical+"\n"+annotatedSpecBody))
	parsed, err := ParseSpecs(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	if annotation := onlyAnnotation(t, parsed); annotation.State != annotationAnnotated || annotation.Version != "v2" {
		t.Fatalf("version 2 annotation = %#v", annotation)
	}
	if len(parsed.Diagnostics) != 0 || parsed.Requirements[0].ID != "req.demo.aaaaaaaaaaaa" {
		t.Fatalf("version 2 specification = %#v, %#v", parsed.Diagnostics, parsed.Requirements)
	}
}

// @verifies scn.specannotation.0d7c07caa518.unit
func TestAnnotationToleratesWhitespaceLineEndingsAndByteOrderMark(t *testing.T) {
	head := byteOrderMark + "  <!--stele:   spec\tv1-->\r\n"
	parsed := parseExample(t, head)
	if annotation := onlyAnnotation(t, parsed); annotation.State != annotationAnnotated || annotation.Version != "v1" {
		t.Fatalf("tolerated annotation = %#v", annotation)
	}
	if found := annotationDiagnostics(parsed); len(found) != 0 {
		t.Fatalf("tolerated annotation reports %#v", found)
	}
	for _, line := range []string{
		"<!-- stele: spec v1 -->",
		"\t<!--\tstele:\tspec  v1\t-->\t",
		"<!--stele:spec v1-->",
	} {
		if result := classifyAnnotation("spec.md", line+"\r\n# Title").result(); result.State != annotationAnnotated {
			t.Fatalf("%q = %#v", line, result)
		}
	}
}

// @verifies scn.specannotation.6434ff2d493c.unit
func TestAnnotationFieldsAreIgnoredWithAWarning(t *testing.T) {
	plain := parseExample(t, "<!-- stele: spec v1 -->\n")
	root := fixtureRoot(t)
	writeFixture(t, root, exampleSpecPath, "<!-- stele: spec v1; targets: vscode, zed; owner -->\n"+annotatedSpecBody)
	editors := map[string]string{"vscode": "vscode/**", "zed": "zed/**"}
	parsed := parseTargetedScope(t, root, changeScope("example"), editors)
	annotation := onlyAnnotation(t, parsed)
	if annotation.State != annotationAnnotated || annotation.Version != "v1" ||
		!slices.Equal(annotation.Targets, []string{"vscode", "zed"}) {
		t.Fatalf("annotation with fields = %#v", annotation)
	}
	found := annotationDiagnostics(parsed)
	if len(found) != 1 || found[0].Code != "SPEC_ANNOTATION_FIELD_IGNORED" || found[0].Severity != "warning" ||
		!strings.Contains(found[0].Message, `"owner"`) {
		t.Fatalf("expected one warning for owner and none for targets, got %#v", found)
	}
	if errors, _, verdict := diagnosticSummary(parsed.Diagnostics); errors != 0 || verdict != "pass" ||
		len(parsed.Requirements) != len(plain.Requirements) ||
		parsed.Requirements[0].Text != plain.Requirements[0].Text {
		t.Fatalf("fields changed verification: %#v", parsed)
	}
	if scenario := parsed.Requirements[0].Scenarios[0]; !scenario.Targeted ||
		!slices.Equal(scenario.Targets, []string{"vscode", "zed"}) {
		t.Fatalf("the declared targets did not apply: %#v", scenario)
	}

	for line, want := range map[string]string{
		"<!-- stele: spec v1; a: b -- c -->":   `"a: b -- c"`,
		"<!-- stele: spec v1; ; Owner: me -->": `""`,
	} {
		classifier := classifyAnnotation("spec.md", line)
		if classifier.result().State != annotationAnnotated || len(classifier.fields) == 0 ||
			!strings.Contains(classifier.diagnostics("fix")[0].Message, want) {
			t.Fatalf("%q = %#v, %#v", line, classifier.result(), classifier.fields)
		}
	}
	repeated := classifyAnnotation("spec.md", "<!-- stele: spec v1;targets:x;targets:y-->").diagnostics("fix")
	if len(repeated) != 1 || repeated[0].Code != "SPEC_TARGETS_MALFORMED" ||
		!strings.Contains(repeated[0].Message, "more than once") {
		t.Fatalf("a repeated targets field = %#v", repeated)
	}
}

// @verifies scn.specannotation.c1a89d2bc235.unit
func TestUnsupportedAnnotationVersionFails(t *testing.T) {
	parsed := parseExample(t, "<!-- stele: spec v3 -->\n")
	annotation := onlyAnnotation(t, parsed)
	if annotation.State != annotationUnsupported || annotation.Version != "v3" {
		t.Fatalf("unsupported annotation = %#v", annotation)
	}
	found := annotationDiagnostics(parsed)
	if len(found) != 1 || found[0].Code != "SPEC_ANNOTATION_UNSUPPORTED" || found[0].Severity != "error" ||
		!strings.Contains(found[0].Message, exampleSpecPath) || !strings.Contains(found[0].Message, "v3") {
		t.Fatalf("unsupported diagnostics = %#v", found)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("an unsupported version did not fail verification")
	}
}

// @verifies scn.specannotation.10178af5c550.unit
func TestMalformedAnnotationFails(t *testing.T) {
	for _, line := range []string{
		"<!-- stele: spec -->",
		"<!-- stele: specification v1 -->",
		"<!-- stele: spec v1",
		"<!-- stele: spec v1 --> trailing",
		"<!-- stele: spec v1x -->",
		"<!-- stele: Spec v1 -->",
	} {
		parsed := parseExample(t, line+"\n")
		annotation := onlyAnnotation(t, parsed)
		if annotation.State != annotationMalformed || annotation.Version != "" {
			t.Fatalf("%q = %#v", line, annotation)
		}
		found := annotationDiagnostics(parsed)
		if len(found) != 1 || found[0].Code != "SPEC_ANNOTATION_MALFORMED" || found[0].Severity != "error" ||
			!strings.Contains(found[0].Message, exampleSpecPath) {
			t.Fatalf("%q diagnostics = %#v", line, found)
		}
		if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
			t.Fatalf("%q did not fail verification", line)
		}
	}
	// Other first-line comments, including a capitalized marker, are not annotations.
	for _, line := range []string{"<!-- a note -->", "<!-- Stele: spec v1 -->", "# Title"} {
		if state := classifyAnnotation("spec.md", line).result().State; state != annotationMissing {
			t.Fatalf("%q = %s", line, state)
		}
	}
}

// @verifies scn.specannotation.2681b7fc2880.unit
func TestAnnotationBelowTheFirstLineIsMisplaced(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, exampleSpecPath, "# Demo\n\n<!-- stele: spec v1 -->\n"+annotatedSpecBody)
	policies := map[string]string{"": "warning", unannotatedWarn: "warning", unannotatedError: "error"}
	for policy, severity := range policies {
		parsed, err := parseScopeSpecs(root, verificationScope{changeID: "example", unannotated: policy})
		if err != nil {
			t.Fatal(err)
		}
		if annotation := onlyAnnotation(t, parsed); annotation.State != annotationMisplaced {
			t.Fatalf("misplaced annotation = %#v", annotation)
		}
		found := annotationDiagnostics(parsed)
		if len(found) != 1 || found[0].Code != "SPEC_ANNOTATION_MISPLACED" || found[0].Source.Line != 3 ||
			found[0].Severity != severity || !strings.Contains(found[0].Message, "line 3") {
			t.Fatalf("policy %q diagnostics = %#v", policy, found)
		}
	}

	// A later annotation line is not misplaced when the first line is valid.
	if state := classifyAnnotation("spec.md", annotationCanonical+"\n"+annotationCanonical).result().State; state !=
		annotationAnnotated {
		t.Fatalf("duplicate annotation = %s", state)
	}
}

func runAnnotate(t *testing.T, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"annotate"}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// @verifies scn.specannotation.c1e6a83408c6.unit
func TestAnnotatePreservesEveryOtherByte(t *testing.T) {
	root := fixtureRoot(t)
	crlf := "## ADDED Requirements\r\n\r\n### Requirement: Keep\r\n" +
		"The system SHALL keep bytes.\r\n\r\n#### Scenario: Kept"
	annotated := annotationCanonical + "\n## ADDED Requirements\n"
	writeFixture(t, root, "openspec/changes/example/specs/crlf/spec.md", crlf)
	writeFixture(t, root, "openspec/changes/example/specs/done/spec.md", annotated)

	code, stdout, stderr := runAnnotate(t, "--root", root, "--change", "example")
	if code != 0 || !strings.Contains(stdout, "annotated 1 specification files") ||
		!strings.Contains(stdout, "annotated openspec/changes/example/specs/crlf/spec.md") ||
		strings.Contains(stdout, "specs/done/spec.md") {
		t.Fatalf("annotate = %d, %q, %q", code, stdout, stderr)
	}
	if content := readTestFile(t, root, "openspec/changes/example/specs/crlf/spec.md"); content !=
		annotationCanonicalV2+"\r\n"+crlf {
		t.Fatalf("unexpected bytes: %q", content)
	}
	if readTestFile(t, root, "openspec/changes/example/specs/done/spec.md") != annotated {
		t.Fatal("an annotated file changed")
	}

	for content, want := range map[string]string{
		"":                           annotationCanonicalV2 + "\n",
		"# Title":                    annotationCanonicalV2 + "\n# Title",
		byteOrderMark + "# A\r\nB\n": byteOrderMark + annotationCanonicalV2 + "\r\n# A\r\nB\n",
	} {
		if got := insertAnnotation(content, annotationVersionV2); got != want {
			t.Fatalf("insertAnnotation(%q) = %q, want %q", content, got, want)
		}
	}
}

// annotateFixture returns a project with an unannotated current
// specification, an annotated one, and an unannotated active change.
func annotateFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/plain/spec.md", "# plain Specification\n")
	writeFixture(t, root, "openspec/specs/marked/spec.md", annotationCanonical+"\n# marked Specification\n")
	writeFixture(t, root, "openspec/changes/example/specs/plain/spec.md", "## ADDED Requirements\n")
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-old/specs/old/spec.md", "## ADDED Requirements\n")
	return root
}

// countAnnotationWrites counts the files annotate writes.
func countAnnotationWrites(t *testing.T) *int {
	t.Helper()
	original := annotationFileWriter
	t.Cleanup(func() { annotationFileWriter = original })
	writes := 0
	annotationFileWriter = func(name string, data []byte, mode fs.FileMode) error {
		writes++
		return original(name, data, mode)
	}
	return &writes
}

// @verifies scn.specannotation.6bd9c9356646.unit
func TestAnnotateSecondRunChangesNothing(t *testing.T) {
	root := annotateFixture(t)
	writes := countAnnotationWrites(t)
	code, stdout, stderr := runAnnotate(t, "--root", root, "--all")
	if code != 0 || *writes != 2 || !strings.Contains(stdout, "annotated 2 specification files") {
		t.Fatalf("first run = %d, %d writes, %q, %q", code, *writes, stdout, stderr)
	}
	if strings.Contains(readTestFile(t, root, "openspec/changes/archive/2026-01-01-old/specs/old/spec.md"), "stele:") {
		t.Fatal("annotate edited an archived change")
	}
	*writes = 0
	code, stdout, stderr = runAnnotate(t, "--root", root, "--all", "--json")
	var result AnnotationResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatal(err)
	}
	if code != 0 || *writes != 0 || result.Verdict != "pass" || len(result.Files) != 3 {
		t.Fatalf("second run = %d, %d writes, %q, %q", code, *writes, stdout, stderr)
	}
	for _, file := range result.Files {
		if file.State != annotationAnnotated || file.Changed || file.Version == nil ||
			versionForm(*file.Version) == "" {
			t.Fatalf("second run file = %#v", file)
		}
	}
	code, stdout, _ = runAnnotate(t, "--root", root, "--all")
	if code != 0 || !strings.Contains(stdout, "every specification file has a Stele annotation (3 files)") {
		t.Fatalf("human second run = %d, %q", code, stdout)
	}
}

// @verifies scn.specannotation.db2f08beff7a.unit
func TestAnnotateLeavesBrokenAnnotations(t *testing.T) {
	root := annotateFixture(t)
	broken := map[string]string{
		"openspec/specs/malformed/spec.md":                 "<!-- stele: spec -->\n# malformed\n",
		"openspec/specs/unsupported/spec.md":               "<!-- stele: spec v9 -->\n# unsupported\n",
		"openspec/changes/example/specs/misplaced/spec.md": "# misplaced\n\n" + annotationCanonical + "\n",
	}
	for path, content := range broken {
		writeFixture(t, root, path, content)
	}
	code, stdout, stderr := runAnnotate(t, "--root", root, "--all")
	if code != 1 || !strings.Contains(stdout, "annotated 2 specification files") {
		t.Fatalf("annotate = %d, %q, %q", code, stdout, stderr)
	}
	for path, content := range broken {
		if readTestFile(t, root, path) != content {
			t.Fatalf("annotate changed %s", path)
		}
	}
	for _, want := range []string{
		"MALFORMED openspec/specs/malformed/spec.md",
		"UNSUPPORTED openspec/specs/unsupported/spec.md",
		"MISPLACED openspec/changes/example/specs/misplaced/spec.md",
		"annotated openspec/specs/plain/spec.md",
		"annotated openspec/changes/example/specs/plain/spec.md",
		"✗ some specification files lack a valid Stele annotation",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("output lacks %q: %q", want, stdout)
		}
	}
	for _, path := range []string{"openspec/specs/plain/spec.md", "openspec/changes/example/specs/plain/spec.md"} {
		if !strings.HasPrefix(readTestFile(t, root, path), annotationCanonicalV2+"\n") {
			t.Fatalf("%s was not annotated", path)
		}
	}
}

func TestAnnotateReportsInvocationAndFilesystemFailures(t *testing.T) {
	root := fixtureRoot(t)
	if code, _, stderr := runAnnotate(t, "--root", root); code != 2 || !strings.Contains(stderr, "no OpenSpec change") {
		t.Fatalf("annotate without a change = %d, %q", code, stderr)
	}
	if code, _, stderr := runAnnotate(t, "--root", root, "--all"); code != 2 ||
		!strings.Contains(stderr, "no active changes to annotate") {
		t.Fatalf("annotate --all without scopes = %d, %q", code, stderr)
	}
	if code, _, stderr := runAnnotate(t, "--root", root, "--specs"); code != 2 ||
		!strings.Contains(stderr, "no current specifications") {
		t.Fatalf("annotate --specs without specs = %d, %q", code, stderr)
	}

	root = annotateFixture(t)
	failure := errors.New("disk full")
	original := annotationFileWriter
	t.Cleanup(func() { annotationFileWriter = original })
	annotationFileWriter = func(string, []byte, fs.FileMode) error { return failure }
	if code, _, stderr := runAnnotate(t, "--root", root, "--specs"); code != 2 ||
		!strings.Contains(stderr, "disk full") {
		t.Fatalf("annotate with a failing write = %d, %q", code, stderr)
	}
	annotationFileWriter = original

	originalRead := readSpecFile
	t.Cleanup(func() { readSpecFile = originalRead })
	readSpecFile = func(string) ([]byte, error) { return nil, failure }
	if code, _, _ := runAnnotate(t, "--root", root, "--specs"); code != 2 {
		t.Fatalf("annotate with a failing read = %d", code)
	}
	readSpecFile = originalRead
	if strings.Contains(readTestFile(t, root, "openspec/specs/plain/spec.md"), "stele:") {
		t.Fatal("a failing run wrote a file")
	}
}

// @verifies scn.specannotation.b7e05fe76741.integration
func TestArchiveRepairRestoresTheAnnotation(t *testing.T) {
	root := openSpecOnlyProject(t)
	steleInit(t, root)
	writeFixture(t, root, "openspec/specs/existing/spec.md", annotationCanonical+`
# existing Specification

## Purpose
Keep the existing behavior of the demo capability stable.

## Requirements
### Requirement: Old
Verification-ID: req.existing.111111111111
The system SHALL keep old behavior.

#### Scenario: Old works
Verification-ID: scn.existing.222222222222
- **WHEN** it is used
- **THEN** it works
`)
	writeFixture(t, root, "openspec/changes/grow/proposal.md", `## Why
Grow the demo with a fresh capability and one more existing requirement.

## What Changes
- Add the fresh capability and extend the existing one.
`)
	writeFixture(t, root, "openspec/changes/grow/tasks.md", "- [x] 1.1 Implement it\n")
	for capability, ids := range map[string][2]string{
		"fresh":    {"req.fresh.333333333333", "scn.fresh.444444444444"},
		"existing": {"req.existing.555555555555", "scn.existing.666666666666"},
	} {
		writeFixture(t, root, "openspec/changes/grow/specs/"+capability+"/spec.md", annotationCanonical+`
## ADDED Requirements

### Requirement: New `+capability+`
Verification-ID: `+ids[0]+`
The system SHALL do new `+capability+` things.

#### Scenario: New `+capability+` works
Verification-ID: `+ids[1]+`
- **WHEN** it is used
- **THEN** it works
`)
	}
	openSpec(t, root, "archive", "grow", "--yes")
	if strings.HasPrefix(readTestFile(t, root, "openspec/specs/fresh/spec.md"), annotationCanonical) {
		t.Fatal("OpenSpec now keeps the annotation on a new specification; revisit the repair step")
	}

	if code, stdout, stderr := runAnnotate(t, "--root", root, "--specs"); code != 0 ||
		!strings.Contains(stdout, "annotated 1 specification files") {
		t.Fatalf("annotate --specs = %d, %q, %q", code, stdout, stderr)
	}
	for _, capability := range []string{"fresh", "existing"} {
		content := readTestFile(t, root, "openspec/specs/"+capability+"/spec.md")
		if !strings.HasPrefix(content, annotationCanonical+"\n") || strings.Count(content, annotationCanonical) != 1 {
			t.Fatalf("%s does not start with exactly one annotation:\n%s", capability, content)
		}
	}
	specs, err := parseScopeSpecs(root, verificationScope{currentSpecs: true})
	if err != nil || len(annotationDiagnostics(specs)) != 0 || len(specs.Requirements) != 3 {
		t.Fatalf("the current specifications = %#v, %v", specs.Diagnostics, err)
	}
}

// @verifies scn.specannotation.e419861e4e50.unit
func TestAnnotateCopiesTheCapabilityTargetsIntoADeltaSpec(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/checkout/spec.md", "<!-- stele: spec v1; targets: api, web -->\r\n"+
		"### Requirement: Promo contract\r\n")
	writeFixture(t, root, "openspec/changes/promo/specs/checkout/spec.md", "## MODIFIED Requirements\r\n")
	writeFixture(t, root, "openspec/changes/promo/specs/fresh/spec.md", "## ADDED Requirements\n")
	if code, stdout, stderr := runAnnotate(t, "--root", root, "--change", "promo"); code != 0 {
		t.Fatalf("annotate --change = %d, %q, %q", code, stdout, stderr)
	}
	if content := readTestFile(t, root, "openspec/changes/promo/specs/checkout/spec.md"); content !=
		"<!-- stele: spec v1; targets: api, web -->\r\n## MODIFIED Requirements\r\n" {
		t.Fatalf("delta spec = %q", content)
	}
	if content := readTestFile(t, root, "openspec/changes/promo/specs/fresh/spec.md"); content !=
		annotationCanonicalV2+"\n## ADDED Requirements\n" {
		t.Fatalf("a new capability = %q", content)
	}
	if code, stdout, _ := runAnnotate(t, "--root", root, "--change", "promo"); code != 0 ||
		!strings.Contains(stdout, "every specification file has a Stele annotation") {
		t.Fatalf("a second run = %d, %q", code, stdout)
	}
}

// @verifies scn.specannotation.0020f5fc5ce4.integration
func TestArchiveRepairRestoresTargets(t *testing.T) {
	root := openSpecOnlyProject(t)
	steleInit(t, root)
	writeFixture(t, root, "openspec/specs/share/spec.md", `<!-- stele: spec v1; targets: ios; owner: mobile -->
# share Specification

## Purpose
Share lists from the mobile apps.

## Requirements
### Requirement: Share a list
Verification-ID: req.share.111111111111
The app SHALL share a list.

#### Scenario: Share text
Verification-ID: scn.share.222222222222
- **WHEN** the user shares
- **THEN** the text lists the items
`)
	writeFixture(t, root, "openspec/changes/grow/proposal.md", `## Why
Bring sharing to Android and add a checkout split over the API and the web.

## What Changes
- Share on Android, and add checkout.
`)
	writeFixture(t, root, "openspec/changes/grow/tasks.md", "- [x] 1.1 Implement it\n")
	for capability, spec := range map[string]string{
		"share": `<!-- stele: spec v1; targets: ios, android -->
## MODIFIED Requirements

### Requirement: Share a list
Verification-ID: req.share.111111111111
The app SHALL share a list.

#### Scenario: Share text
Verification-ID: scn.share.222222222222
- **WHEN** the user shares
- **THEN** the text lists the items
`,
		"checkout": `<!-- stele: spec v1; targets: api, web -->
## ADDED Requirements

### Requirement: Promo contract
Verification-ID: req.checkout.333333333333
The checkout SHALL accept promo codes.

#### Scenario: Apply a code
Verification-ID: scn.checkout.444444444444
- **WHEN** a valid code is submitted
- **THEN** the discount applies
`,
	} {
		writeFixture(t, root, "openspec/changes/grow/specs/"+capability+"/spec.md", spec)
	}
	openSpec(t, root, "archive", "grow", "--yes")
	archives, err := filepath.Glob(filepath.Join(root, "openspec/changes/archive/*-grow"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("archive directories = %v, %v", archives, err)
	}
	before := readTestFile(t, root, "openspec/specs/share/spec.md")
	archive, _ := filepath.Rel(root, archives[0])
	code, stdout, stderr := runAnnotate(t, "--root", root, "--specs", "--targets-from", archive)
	if code != 0 || !strings.Contains(stdout, "annotated 2 specification files") {
		t.Fatalf("annotate --targets-from = %d, %q, %q", code, stdout, stderr)
	}
	checkout := readTestFile(t, root, "openspec/specs/checkout/spec.md")
	if !strings.HasPrefix(checkout, "<!-- stele: spec v1; targets: api, web -->\n") ||
		strings.Count(checkout, "<!-- stele:") != 1 {
		t.Fatalf("the new specification = %q", checkout)
	}
	share := readTestFile(t, root, "openspec/specs/share/spec.md")
	_, rest, _ := strings.Cut(before, "\n")
	if share != "<!-- stele: spec v1; targets: ios, android; owner: mobile -->\n"+rest {
		t.Fatalf("the existing specification = %q", share)
	}
	if code, stdout, _ := runAnnotate(t, "--root", root, "--specs", "--targets-from", archive); code != 0 ||
		strings.Contains(stdout, "annotated") && !strings.Contains(stdout, "every specification file") {
		t.Fatalf("a second run = %d, %q", code, stdout)
	}
	if after := readTestFile(t, root, "openspec/specs/share/spec.md"); after != share {
		t.Fatal("a second run changed the specification")
	}
	for arguments, want := range map[string]string{
		"--change grow --targets-from x":          "--targets-from needs --specs",
		"--specs --targets-from openspec/nowhere": "is not a directory",
	} {
		args := append([]string{"--root", root}, strings.Fields(arguments)...)
		if code, _, stderr := runAnnotate(t, args...); code != 2 || !strings.Contains(stderr, want) {
			t.Fatalf("annotate %s = %d, %q", arguments, code, stderr)
		}
	}
}

// @verifies scn.specannotation.8c8c986f5527.unit
func TestAnnotateChoosesTheVersionFromTheFileMetadata(t *testing.T) {
	root := fixtureRoot(t)
	for _, capability := range []string{"visible", "hidden", "plain"} {
		writeFixture(t, root, "openspec/specs/"+capability+"/spec.md", annotationCanonical+"\n# "+capability+"\n")
	}
	deltas := map[string]string{
		"visible": "## ADDED Requirements\n### Requirement: A\nVerification-ID: req.cart.2b3c4d5e6f7a\n",
		"hidden":  "## ADDED Requirements\n### Requirement: A\n<!-- id: req.cart.2b3c4d5e6f7a -->\n",
		"plain":   "## ADDED Requirements\n### Requirement: A\n",
	}
	for capability, content := range deltas {
		writeFixture(t, root, "openspec/changes/example/specs/"+capability+"/spec.md", content)
	}
	if code, stdout, stderr := runAnnotate(t, "--root", root, "--change", "example"); code != 0 {
		t.Fatalf("annotate = %d, %q, %q", code, stdout, stderr)
	}
	for capability, head := range map[string]string{
		"visible": annotationCanonical, "hidden": annotationCanonicalV2, "plain": annotationCanonical,
	} {
		if content := readTestFile(t, root, "openspec/changes/example/specs/"+capability+"/spec.md"); content !=
			head+"\n"+deltas[capability] {
			t.Fatalf("%s = %q", capability, content)
		}
	}
	// A current specification of version 2 makes a delta without metadata version 2.
	writeFixture(t, root, "openspec/specs/plain/spec.md", annotationCanonicalV2+"\n# plain\n")
	writeFixture(t, root, "openspec/changes/example/specs/plain/spec.md", deltas["plain"])
	runAnnotate(t, "--root", root, "--change", "example")
	plain := readTestFile(t, root, "openspec/changes/example/specs/plain/spec.md")
	if !strings.HasPrefix(plain, annotationCanonicalV2) {
		t.Fatal("the delta does not follow its version 2 capability")
	}
	if chooseAnnotationVersion("", SpecAnnotation{State: annotationUnsupported, Version: "v9"}) != "v2" {
		t.Fatal("an unsupported current version was followed")
	}
}

// @verifies scn.specannotation.a4d928d777c6.unit
func TestAnnotateNormalizesMetadataToTheFileVersion(t *testing.T) {
	root := fixtureRoot(t)
	merged := annotationCanonicalV2 + "\r\n# cart Specification\r\n\r\n## Requirements\r\n\r\n" +
		"### Requirement: Add items\r\n<!-- id: req.cart.2b3c4d5e6f7a -->\r\nThe cart SHALL add.\r\n\r\n" +
		"#### Scenario: Add one\r\n<!-- id: scn.cart.3c4d5e6f7a8b -->\r\n- **THEN** it holds it\r\n\r\n" +
		"### Requirement: Remove items\r\nVerification-ID: req.cart.4d5e6f7a8b9c\r\n" +
		"Relies on: req.cart.2b3c4d5e6f7a (Add items)\r\nThe cart SHALL remove.\r\n\r\n" +
		"#### Scenario: Remove one\r\n<!-- id: scn.cart.5e6f7a8b9c0d -->\r\n- **THEN** it is empty"
	stuck := annotationCanonicalV2 + "\n## Requirements\n### Requirement: Wish\n<!-- id: req.wish.1e2f3a4b5c6d -->\n" +
		"Relies on: req.cart.2b3c4d5e6f7a (Add -- items)\nThe wishlist SHALL keep.\n"
	writeFixture(t, root, "openspec/specs/cart/spec.md", merged)
	writeFixture(t, root, "openspec/specs/wish/spec.md", stuck)
	before := parseLinked(t, root, specsScope())

	code, stdout, stderr := runAnnotate(t, "--root", root, "--specs", "--check", "--json")
	if code != 1 || !strings.Contains(stdout, `"normalized": true`) || readTestFile(t, root,
		"openspec/specs/cart/spec.md") != merged {
		t.Fatalf("check = %d, %q, %q", code, stdout, stderr)
	}
	code, stdout, stderr = runAnnotate(t, "--root", root, "--specs")
	if code != 1 || !strings.Contains(stdout, "normalized openspec/specs/cart/spec.md") ||
		!strings.Contains(stdout, "LEFT openspec/specs/wish/spec.md lines 5") {
		t.Fatalf("annotate = %d, %q, %q", code, stdout, stderr)
	}
	want := strings.Replace(strings.Replace(merged, "Verification-ID: req.cart.4d5e6f7a8b9c",
		"<!-- id: req.cart.4d5e6f7a8b9c -->", 1), "Relies on: req.cart.2b3c4d5e6f7a (Add items)",
		"<!-- relies-on: req.cart.2b3c4d5e6f7a (Add items) -->", 1)
	if got := readTestFile(t, root, "openspec/specs/cart/spec.md"); got != want {
		t.Fatalf("normalized = %q", got)
	}
	if readTestFile(t, root, "openspec/specs/wish/spec.md") != stuck {
		t.Fatal("a file with an unconvertible line changed")
	}
	after := parseLinked(t, root, specsScope())
	for index, requirement := range before.Requirements {
		if requirement.ID != after.Requirements[index].ID || requirement.Text != after.Requirements[index].Text {
			t.Fatalf("normalizing changed %#v into %#v", requirement, after.Requirements[index])
		}
	}
	// Normalization also rewrites hidden lines of a version 1 file, and the
	// human check output names the file.
	writeFixture(t, root, "openspec/specs/wish/spec.md", annotationCanonical+
		"\n### Requirement: Wish\n<!-- id: req.wish.1e2f3a4b5c6d -->\n")
	if _, stdout, _ = runAnnotate(t, "--root", root, "--specs", "--check"); !strings.Contains(stdout,
		"NOT NORMALIZED openspec/specs/wish/spec.md") {
		t.Fatalf("check output = %q", stdout)
	}
	runAnnotate(t, "--root", root, "--specs")
	wish := readTestFile(t, root, "openspec/specs/wish/spec.md")
	if !strings.Contains(wish, "\nVerification-ID: req.wish.1e2f3a4b5c6d\n") {
		t.Fatal("a hidden ID in a version 1 file was not rewritten")
	}
}

// @verifies scn.specannotation.4306024a55c2.integration
func TestOpenSpecKeepsHiddenMetadata(t *testing.T) {
	root := openSpecOnlyProject(t)
	steleInit(t, root)
	writeFixture(t, root, "openspec/specs/cart/spec.md", annotationCanonicalV2+`
# cart Specification

## Purpose
Keep a shopping cart for a user who collects items before paying.

## Requirements

### Requirement: Add items
<!-- id: req.cart.2b3c4d5e6f7a -->
The cart SHALL add an item.

#### Scenario: Add one
<!-- id: scn.cart.3c4d5e6f7a8b -->
- **WHEN** a user adds one item
- **THEN** the cart holds it

### Requirement: Remove items
<!-- id: req.cart.4d5e6f7a8b9c -->
The cart SHALL remove an item.

#### Scenario: Remove one
<!-- id: scn.cart.5e6f7a8b9c0d -->
- **WHEN** a user removes the item
- **THEN** the cart is empty

### Requirement: Old thing
<!-- id: req.cart.6f7a8b9c0d1e -->
The cart SHALL do an old thing.

#### Scenario: Old
<!-- id: scn.cart.7a8b9c0d1e2f -->
- **WHEN** the old thing is asked for
- **THEN** it happens
`)
	writeFixture(t, root, "openspec/changes/grow/proposal.md", "## Why\n"+
		"Grow the cart with hidden identities, and add a wishlist capability beside it.\n\n"+
		"## What Changes\n- Add, modify, rename, and remove cart requirements, and add a wishlist.\n")
	writeFixture(t, root, "openspec/changes/grow/tasks.md", "- [x] 1.1 Implement it\n")
	writeFixture(t, root, "openspec/changes/grow/specs/cart/spec.md", annotationCanonicalV2+`
## ADDED Requirements

### Requirement: Clear the cart
<!-- id: req.cart.8b9c0d1e2f3a -->
<!-- relies-on: req.cart.4d5e6f7a8b9c (Remove an item) -->
The cart SHALL clear all items.

#### Scenario: Clear
<!-- id: scn.cart.9c0d1e2f3a4b -->
- **WHEN** a user clears the cart
- **THEN** it is empty

## MODIFIED Requirements

### Requirement: Add items
<!-- id: req.cart.2b3c4d5e6f7a -->
The cart SHALL add an item, and SHALL merge duplicates.

#### Scenario: Add one
<!-- id: scn.cart.3c4d5e6f7a8b -->
- **WHEN** a user adds one item
- **THEN** the cart holds it

#### Scenario: Merge duplicates
<!-- id: scn.cart.0d1e2f3a4b5c -->
- **WHEN** a user adds the same item twice
- **THEN** the cart holds it once with quantity two

## RENAMED Requirements
- FROM: `+"`### Requirement: Remove items`"+`
- TO: `+"`### Requirement: Remove an item`"+`

## REMOVED Requirements

### Requirement: Old thing
**Reason**: obsolete
**Migration**: none
`)
	writeFixture(t, root, "openspec/changes/grow/specs/wish/spec.md", annotationCanonicalV2+`
## Purpose
Keep a wishlist of items a user wants to buy later, beside the cart.

## ADDED Requirements

### Requirement: Keep a wishlist
<!-- id: req.wish.1e2f3a4b5c6d -->
The wishlist SHALL keep items.

#### Scenario: Keep
<!-- id: scn.wish.2f3a4b5c6d7e -->
- **WHEN** a user wishes an item
- **THEN** the wishlist holds it
`)
	openSpec(t, root, "validate", "grow", "--strict")
	openSpec(t, root, "archive", "grow", "--yes")
	archives, err := filepath.Glob(filepath.Join(root, "openspec", "changes", "archive", "*-grow"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("archive directories = %v, %v", archives, err)
	}
	if code, stdout, stderr := runAnnotate(t, "--root", root, "--specs", "--targets-from", archives[0]); code != 0 {
		t.Fatalf("annotate --specs = %d, %q, %q", code, stdout, stderr)
	}
	cart := readTestFile(t, root, "openspec/specs/cart/spec.md")
	for _, pair := range [][2]string{
		{"### Requirement: Add items", "<!-- id: req.cart.2b3c4d5e6f7a -->"},
		{"#### Scenario: Merge duplicates", "<!-- id: scn.cart.0d1e2f3a4b5c -->"},
		{"### Requirement: Remove an item", "<!-- id: req.cart.4d5e6f7a8b9c -->"},
		{"### Requirement: Clear the cart", "<!-- id: req.cart.8b9c0d1e2f3a -->\n" +
			"<!-- relies-on: req.cart.4d5e6f7a8b9c (Remove an item) -->"},
	} {
		if !strings.Contains(cart, pair[0]+"\n"+pair[1]+"\n") {
			t.Fatalf("the current cart specification lost %q below %q:\n%s", pair[1], pair[0], cart)
		}
	}
	if strings.Contains(cart, "Old thing") {
		t.Fatalf("the removed requirement is still there:\n%s", cart)
	}
	wish := readTestFile(t, root, "openspec/specs/wish/spec.md")
	if !strings.HasPrefix(wish, annotationCanonicalV2+"\n") ||
		!strings.Contains(wish, "### Requirement: Keep a wishlist\n<!-- id: req.wish.1e2f3a4b5c6d -->\n") {
		t.Fatalf("the new wishlist specification:\n%s", wish)
	}
	writeFixture(t, root, "src/cart.mts", "// @implements "+"req.cart.2b3c4d5e6f7a\n"+
		"// @implements "+"req.cart.4d5e6f7a8b9c\n// @implements "+"req.cart.8b9c0d1e2f3a\n"+
		"// @implements "+"req.wish.1e2f3a4b5c6d\nexport function cart() {}\n")
	tests := "import test from \"node:test\";\n"
	for _, id := range []string{
		"scn.cart.3c4d5e6f7a8b", "scn.cart.0d1e2f3a4b5c", "scn.cart.5e6f7a8b9c0d",
		"scn.cart.9c0d1e2f3a4b", "scn.wish.2f3a4b5c6d7e",
	} {
		tests += "// @verifies " + id + "\nvoid test(\"" + id + "\", () => {});\n"
	}
	writeFixture(t, root, "tests/cart.test.mts", tests)
	if code, stdout, stderr := runCommand(t, "validate", "--specs", "--root", root); code != 0 {
		t.Fatalf("validate --specs = %d, %q, %q", code, stdout, stderr)
	}
}
