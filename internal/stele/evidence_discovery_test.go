package stele

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// @verifies scn.discoverydiagnostic.0722a5ce970a.unit
// @verifies scn.discoverydiagnostic.356fbd311ce9.unit
func TestEvidenceDiscoveryDiagnostic(t *testing.T) {
	for _, test := range []struct{ name, path, content, want string }{
		{
			"outside roots", "apps/android/app/src/androidTest/Auth.test.mts", "",
			"was not discovered in the scan roots or runner folders; add its folder",
		},
		{
			"no adapter", "apps/ios/Auth.swift", "",
			"no enabled language adapter claims it; enable an adapter for .swift",
		},
		{
			"discovered", "src/Auth.test.mts", "export const value = 1;",
			"was discovered but has no resolvable matching test anchor; attach @verifies",
		},
		{"missing", "tests/absent.test.mts", "", "does not exist; correct the advisory placement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := approvedEvidenceFixture(t)
			if test.name != "missing" {
				writeFixture(t, root, test.path, test.content)
			}
			plan := readEvidencePlan(t, root, changePlanPath)
			entries := plan.Scenarios[evidenceScenarioID].Evidence
			entries[0].Placement = "`" + test.path + "`, beside the existing tests"
			writeEvidencePlan(t, root, map[string][]EvidenceEntry{evidenceScenarioID: entries})
			report := verifyFixture(t, root, "implementation")
			missing := diagnosticsWithCode(report.Diagnostics, "LINK_EVIDENCE_MISSING")
			found := false
			for _, d := range missing {
				if identityOf(d) == evidenceScenarioID+".unit" {
					found = strings.Contains(d.Message, test.path) && strings.Contains(d.Message, test.want)
				}
			}
			if !found {
				t.Fatalf("missing discovery explanation: %#v", missing)
			}
			if hints := evidenceDiscoveryHints(diskFiles{}, root, "proposal", LinkagePlan{}, nil); len(hints) != 0 {
				t.Fatalf("proposal hints = %v", hints)
			}
		})
	}
}

func TestEvidenceDiscoveryFindsUnscannedAnnotation(t *testing.T) {
	root := approvedEvidenceFixture(t)
	path := "apps/web/auth.test.mts"
	writeEvidenceTest(t, root, path, evidenceScenarioID+".unit", "signs in")
	report := verifyFixture(t, root, "implementation")
	missing := diagnosticsWithCode(report.Diagnostics, "LINK_EVIDENCE_MISSING")
	found := false
	for _, d := range missing {
		if identityOf(d) == evidenceScenarioID+".unit" {
			found = strings.Contains(d.Message, path) && strings.Contains(d.Message, "was not discovered")
		}
	}
	if !found {
		t.Fatalf("annotation candidate not explained: %#v", missing)
	}
}

func TestEvidenceDiscoveryHintsRemainAdvisory(t *testing.T) {
	hints := evidenceDiscoveryHints(diskFiles{}, t.TempDir(), "implementation", LinkagePlan{}, nil)
	if len(hints) != 0 {
		t.Fatalf("empty plan hints = %v", hints)
	}
	root := approvedEvidenceFixture(t)
	writeEvidenceTest(t, root, "tests/actual.test.mts", evidenceScenarioID+".unit", "signs in")
	plan := readEvidencePlan(t, root, changePlanPath)
	entries := plan.Scenarios[evidenceScenarioID].Evidence
	entries[0].Placement = "apps/obsolete.test.mts"
	hints = evidenceDiscoveryHints(diskFiles{}, root, "implementation", LinkagePlan{
		Evidence: map[string][]EvidenceEntry{evidenceScenarioID: entries},
	}, []Anchor{{EvidenceID: evidenceScenarioID + ".unit", Selector: stringPointer("signs in")}})
	if _, exists := hints[evidenceScenarioID+".unit"]; exists {
		t.Fatalf("resolved evidence has hint: %v", hints)
	}
}

func TestEvidenceDiscoveryNestedAndroidModule(t *testing.T) {
	root := t.TempDir()
	kotlinConfig(t, root, `[]`)
	id := evidenceScenarioID + ".android.e2e"
	file := "apps/android/app/src/androidTest/kotlin/AuthTest.kt"
	writeFixture(t, root, file, kotlinTest("example", "AuthTest", map[string]string{"signsIn": id}))
	plan := LinkagePlan{Evidence: map[string][]EvidenceEntry{
		evidenceScenarioID: {{ID: id, Approval: &EvidenceApproval{}}},
	}}
	hints := evidenceDiscoveryHints(diskFiles{}, root, "implementation", plan, nil)
	if !strings.Contains(hints[id], file) || !strings.Contains(hints[id], "was not discovered") {
		t.Fatalf("nested Android hint = %v", hints)
	}
	kotlinConfig(t, root, `[{"runner":"gradle","match":["apps/android/**/*.kt"]}]`)
	hints = evidenceDiscoveryHints(diskFiles{}, root, "implementation", plan, nil)
	if !strings.Contains(hints[id], "was discovered but") {
		t.Fatalf("runner folder hint = %v", hints)
	}
}

func TestEvidenceDiscoverySkipsUnrelatedProjectsAndOutput(t *testing.T) {
	root := approvedEvidenceFixture(t)
	id := evidenceScenarioID + ".unit"
	for _, path := range []string{
		"node_modules/lib/ignored.test.mts", "dist/ignored.test.mts", "nested/tests/ignored.test.mts",
	} {
		writeEvidenceTest(t, root, path, id, "signs in")
	}
	writeFixture(t, root, "nested/stele.config.json", `{}`)
	plan := LinkagePlan{Evidence: map[string][]EvidenceEntry{
		evidenceScenarioID: {{ID: id, Approval: &EvidenceApproval{}}},
	}}
	hints := evidenceDiscoveryHints(diskFiles{}, root, "implementation", plan, nil)
	if !strings.Contains(hints[id], "No candidate file identified") {
		t.Fatalf("excluded candidate = %v", hints)
	}
}

// unreadableEvidenceFiles models a source disappearing after directory discovery.
type unreadableEvidenceFiles struct {
	repoFiles
	unreadable string
}

func (files unreadableEvidenceFiles) readFile(path string) ([]byte, error) {
	if path == files.unreadable {
		return nil, fs.ErrPermission
	}
	return files.repoFiles.readFile(path)
}

func TestEvidenceDiscoveryUnavailableCandidates(t *testing.T) {
	root := approvedEvidenceFixture(t)
	id := evidenceScenarioID + ".unit"
	plan := LinkagePlan{Evidence: map[string][]EvidenceEntry{evidenceScenarioID: {{
		ID: id, Approval: &EvidenceApproval{}, Placement: "../outside.test.mts /absolute/test.mts",
	}}}}
	file := "src/unreadable.test.mts"
	writeEvidenceTest(t, root, file, id, "signs in")
	hints := evidenceDiscoveryHints(unreadableEvidenceFiles{diskFiles{}, filepath.Join(root, file)},
		root, "implementation", plan, nil)
	if !strings.Contains(hints[id], "No candidate file identified") {
		t.Fatalf("unsafe candidate = %v", hints)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"languages":{"unknown":{"command":["missing"]}}}`)
	if hints = evidenceDiscoveryHints(diskFiles{}, root, "implementation", plan, nil); len(hints) != 0 {
		t.Fatalf("invalid adapter configuration hints = %v", hints)
	}
}
