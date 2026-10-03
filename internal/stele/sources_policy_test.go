package stele

import (
	"bytes"
	"encoding/json"
	"testing"
)

// verifyChangeCode runs proposal verification of the change and returns its
// exit code and diagnostics.
func verifyChangeCode(t *testing.T, root string) (int, []Diagnostic) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"verify", "--root", root, "--change", "hold", "--stage", "proposal", "--json"}, &stdout,
		&stderr)
	var report Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("verify = %d, %q, %q", code, stdout.String(), stderr.String())
	}
	return code, report.Diagnostics
}

// @verifies scn.specsources.a81b95630d06.unit
func TestBehaviorWithoutASourceIsReportedByPolicy(t *testing.T) {
	root := fixtureRoot(t)
	content := sourceSpecV2(nil, nil) + "\n#### Scenario: Guess the hold length\n" +
		"<!-- id: scn.holds.555555555555 -->\n" +
		"<!-- source: none -->\n- **THEN** the book returns to the shelf\n"
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", content)
	approvedPlan(t, root, "hold")
	baseline, _ := verifyChangeCode(t, root)
	for _, item := range []struct {
		policy, severity string
		code             int
	}{{"warn", "warning", baseline}, {"error", "error", 1}} {
		writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"requireSources":"`+item.policy+`"}`)
		code, diagnostics := verifyChangeCode(t, root)
		missing := make([]string, 0)
		for _, diagnostic := range diagnostics {
			if diagnostic.Code == "SOURCE_MISSING" {
				if diagnostic.Severity != item.severity {
					t.Fatalf("%s: severity = %s", item.policy, diagnostic.Severity)
				}
				missing = append(missing, *diagnostic.IdentityID)
			}
		}
		if code != item.code || len(missing) != 2 || missing[0] != "req.holds.333333333333" ||
			missing[1] != "scn.holds.444444444444" {
			t.Fatalf("%s: verify = %d, missing %v", item.policy, code, missing)
		}
	}
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal("- Source: notion BOOK-001"))
	if _, diagnostics := verifyChangeCode(t, root); hasDiagnostic(diagnostics, "SOURCE_MISSING") {
		t.Fatal("a change-level reference must cover the change")
	}
	if baseline != 0 {
		t.Fatalf("the fixture must pass proposal verification without the policy: %d", baseline)
	}
}

// approvedPlan writes an approved unit entry for every scenario of a change.
func approvedPlan(t *testing.T, root, change string) {
	t.Helper()
	parsed, err := parseScopeSpecs(root, changeScope(change))
	if err != nil {
		t.Fatal(err)
	}
	file := evidencePlanFile{SchemaVersion: 2, ChangeID: change, Scenarios: map[string]ScenarioEvidence{}}
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			entry := EvidenceEntry{ID: scenario.ID + ".unit", Level: "unit", Rationale: "Pure logic."}
			digest := evidenceDigest(scenario, entry)
			entry.Approval = &EvidenceApproval{Approver: "Reviewer", Date: "2026-01-01", Digest: digest, Via: "cli"}
			file.Scenarios[scenario.ID] = ScenarioEvidence{Evidence: []EvidenceEntry{entry}}
		}
	}
	content, err := MarshalDeterministic(file)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/changes/"+change+"/linkage-plan.json", string(content))
}
