package stele

import (
	"strings"
	"testing"
)

func TestTablesAreDetectedLexically(t *testing.T) {
	for name, text := range map[string]string{
		"aligned":          "| Option | Cost |\n| :--- | :---: |\n| a | b |\n",
		"no outer pipes":   "Option | Cost\n--- | ---\n",
		"below paragraph":  "The options:\nOption | Cost\n-|-\n",
		"single column":    "| Option |\n| --- |\n",
		"in a list":        "- item\n  | a | b |\n  | - | - |\n",
		"in a quote":       "> | a | b |\n> |---|---|\n",
		"escaped and code": "| `a \\| b` | c |\n| - | - |\n",
		"crlf":             "| a | b |\r\n| - | - |\r\n",
	} {
		if !hasMarkdownTable(text) {
			t.Errorf("%s: no table detected in %q", name, text)
		}
	}
	for name, text := range map[string]string{
		"no delimiter row":   "| a | b |\n| c | d |\n",
		"cell count differs": "| a | b |\n| - |\n",
		"fenced":             "```\n| a | b |\n| - | - |\n```\n",
		"tilde fence":        "~~~~\n| a | b |\n~~~\n| - | - |\n",
		"escaped pipe only":  "a \\| b\n- | -\n",
		"thematic break":     "Text\n---\n",
		"not a delimiter":    "| a | b |\n| x | - |\n",
		"empty":              "",
	} {
		if hasMarkdownTable(text) {
			t.Errorf("%s: a table detected in %q", name, text)
		}
	}
}

// @verifies scn.reviewservice.459d607a28fa.unit
func TestDeclareVersion2OnlyWhereATableIs(t *testing.T) {
	root := planReviewFixture(t)
	design := "## Options\n\nWe compared two options:\n| Option | Cost |\n| :--- | ---: |\n" +
		"| `split \\| merge` | **low** |\n| keep |\n"
	writeFixture(t, root, "openspec/changes/example/design.md", design)
	plan := planReview(t, root, ReviewSelection{})
	if plan.Plan.MarkdownVersion != 2 || plan.MarkdownVersion != 0 {
		t.Fatalf("plan versions = %d, %d", plan.Plan.MarkdownVersion, plan.MarkdownVersion)
	}
	for _, artifact := range plan.Plan.Artifacts {
		if artifact.Kind == "design" && artifact.Text != design {
			t.Fatalf("design text changed:\n%s", artifact.Text)
		}
	}
	implementation := mustChangeReview(t, root, ReviewSelection{})
	if implementation.MarkdownVersion != 0 || strings.Contains(mustJSON(t, implementation), "markdownVersion") {
		t.Fatal("an implementation review without a table in its texts declares no version")
	}
	spec := readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md")
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", strings.Replace(spec,
		"The system SHALL return the stored value.",
		"The system SHALL return the stored value.\n\n| Input | Output |\n| --- | --- |\n| 1 | 1 |", 1))
	if implementation = mustChangeReview(t, root, ReviewSelection{}); implementation.MarkdownVersion != 2 {
		t.Fatalf("implementation version = %d", implementation.MarkdownVersion)
	}
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", spec)
	writeFixture(t, root, "openspec/changes/example/design.md", "| a | b |\n| c | d |\n\n```\n| a | b |\n"+
		"| - | - |\n```\n\n| a | b |\n| - |\n")
	plain := planReview(t, root, ReviewSelection{})
	implementation = mustChangeReview(t, root, ReviewSelection{})
	if plain.Plan.MarkdownVersion != 1 || implementation.MarkdownVersion != 0 {
		t.Fatalf("versions without a table = %d, %d", plain.Plan.MarkdownVersion, implementation.MarkdownVersion)
	}
}

// @verifies scn.projectsnapshot.c3f8b150b323.unit
func TestProjectSnapshotDeclaresVersion2OnEveryPage(t *testing.T) {
	root := bookFixture(t)
	readme := "# Loyalty\n\nPoints for every order.\n\n| Tier | Points |\n| --- | ---: |\n| Silver | 100 |\n"
	writeFixture(t, root, "openspec/specs/loyalty/README.md", readme)
	complete := mustProject(t, root, ProjectRequest{})
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	if complete.MarkdownVersion != 2 || outline.MarkdownVersion != 2 || complete.Digest != outline.Digest {
		t.Fatalf("versions = %d, %d", complete.MarkdownVersion, outline.MarkdownVersion)
	}
	folder := projectFolder(t, complete, "loyalty")
	paged := projectFolder(t, outline, "loyalty")
	if folder.Readme.Markdown != readme || paged.Readme.Markdown != "" || paged.Purpose != "Points for every order." {
		t.Fatalf("folder = %#v, outline folder = %#v", folder, paged)
	}
	plain := mustProject(t, bookFixture(t), ProjectRequest{})
	plainOutline := mustProject(t, bookFixture(t), ProjectRequest{Outline: true})
	if strings.Contains(mustJSON(t, plain), "markdownVersion") ||
		strings.Contains(mustJSON(t, plainOutline), "markdownVersion") {
		t.Fatal("a project without a table declares no version")
	}
}

// @verifies scn.reviewservice.0e8f5604eff9.unit
func TestAdvisoriesStayAtVersion1(t *testing.T) {
	root := advisoryFixture(t)
	writeFixture(t, root, "openspec/changes/example/design.md", "| Option | Cost |\n| --- | --- |\n| a | low |\n")
	if plan := wholeReview(t, root, reviewPhasePlan); plan.Plan.MarkdownVersion != 2 {
		t.Fatalf("plan version = %d", plan.Plan.MarkdownVersion)
	}
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	document := advisoryDocument(snapshot.Digest)
	advisoryPart(t, document, "overview")["summary"] = "Compared:\n\n| Option | Cost |\n| --- | --- |\n| a | low |\n"
	_, problems := validateAdvisoryDocument(marshalAdvisory(t, document), "example", "implementation")
	if len(problems) != 1 || problems[0].Code != advisoryMarkdown ||
		!strings.Contains(problems[0].Message, "a table, which restricted Markdown version 1 does not allow") {
		t.Fatalf("problems = %#v", problems)
	}
}
