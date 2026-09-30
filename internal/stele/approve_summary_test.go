package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// staleSummaryFixture has a stale unit entry, a pending e2e entry, and a
// pending entry under a second requirement.
func staleSummaryFixture(t *testing.T) string {
	t.Helper()
	root := planReviewFixture(t)
	plan := readEvidencePlan(t, root, changePlanPath)
	stale := plan.Scenarios[evidenceScenarioID].Evidence[0]
	stale.Rationale = "Pure logic, reviewed again."
	entries := map[string][]EvidenceEntry{}
	for id, scenario := range plan.Scenarios {
		entries[id] = scenario.Evidence
	}
	entries[evidenceScenarioID] = []EvidenceEntry{stale, entries[evidenceScenarioID][1]}
	entries[otherScenarioID] = []EvidenceEntry{approved(t, root, entry(otherScenarioID, "unit", "Pure logic."))}
	writeEvidencePlan(t, root, entries)
	return root
}

// @verifies scn.planapproval.7bfced354321.unit
func TestApproveShowSummarizesWithoutDeciding(t *testing.T) {
	root := staleSummaryFixture(t)
	stubApprovalEnvironment(t, false, "")
	before := readTestFile(t, root, changePlanPath)
	digest := planDigest(t, root)
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--show")
	if code != 0 {
		t.Fatalf("show = %d, %q", code, stderr)
	}
	for _, shown := range []string{
		"Plan approval, change example\n3 entries to decide: 2 unapproved, 1 stale · 2 unit, 1 e2e\n",
		"\ndemo · openspec/changes/example/specs/demo/spec.md\n  Requirement: Return value (req.demo.aaaaaaaaaaaa)\n",
		"    Scenario: Value is returned (" + evidenceScenarioID + ")\n      - **WHEN** a value is stored\n",
		"      ~ " + evidenceScenarioID + ".unit · unit · stale\n          Rationale: Pure logic, reviewed again.\n" +
			"          Placement: tests/value.test.mts (advisory)\n",
		"      ○ " + evidenceScenarioID + ".e2e · e2e · unapproved\n",
		"\narchive · openspec/changes/example/specs/archive/spec.md\n" +
			"  Requirement: Archive value (req.demo.dddddddddddd)\n",
		"      ○ scn.demo.eeeeeeeeeeee.unit · unit · unapproved\n          Rationale: Archive logic.\n",
		"\nReview digest: " + digest + "\n",
		"Approve exactly these entries: stele approve --change example --all --expect-digest " + digest + "\n",
	} {
		if !strings.Contains(stdout, shown) {
			t.Fatalf("summary lacks %q:\n%s", shown, stdout)
		}
	}
	if strings.Contains(stdout, otherScenarioID) {
		t.Fatalf("the summary lists an approved entry:\n%s", stdout)
	}
	if readTestFile(t, root, changePlanPath) != before || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("--show wrote files")
	}
	gitUserName = func(string) string { return "" }
	code, stdout, _ = runApprove(t, root, "--change", "example", "--show", "--level", "e2e",
		"--scenario", evidenceScenarioID, "--evidence", evidenceScenarioID+".e2e",
		"--requirement", "req.demo.aaaaaaaaaaaa")
	if code != 0 || !strings.Contains(stdout, "1 entry to decide: 1 unapproved · 1 e2e") ||
		!strings.Contains(stdout, "stele approve --change example --requirement req.demo.aaaaaaaaaaaa --scenario "+
			evidenceScenarioID+" --evidence "+evidenceScenarioID+".e2e --level e2e --all --expect-digest") {
		t.Fatalf("filtered show = %d:\n%s", code, stdout)
	}
}

