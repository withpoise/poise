package stele

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

const rulesID = "req.rules.111111111111"

// rulesChange writes the active change `rules`, whose requirement holds
// meta, and makes the `example` requirement rely on it.
func rulesChange(t *testing.T, root string, meta ...string) {
	t.Helper()
	writeFixture(t, root, "openspec/changes/rules/specs/rules/spec.md", "<!-- stele: spec v1 -->\n"+
		"## Purpose\n\nThe rules every value follows before it is stored or returned.\n\n"+
		deltaLinkSpec("ADDED", linkRequirement("Keep values positive", rulesID, "keep values positive",
			meta...))[len("<!-- stele: spec v1 -->\n"):])
	writeFixture(t, root, "openspec/changes/rules/tasks.md", "## 1. Rules\n\n- [ ] 1.1 Keep values positive\n")
	spec := readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md")
	identity := "Verification-ID: req.demo.aaaaaaaaaaaa\n"
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		strings.Replace(spec, identity, identity+"Relies on: "+rulesID+"\n", 1))
}

// dependencyBlockerCodes lists the dependency blockers of a result.
func dependencyBlockerCodes(eligibility ArchiveEligibility) []string {
	found := make([]string, 0)
	for _, code := range blockerCodes(eligibility) {
		if strings.HasPrefix(code, "UPSTREAM_") || strings.HasPrefix(code, "DEPENDENCY_") {
			found = append(found, code)
		}
	}
	return found
}

// @verifies scn.changearchive.bb79edb8bb93.unit
func TestArchiveWaitsForTheUpstreamChange(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := preparedArchiveFixture(t, "", func(root string) { rulesChange(t, root) })
	eligibility := mustEligibility(t, root)
	if codes := blockerCodes(eligibility); len(codes) != 1 || codes[0] != "UPSTREAM_UNARCHIVED rules" ||
		eligibility.Eligible || !strings.Contains(eligibility.Blockers[0].Message,
		"req.demo.aaaaaaaaaaaa relies on "+rulesID+"); archive rules first") {
		t.Fatalf("eligibility = %#v", eligibility)
	}
	_, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: digest, Date: "2026-10-01T06:00:00Z",
		Actor: ArchiveActor{Reviewer: "Jens", Via: "cli"},
	})
	var blocked *ArchiveBlockedError
	if !errors.As(err, &blocked) || !strings.Contains(err.Error(), "UPSTREAM_UNARCHIVED") {
		t.Fatalf("archive = %v", err)
	}
	writeFixture(t, root, "openspec/changes/example/proposal.md", "## Why\n\nValues.\n\n## Depends on\n\n- rules\n")
	if blockers := mustEligibility(t, root).Blockers; !strings.Contains(blockers[len(blockers)-1].Message,
		"its proposal's Depends on section names it") {
		t.Fatalf("blockers = %#v", blockers)
	}
}

// @verifies scn.changearchive.bb79edb8bb93.integration
func TestArchiveTheUpstreamChangeFirst(t *testing.T) {
	root, _ := preparedArchiveFixture(t, "", func(root string) { rulesChange(t, root) })
	linkBundledOpenSpec(t, root)
	dryRun := func() ArchiveEligibility {
		code, stdout, stderr := runCommand(t, "archive", "--root", root, "--change", "example", "--dry-run", "--json")
		var eligibility ArchiveEligibility
		if err := json.Unmarshal([]byte(stdout), &eligibility); err != nil {
			t.Fatalf("code %d, stdout %s, stderr %s", code, stdout, stderr)
		}
		return eligibility
	}
	before := dryRun()
	if codes := blockerCodes(before); len(codes) != 1 || codes[0] != "UPSTREAM_UNARCHIVED rules" {
		t.Fatalf("blockers before = %v", codes)
	}
	if code, stdout, stderr := runCommand(t, "archive", "--root", root, "--change", "example", "--yes",
		"--expect-digest", before.Digest, "--by", "Fixture Archiver"); code == 0 ||
		!strings.Contains(stdout+stderr, "UPSTREAM_UNARCHIVED") {
		t.Fatalf("archive of a dependent change = %d, %s, %s", code, stdout, stderr)
	}
	if output, err := runBundledOpenSpec(root, "archive", "rules", "--yes"); err != nil {
		t.Fatalf("archive rules: %v\n%s", err, output)
	}
	gitCommit(t, root)
	// Archiving any change edits openspec/, so the human review is recorded again.
	if codes := blockerCodes(dryRun()); len(codes) != 1 || codes[0] != "REVIEW_STALE example" {
		t.Fatalf("blockers right after the archive = %v", codes)
	}
	recordDecision(t, root, ReviewSelection{}, "approved")
	if eligibility := dryRun(); !eligibility.Eligible || len(eligibility.Blockers) != 0 {
		t.Fatalf("blockers after = %v", blockerCodes(eligibility))
	}
}

