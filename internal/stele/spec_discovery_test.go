package stele

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// readmeText is documentation shaped like a specification, which Stele must
// never read as one.
const readmeText = "# Notes\n\n## Requirements\n\n### Requirement: Looks like a spec\n\n" +
	"The system SHALL be documented.\n\n#### Scenario: Reads like one\n\n- **WHEN** read\n- **THEN** it is prose\n"

// discoveryFixture is a book fixture shaped like a project whose capability
// folders hold only a README.md: a root README, nested README-only folders,
// a README beside a specification, a flat Markdown file, and a spec.md
// directly in the specs directory.
func discoveryFixture(t *testing.T) string {
	t.Helper()
	root := bookFixture(t)
	for _, path := range []string{
		"openspec/specs/README.md",
		"openspec/specs/platform/README.md",
		"openspec/specs/platform/billing/README.md",
		"openspec/specs/platform/billing/invoices/README.md",
		"openspec/specs/ops/README.md",
		"openspec/specs/alpha/README.md",
		"openspec/specs/legacy.md",
		"openspec/specs/spec.md",
		"openspec/changes/grow/specs/alpha/README.md",
		"openspec/changes/grow/specs/notes/README.md",
		"openspec/changes/grow/specs/notes.md",
	} {
		writeFixture(t, root, path, readmeText)
	}
	return root
}

func repositoryPaths(root string, files []string) []string {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, repositoryPath(root, file))
	}
	return paths
}

// @verifies scn.backend.91d3cf6d3052.unit
func TestOnlySpecFilesAreCurrentSpecifications(t *testing.T) {
	root := discoveryFixture(t)
	scope := verificationScope{currentSpecs: true}
	files := repositoryPaths(root, scope.spec().SpecFiles(root, scope))
	if !slices.Equal(files, []string{"openspec/specs/alpha/spec.md", "openspec/specs/beta/spec.md"}) {
		t.Fatalf("current specifications = %v", files)
	}
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil || len(parsed.Diagnostics) != 0 || len(parsed.Requirements) != 2 {
		t.Fatalf("parsed = %#v, %v", parsed, err)
	}
	if ids := capabilityIDs(mustProject(t, root, ProjectRequest{})); !slices.Equal(ids, []string{"alpha", "beta"}) {
		t.Fatalf("capabilities = %v", ids)
	}
	for path, capability := range map[string]string{
		"openspec/specs/legacy.md": "", "openspec/specs/spec.md": "",
		"openspec/specs/platform/auth/spec.md": "platform/auth",
	} {
		if got := (openSpecBackend{}).Capability(scope, path); got != capability {
			t.Fatalf("capability of %s = %q", path, got)
		}
	}
}

// @verifies scn.backend.6a9f86eea401.unit
func TestOnlySpecFilesAreChangeAndArchivedDeltaSpecs(t *testing.T) {
	root := discoveryFixture(t)
	backend := openSpecBackend{}
	change := verificationScope{changeID: "grow"}
	if files := repositoryPaths(root, backend.SpecFiles(root, change)); !slices.Equal(files,
		[]string{"openspec/changes/grow/specs/alpha/spec.md"}) {
		t.Fatalf("delta specs = %v", files)
	}
	var specifications []string
	for _, artifact := range backend.PlanArtifacts(root, change) {
		if artifact.Kind == "specification" {
			specifications = append(specifications, repositoryPath(root, artifact.Path))
		}
	}
	if !slices.Equal(specifications, []string{"openspec/changes/grow/specs/alpha/spec.md"}) {
		t.Fatalf("specification artifacts = %v", specifications)
	}
	archive := "openspec/changes/archive/2026-09-01-alpha/"
	writeFixture(t, root, archive+"specs/alpha/README.md", readmeText)
	writeFixture(t, root, archive+"specs/alpha/spec.md", "## ADDED Requirements\n")
	writeFixture(t, root, archive+"specs/notes/README.md", readmeText)
	archived := repositoryPaths(root, backend.ArchivedSpecFiles(root, filepath.Join(root, archive+"linkage-plan.json")))
	if !slices.Equal(archived, []string{archive + "specs/alpha/spec.md"}) {
		t.Fatalf("archived specs = %v", archived)
	}
	writeFixture(t, root, "openspec/changes/readme-only/proposal.md", "## Why\n")
	writeFixture(t, root, "openspec/changes/readme-only/specs/notes/README.md", readmeText)
	writeFixture(t, root, "openspec/changes/readme-only/specs/notes.md", readmeText)
	var stderr bytes.Buffer
	code := Run([]string{"verify", "--root", root, "--change", "readme-only"}, &bytes.Buffer{}, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "change readme-only has no delta specs") {
		t.Fatalf("README-only change = %d, %q", code, stderr.String())
	}
}

// @verifies scn.backend.41f33a0e2776.unit
func TestIdentitiesAreNeverWrittenIntoOtherMarkdown(t *testing.T) {
	root := discoveryFixture(t)
	writeFixture(t, root, "openspec/changes/grow/specs/gamma/spec.md", "## ADDED Requirements\n\n"+
		"### Requirement: Gamma grows\n\nThe system SHALL grow.\n\n#### Scenario: Gamma grows\n\n"+
		"- **WHEN** grown\n- **THEN** it is larger\n")
	readmes := map[string][]byte{}
	_ = filepath.WalkDir(filepath.Join(root, "openspec"), func(path string, _ os.DirEntry, _ error) error {
		if !isSpecPath(path) && filepath.Ext(path) == ".md" {
			content, _ := os.ReadFile(path)
			readmes[path] = content
		}
		return nil
	})
	if code, stdout, stderr := runCommand(t, "ids", "--root", root, "--change", "grow"); code != 0 {
		t.Fatalf("ids = %d\n%s%s", code, stdout, stderr)
	}
	content, _ := os.ReadFile(filepath.Join(root, "openspec/changes/grow/specs/gamma/spec.md"))
	if !strings.Contains(string(content), "req.gamma.") {
		t.Fatalf("the delta spec has no inserted ID:\n%s", content)
	}
	for _, arguments := range [][]string{{"annotate", "--root", root, "--all"}, {"ids", "--root", root, "--migrate"}} {
		if code, stdout, stderr := runCommand(t, arguments...); code != 0 {
			t.Fatalf("%v = %d\n%s%s", arguments, code, stdout, stderr)
		}
	}
	for path, before := range readmes {
		if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
			t.Fatalf("%s changed:\n%s", path, after)
		}
	}
}

// @verifies scn.backend.2924d9289e3e.unit
func TestOnlySpecificationsDeclareIdentities(t *testing.T) {
	root := discoveryFixture(t)
	writeFixture(t, root, "openspec/specs/ops/README.md",
		"### Requirement: Documented\nVerification-ID: req.ops.0123456789ab\n")
	writeFixture(t, root, "src/ops.mts", "// @implements req.ops.0123456789ab\nexport const ops = 1;\n")
	declared, _, err := declaredIdentities(diskFiles{}, root)
	if err != nil || declared["req.ops.0123456789ab"] {
		t.Fatalf("declared = %v, %v", declared, err)
	}
	alphaReq, _ := projectIDs("alpha")
	if !declared[alphaReq] {
		t.Fatalf("specification identity %s is not declared", alphaReq)
	}
	code, stdout, stderr := runCommand(t, "verify", "--root", root, "--specs", "--json")
	if code == 0 || !strings.Contains(stdout+stderr, "req.ops.0123456789ab") {
		t.Fatalf("verify = %d\n%s%s", code, stdout, stderr)
	}
}