// @verifies scn.planapproval.4bd87ef34680.unit
func TestApproveAllAsksOnceAfterTheSummary(t *testing.T) {
	root := staleSummaryFixture(t)
	stubApprovalEnvironment(t, true, "n\n")
	before := readTestFile(t, root, changePlanPath)
	code, stdout, _ := runApprove(t, root, "--change", "example", "--all")
	if code != 0 || !strings.Contains(stdout, "Review digest:") ||
		strings.Count(stdout, "Approve all 3 entries shown? [y/N] ") != 1 ||
		!strings.Contains(stdout, "Nothing was approved.") ||
		readTestFile(t, root, changePlanPath) != before {
		t.Fatalf("declined = %d:\n%s", code, stdout)
	}
	standardInput = strings.NewReader("")
	if code, stdout, _ = runApprove(t, root, "--change", "example", "--all"); code != 0 ||
		!strings.Contains(stdout, "Nothing was approved.") {
		t.Fatalf("end of input = %d:\n%s", code, stdout)
	}
	standardInput = strings.NewReader("y\n")
	code, stdout, _ = runApprove(t, root, "--change", "example", "--all")
	if code != 0 || strings.Count(stdout, "✓ approved") != 3 || !strings.Contains(stdout, "(via cli)") {
		t.Fatalf("approved = %d:\n%s", code, stdout)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 || len(log.Decisions[0].Entries) != 3 || log.Decisions[0].Via != "cli" {
		t.Fatalf("log = %#v", log)
	}
	standardInput = strings.NewReader("y\n")
	if code, stdout, _ = runApprove(t, root, "--change", "example", "--all"); code != 0 ||
		!strings.Contains(stdout, "No pending or stale evidence entries to decide in change example.") ||
		strings.Contains(stdout, "Approve all") {
		t.Fatalf("nothing pending = %d:\n%s", code, stdout)
	}
}

// @verifies scn.planapproval.24f521474c42.unit
func TestReapprovalShowsWhatChanged(t *testing.T) {
	root := threeEntryPlan(t)
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{evidenceScenarioID + ".unit"}, Approver: "Jens",
		Via: "cli", ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	plan := readEvidencePlan(t, root, changePlanPath)
	recorded := plan.Scenarios[evidenceScenarioID].Evidence[0]
	recorded.Rationale = "Pure logic, and the store."
	legacy := approved(t, root, entry(otherScenarioID, "unit", "Pure logic."))
	legacy.ID, legacy.Level = otherScenarioID+".e2e", "e2e"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {recorded, plan.Scenarios[evidenceScenarioID].Evidence[1]},
		otherScenarioID:    {legacy},
	})
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		strings.Replace(evidenceSpec, "- **THEN** it is returned", "- **THEN** it is returned unchanged", 1))
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--show")
	if code != 0 {
		t.Fatalf("show = %d, %q", code, stderr)
	}
	decision := readChangeLog(t, root).Decisions[0].ID
	for _, shown := range []string{
		"          Changed since approval (decision " + decision + "):\n" +
			"            Rationale was: Pure logic.\n            Rationale now: Pure logic, and the store.\n" +
			"            Scenario wording: Value is returned - **WHEN** a value is stored - **THEN** it is returned " +
			"{+unchanged+}\n",
		"      ~ " + otherScenarioID + ".e2e · e2e · stale\n          Rationale: Pure logic.\n" +
			"          Changed since approval; the earlier content was not recorded.\n",
	} {
		if !strings.Contains(stdout, shown) {
			t.Fatalf("summary lacks %q:\n%s", shown, stdout)
		}
	}
	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range snapshot.Plan.Entries {
		switch item.EvidenceID {
		case evidenceScenarioID + ".unit":
			if item.ApprovedAs == nil || item.ApprovedAs.Decision != decision || item.ApprovedAs.Level != "unit" ||
				item.ApprovedAs.Rationale != "Pure logic." ||
				!strings.HasSuffix(item.ApprovedAs.ScenarioText, "it is returned") {
				t.Fatalf("approvedAs = %#v", item.ApprovedAs)
			}
		default:
			if item.ApprovedAs != nil {
				t.Fatalf("%s carries approvedAs %#v", item.EvidenceID, item.ApprovedAs)
			}
		}
	}

	stubApprovalEnvironment(t, true, "s\ns\ns\n")
	code, stdout, _ = runApprove(t, root, "--change", "example")
	if code != 0 || !strings.Contains(stdout, "Changed since approval (decision "+decision+"):\n") ||
		!strings.Contains(stdout, "3 entries to decide: 1 unapproved, 2 stale · 1 unit, 2 e2e") {
		t.Fatalf("per-entry review = %d:\n%s", code, stdout)
	}

	// An unreadable log leaves the snapshot without the earlier content and
	// fails the summary.
	writeFixture(t, root, changeLogPath, "{")
	if snapshot, err := ComposeReviewSnapshot(root, planReviewRequest); err != nil ||
		snapshot.Plan.Entries[0].ApprovedAs != nil {
		t.Fatalf("snapshot with a broken log = %v", err)
	}
	if code, _, _ := runApprove(t, root, "--change", "example", "--show"); code != 2 {
		t.Fatalf("summary with a broken log = %d", code)
	}
	if err := os.Remove(filepath.Join(root, changeLogPath)); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, changeLogPath, `{"schemaVersion":1,"decisions":[{"id":"`+decision+`","entries":[]}]}`)
	if content, _ := approvedContentOf(diskFiles{}, filepath.Join(root, changePlanPath),
		readEvidencePlan(t, root, changePlanPath).Scenarios[evidenceScenarioID].Evidence[0]); content != nil {
		t.Fatalf("a decision without the entry gave %#v", content)
	}
	writeFixture(t, root, changeLogPath, `{"schemaVersion":1,"decisions":[]}`)
	if content, _ := approvedContentOf(diskFiles{}, filepath.Join(root, changePlanPath),
		readEvidencePlan(t, root, changePlanPath).Scenarios[evidenceScenarioID].Evidence[0]); content != nil {
		t.Fatalf("a missing decision gave %#v", content)
	}
}

func TestWordDiffMarksRemovedAndAddedWords(t *testing.T) {
	for _, test := range []struct{ before, after, want string }{
		{"a b c", "a b c", "a b c"},
		{"a b c", "a x c", "a [-b-] {+x+} c"},
		{"a b", "a b c d", "a b {+c d+}"},
		{"a b c", "c", "[-a b-] c"},
		{"", "new", "{+new+}"},
	} {
		if got := wordDiff(test.before, test.after); got != test.want {
			t.Fatalf("wordDiff(%q, %q) = %q, want %q", test.before, test.after, got, test.want)
		}
	}
}