// @verifies scn.changearchive.4cbecc488c24.unit
func TestArchiveRefusesAMemberOfACycle(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := preparedArchiveFixture(t, "", func(root string) {
		rulesChange(t, root, "Relies on: req.demo.aaaaaaaaaaaa")
	})
	example := mustEligibility(t, root)
	rules, err := ComputeArchiveEligibility(root, "rules")
	if err != nil {
		t.Fatal(err)
	}
	for change, eligibility := range map[string]ArchiveEligibility{"example": example, "rules": rules} {
		other := map[string]string{"example": "rules", "rules": "example"}[change]
		codes := dependencyBlockerCodes(eligibility)
		if eligibility.Eligible || len(codes) != 2 || codes[0] != "UPSTREAM_UNARCHIVED "+other ||
			codes[1] != "DEPENDENCY_CYCLE "+change ||
			!strings.Contains(eligibility.Blockers[len(eligibility.Blockers)-1].Message, "example, rules") {
			t.Fatalf("%s: blockers = %v", change, blockerCodes(eligibility))
		}
	}
}

// A change that removes, modifies, or renames a requirement that only another
// active change adds depends on that change: OpenSpec archives the edit only
// once the requirement is current, so the archive waits for it.
//
// @verifies scn.speclinks.312c892f4663.unit
func TestArchiveWaitsForTheChangeThatAddsAnEditedRequirement(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := preparedArchiveFixture(t, "", func(root string) {
		writeFixture(t, root, "openspec/changes/rules/specs/rules/spec.md", "<!-- stele: spec v1 -->\n"+
			deltaLinkSpec("ADDED", linkRequirement("Keep values positive", rulesID, "keep values positive"))[len(
				"<!-- stele: spec v1 -->\n"):])
		writeFixture(t, root, "openspec/changes/rules/tasks.md", "## 1. Rules\n\n- [ ] 1.1 Keep values positive\n")
		writeFixture(t, root, "openspec/changes/example/specs/rules/spec.md", "<!-- stele: spec v1 -->\n"+
			"## RENAMED Requirements\n\n- FROM: `### Requirement: Keep values positive`\n"+
			"- TO: `### Requirement: Keep values above zero`\n\n"+
			"## REMOVED Requirements\n\n### Requirement: Keep values positive\n\n"+
			"**Reason**: Values may be negative.\n**Migration**: None.\n")
	})
	eligibility := mustEligibility(t, root)
	if !slices.Contains(blockerCodes(eligibility), "UPSTREAM_UNARCHIVED rules") || !slices.ContainsFunc(
		eligibility.Blockers, func(blocker ArchiveBlocker) bool {
			return strings.Contains(blocker.Message, `(it removes "Keep values positive" of rules, which rules adds; `+
				`it renames "Keep values positive" of rules, which rules adds); archive rules first`)
		}) {
		t.Fatalf("eligibility = %#v", eligibility)
	}
	dependencies := loadChangeGraph(root, changeScope("example")).dependencies("example", false, nil)
	if len(dependencies) != 1 || !slices.Equal(dependencies[0].Edits, []ChangeDependencyEdit{
		{Capability: "rules", Requirement: "Keep values positive", Operation: specChangeRemoved},
		{Capability: "rules", Requirement: "Keep values positive", Operation: specChangeRenamed},
	}) || dependencies[0].Links != nil {
		t.Fatalf("dependencies = %#v", dependencies)
	}
}
