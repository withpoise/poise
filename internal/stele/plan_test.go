package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

const evidenceScenarioID = "scn.demo.bbbbbbbbbbbb"

const evidenceSpec = `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the stored value.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb

- **WHEN** a value is stored
- **THEN** it is returned

#### Scenario: Missing value is reported
Verification-ID: scn.demo.cccccccccccc

- **WHEN** no value is stored
- **THEN** an error is reported
`

// evidenceFixture returns a change "example" with two scenarios and an
// implementation anchor, without a plan or tests.
func evidenceFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", evidenceSpec)
	writeFixture(t, root, "src/demo.mts",
		"// @implements "+"req.demo.aaaaaaaaaaaa\nexport function value() { return 1; }\n")
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	return root
}

func fixtureScenario(t *testing.T, root, id string) Scenario {
	t.Helper()
	parsed, err := ParseSpecs(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			if scenario.ID == id {
				return scenario
			}
		}
	}
	t.Fatalf("scenario %s not found", id)
	return Scenario{}
}

func entry(scenarioID, level, rationale string) EvidenceEntry {
	return EvidenceEntry{ID: evidenceID(scenarioID, "", level), Level: level, Rationale: rationale}
}

// approved returns the entry with an approval for the fixture's current text.
func approved(t *testing.T, root string, value EvidenceEntry) EvidenceEntry {
	t.Helper()
	scenario := fixtureScenario(t, root, value.ID[:len(evidenceScenarioID)])
	value.Approval = &EvidenceApproval{
		Approver: "Reviewer",
		Date:     "2026-01-01",
		Digest:   evidenceDigest(scenario, value),
		Via:      "cli",
	}
	return value
}

func writeEvidencePlan(t *testing.T, root string, scenarios map[string][]EvidenceEntry) {
	t.Helper()
	file := evidencePlanFile{SchemaVersion: 2, ChangeID: "example", Scenarios: map[string]ScenarioEvidence{}}
	for id, entries := range scenarios {
		file.Scenarios[id] = ScenarioEvidence{Evidence: entries}
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/changes/example/linkage-plan.json", string(content)+"\n")
}

func readEvidencePlan(t *testing.T, root, relative string) evidencePlanFile {
	t.Helper()
	var file evidencePlanFile
	if err := json.Unmarshal([]byte(readTestFile(t, root, relative)), &file); err != nil {
		t.Fatal(err)
	}
	return file
}

// writeEvidenceTest writes a named node test carrying the given anchor.
func writeEvidenceTest(t *testing.T, root, relative, anchor, title string) {
	t.Helper()
	writeFixture(t, root, relative, "import test from \"node:test\";\n"+
		"// @verifies "+anchor+"\n"+
		"void test(\""+title+"\", () => {});\n")
}

func diagnosticsWithCode(diagnostics []Diagnostic, code string) []Diagnostic {
	found := make([]Diagnostic, 0)
	for _, item := range diagnostics {
		if item.Code == code {
			found = append(found, item)
		}
	}
	return found
}

func identityOf(item Diagnostic) string {
	if item.IdentityID == nil {
		return ""
	}
	return *item.IdentityID
}

func verifyFixture(t *testing.T, root, stage string) Report {
	t.Helper()
	report, err := RunVerification(root, "example", stage, "")
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// @verifies scn.verificationstrategy.2779f7f381d3.unit
func TestProposalAcceptsApprovedEvidencePlan(t *testing.T) {
	root := evidenceFixture(t)
	missing := "scn.demo.cccccccccccc"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {
			approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic.")),
			approved(t, root, EvidenceEntry{
				ID:        evidenceScenarioID + ".e2e",
				Level:     "e2e",
				Rationale: "The shipped binary composes the steps.",
				Placement: "tests/cli.test.mts",
			}),
		},
		missing: {approved(t, root, entry(missing, "integration", "Needs the real store."))},
	})
	report := verifyFixture(t, root, "proposal")
	if report.Verdicts.Linkage != "pass" || len(report.Diagnostics) != 0 || report.Stages.Proposal.Status != "pass" {
		t.Fatalf("approved plan did not pass: %#v", report.Diagnostics)
	}
	requirement := report.Requirements[0]
	if requirement.Linkage != "planned" {
		t.Fatalf("requirement linkage = %s", requirement.Linkage)
	}
	scenario := requirement.Scenarios[0]
	if scenario.Linkage != "planned" || len(scenario.Evidence) != 2 || len(scenario.TestLinks) != 2 {
		t.Fatalf("scenario report = %#v", scenario)
	}
	want := []PlannedEvidence{
		{ID: evidenceScenarioID + ".unit", Level: "unit", Approval: "approved"},
		{ID: evidenceScenarioID + ".e2e", Level: "e2e", Approval: "approved", Placement: "tests/cli.test.mts"},
	}
	for index, planned := range want {
		if scenario.Evidence[index] != planned {
			t.Fatalf("evidence %d = %#v, want %#v", index, scenario.Evidence[index], planned)
		}
		link := scenario.TestLinks[index]
		if link.EvidenceID != planned.ID || link.Level != planned.Level || link.State != "planned" {
			t.Fatalf("link %d = %#v", index, link)
		}
	}
	content, err := MarshalDeterministic(report)
	if err != nil || !strings.Contains(string(content), `"evidenceId": "scn.demo.bbbbbbbbbbbb.e2e"`) {
		t.Fatalf("report JSON lacks evidence IDs: %v", err)
	}
}

func TestParseLinkagePlanRejectsMalformedFiles(t *testing.T) {
	for name, content := range map[string]string{
		"syntax":      "{",
		"v2 scenario": `{"schemaVersion":2,"scenarios":{"scn.demo.bbbbbbbbbbbb":"tests/a.test.mts#a"}}`,
		"v1 scenario": `{"schemaVersion":1,"scenarios":{"scn.demo.bbbbbbbbbbbb":{"evidence":[]}}}`,
	} {
		if _, err := parseLinkagePlan([]byte(content)); !errors.Is(err, errInvalidPlan) {
			t.Fatalf("%s: expected an invalid plan error, got %v", name, err)
		}
	}
	if _, _, valid := splitEvidenceID("scn.demo.bbbbbbbbbbbb", "scn.demo.cccccccccccc.unit"); valid {
		t.Fatal("an evidence ID of another scenario was accepted")
	}
	if _, err := readLinkagePlan(filepath.Join(fixtureRoot(t), "missing.json")); err == nil {
		t.Fatal("expected a read error")
	}
	plan, err := parseLinkagePlan([]byte(`{"requirements":{"req.demo.aaaaaaaaaaaa":"src/a.mts#a"}}`))
	if err != nil || plan.Requirements["req.demo.aaaaaaaaaaaa"] != "src/a.mts#a" || plan.EvidenceOnly {
		t.Fatalf("v1 plan = %#v, %v", plan, err)
	}
}

// @verifies scn.verificationstrategy.45a816cfbf7f.unit
func TestProposalRejectsMalformedEvidence(t *testing.T) {
	valid := func(level string) EvidenceEntry { return entry(evidenceScenarioID, level, "A reason.") }
	withApproval := func(approval EvidenceApproval) EvidenceEntry {
		value := valid("unit")
		value.Approval = &approval
		return value
	}
	cases := map[string]EvidenceEntry{
		"unknown level":       {ID: evidenceScenarioID + ".smoke", Level: "smoke", Rationale: "A reason."},
		"level mismatch":      {ID: evidenceScenarioID + ".e2e", Level: "unit", Rationale: "A reason."},
		"first ordinal":       {ID: evidenceScenarioID + ".unit.1", Level: "unit", Rationale: "A reason."},
		"malformed ordinal":   {ID: evidenceScenarioID + ".unit.x", Level: "unit", Rationale: "A reason."},
		"missing rationale":   {ID: evidenceScenarioID + ".unit", Level: "unit", Rationale: "  "},
		"approval via editor": withApproval(EvidenceApproval{Approver: "A", Date: "2026-01-01", Via: "editor"}),
		"approval approver":   withApproval(EvidenceApproval{Date: "2026-01-01", Via: "cli"}),
		"approval date":       withApproval(EvidenceApproval{Approver: "A", Via: "cli"}),
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			root := evidenceFixture(t)
			writeEvidencePlan(t, root, map[string][]EvidenceEntry{
				evidenceScenarioID:      {value},
				"scn.demo.cccccccccccc": {entry("scn.demo.cccccccccccc", "unit", "A reason.")},
			})
			invalid := diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics, "PLAN_EVIDENCE_INVALID")
			if len(invalid) != 1 || identityOf(invalid[0]) != value.ID {
				t.Fatalf("PLAN_EVIDENCE_INVALID = %#v", invalid)
			}
		})
	}

	root := evidenceFixture(t)
	second := valid("unit")
	second.ID += ".2"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {valid("unit"), valid("unit"), second},
	})
	invalid := diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics, "PLAN_EVIDENCE_INVALID")
	if len(invalid) != 1 || !strings.Contains(invalid[0].Message, "duplicate") {
		t.Fatalf("duplicate entries = %#v", invalid)
	}
}

// @verifies scn.verificationstrategy.aef528d23484.unit
func TestProposalRequiresEvidencePerScenario(t *testing.T) {
	root := evidenceFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {},
	})
	for _, stage := range []string{"proposal", "implementation"} {
		report := verifyFixture(t, root, stage)
		missing := diagnosticsWithCode(report.Diagnostics, "PLAN_EVIDENCE_MISSING")
		if report.Verdicts.Linkage != "fail" || len(missing) != 2 {
			t.Fatalf("%s: PLAN_EVIDENCE_MISSING = %#v", stage, missing)
		}
		for _, scenario := range report.Requirements[0].Scenarios {
			if scenario.Linkage != "missing" {
				t.Fatalf("%s: scenario %s linkage = %s", stage, scenario.ID, scenario.Linkage)
			}
		}
	}
}

// @verifies scn.verificationstrategy.509b8e9fab98.unit
func TestProposalRejectsUnknownPlanIDs(t *testing.T) {
	root := evidenceFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID:      {entry("scn.demo.cccccccccccc", "unit", "Listed under the wrong scenario.")},
		"scn.demo.cccccccccccc": {entry("scn.demo.cccccccccccc", "unit", "A reason.")},
		"scn.demo.ffffffffffff": {entry("scn.demo.ffffffffffff", "unit", "Not declared.")},
		"req.demo.aaaaaaaaaaaa": {entry("req.demo.aaaaaaaaaaaa", "unit", "Not a scenario.")},
	})
	unknown := diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics, "PLAN_UNKNOWN_ID")
	identities := make([]string, 0, len(unknown))
	for _, item := range unknown {
		identities = append(identities, identityOf(item))
	}
	sort.Strings(identities)
	want := "req.demo.aaaaaaaaaaaa,scn.demo.cccccccccccc.unit,scn.demo.ffffffffffff"
	if strings.Join(identities, ",") != want {
		t.Fatalf("PLAN_UNKNOWN_ID for %v, want %s", identities, want)
	}
}

// @verifies scn.verificationstrategy.6eea05b9b024.unit
func TestV1PlanStillVerifiesWithWarning(t *testing.T) {
	root := completeFixture(t, false)
	report := verifyFixture(t, root, "implementation")
	warnings := diagnosticsWithCode(report.Diagnostics, "PLAN_V1_DEPRECATED")
	if report.Verdicts.Linkage != "pass" || len(warnings) != 1 || warnings[0].Severity != "warning" ||
		!strings.Contains(warnings[0].Message, "0.2.0") || report.Summary.Warnings != 1 {
		t.Fatalf("v1 plan report = %s, %#v", report.Verdicts.Linkage, report.Diagnostics)
	}
	proposal := verifyFixture(t, root, "proposal")
	if proposal.Verdicts.Linkage != "pass" || proposal.Stages.Proposal.Status != "pass" ||
		proposal.Requirements[0].Scenarios[0].Evidence != nil {
		t.Fatalf("v1 proposal = %#v", proposal)
	}
	writeFixture(t, root, "artifacts/linkage-plan.json",
		`{"requirements":{"req.demo.aaaaaaaaaaaa":"src/demo.mts#other"},"scenarios":{}}`)
	mismatch := verifyFixture(t, root, "implementation")
	if !hasDiagnostic(mismatch.Diagnostics, "LINK_TARGET_MISMATCH") {
		t.Fatalf("v1 target rules no longer apply: %#v", mismatch.Diagnostics)
	}
}

func TestArchivedPlansMixSchemaVersions(t *testing.T) {
	root := archivedFixture(t)
	scenario := "scn.demo.bbbbbbbbbbbb"
	v2 := `{"schemaVersion":2,"scenarios":{"` + scenario + `":{"evidence":[{"id":"` + scenario +
		`.unit","level":"unit","rationale":"r"}]}}}`
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-example/linkage-plan.json", scopePlanForExample)
	writeFixture(t, root, "openspec/changes/archive/2026-02-01-rework/linkage-plan.json", v2)
	plan, diagnostics := loadArchivedPlans(root, verificationScope{currentSpecs: true})
	if !plan.usesEvidence(scenario) || plan.Scenarios[scenario] != "" || len(diagnostics) != 1 ||
		diagnostics[0].Source.Path != "openspec/changes/archive/2026-01-01-example/linkage-plan.json" {
		t.Fatalf("later v2 plan did not win: %#v, %#v", plan, diagnostics)
	}
	requirement := Requirement{ID: "req.demo.aaaaaaaaaaaa", Scenarios: []Scenario{{ID: scenario}}}
	if plan.requirementUsesEvidence(requirement) {
		t.Fatal("a requirement with a v1 target must keep the v1 rules")
	}
	if !plan.requirementUsesEvidence(Requirement{ID: "req.demo.dddddddddddd", Scenarios: []Scenario{{ID: scenario}}}) ||
		plan.requirementUsesEvidence(Requirement{ID: "req.demo.dddddddddddd"}) {
		t.Fatal("requirement rules do not follow their scenarios")
	}

	writeFixture(t, root, "openspec/changes/archive/2026-03-01-revert/linkage-plan.json", scopePlanForExample)
	plan, diagnostics = loadArchivedPlans(root, verificationScope{currentSpecs: true})
	if plan.usesEvidence(scenario) || len(diagnostics) != 2 {
		t.Fatalf("later v1 plan did not win: %#v", plan)
	}
	revert := filepath.Join(root, "openspec/changes/archive/2026-03-01-revert/linkage-plan.json")
	if err := os.Remove(revert); err != nil {
		t.Fatal(err)
	}
	report, err := verifyScope(verifyRequest{
		root: root, scope: verificationScope{currentSpecs: true}, mode: "proposal",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnostic(report.Diagnostics, "PLAN_UNAPPROVED") || hasDiagnostic(report.Diagnostics, "PLAN_UNKNOWN_ID") {
		t.Fatalf("mixed archive diagnostics = %#v", report.Diagnostics)
	}
}

// targetedPlanScenario parses the targeted fixture's scenario for plan checks.
func targetedPlanScenario(t *testing.T, root, id string) Scenario {
	t.Helper()
	parsed, err := parseScopeSpecs(root, configuredScope(t, root, changeScope("example")))
	if err != nil {
		t.Fatal(err)
	}
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			if scenario.ID == id {
				return scenario
			}
		}
	}
	t.Fatalf("no scenario %s", id)
	return Scenario{}
}

// @verifies scn.verificationstrategy.159fc8c6d372.unit
func TestEvidenceIsPlannedPerTarget(t *testing.T) {
	root := targetedFixture(t)
	writeTargetedPlan(t, root, true,
		targetedEntry(shareTextID, "ios", "unit"), targetedEntry(shareTextID, "android", "unit"),
		targetedEntry(shareTextID, "android", "e2e"), targetedEntry(shareSheetID, "ios", "unit"))
	report := verifyTargeted(t, root, "proposal")
	if report.Verdicts.Linkage != "pass" || len(report.Diagnostics) != 0 {
		t.Fatalf("a complete targeted plan failed: %#v", report.Diagnostics)
	}
	got := make([]string, 0)
	for _, entry := range report.Requirements[0].Scenarios[0].Evidence {
		got = append(got, entry.Target+":"+entry.ID+":"+entry.Level+":"+entry.Approval)
	}
	want := []string{
		"ios:" + shareTextID + ".ios.unit:unit:approved",
		"android:" + shareTextID + ".android.unit:unit:approved",
		"android:" + shareTextID + ".android.e2e:e2e:approved",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("planned evidence = %v", got)
	}
	second := targetedEntry(shareTextID, "ios", "unit")
	second.ID += ".2"
	scenario := targetedPlanScenario(t, root, shareTextID)
	if problem := evidenceEntryProblem(scenario, second, map[string]bool{}); problem != "" {
		t.Fatalf("a second ios unit entry is invalid: %s", problem)
	}
	withTarget := EvidenceEntry{ID: "x", Target: "ios", Level: "unit"}
	if evidenceDigest(scenario, withTarget) == evidenceDigest(scenario, EvidenceEntry{ID: "x", Level: "unit"}) {
		t.Fatal("the approval digest does not include the target")
	}
}

// @verifies scn.verificationstrategy.ef89652e0e06.unit
func TestMismatchedOrMissingTargetsAreInvalid(t *testing.T) {
	root := targetedFixture(t)
	writeFixture(t, root, "openspec/changes/example/specs/plain/spec.md", `<!-- stele: spec v1 -->
### Requirement: Plain
Verification-ID: req.plain.111111111111
#### Scenario: Plain works
Verification-ID: scn.plain.222222222222
- **WHEN** it runs
- **THEN** it passes
`)
	withoutTarget := targetedEntry(shareTextID, "ios", "unit")
	withoutTarget.Target = ""
	mismatched := targetedEntry(shareTextID, "android", "unit")
	mismatched.Target = "ios"
	plainWithTarget := EvidenceEntry{ID: "scn.plain.222222222222.unit", Target: "ios", Level: "unit", Rationale: "x"}
	writeTargetedPlan(t, root, true, withoutTarget, mismatched, plainWithTarget,
		targetedEntry(shareSheetID, "ios", "unit"))
	report := verifyTargeted(t, root, "proposal")
	invalid := diagnosticsWithCode(report.Diagnostics, "PLAN_EVIDENCE_INVALID")
	messages := make(map[string]string)
	for _, item := range invalid {
		messages[identityOf(item)] = item.Message
	}
	if len(invalid) != 3 ||
		!strings.Contains(messages[shareTextID+".ios.unit"], "needs a target") ||
		!strings.Contains(messages[shareTextID+".android.unit"], "must be "+shareTextID+".ios.unit") ||
		!strings.Contains(messages["scn.plain.222222222222.unit"], "declares no targets") {
		t.Fatalf("PLAN_EVIDENCE_INVALID = %#v", messages)
	}
	if report.Verdicts.Linkage != "fail" {
		t.Fatal("invalid targets did not fail")
	}
}

// @verifies scn.verificationstrategy.8d540b6ad130.unit
func TestEveryTargetOfAScenarioNeedsEvidence(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"change":"example","targets":{"vscode":{"paths":["vscode/**"]},`+
		`"zed":{"paths":["zed/**"]},"jetbrains":{"paths":["jetbrains/**"]}}}`)
	writeFixture(t, root, "openspec/changes/example/specs/lens/spec.md",
		`<!-- stele: spec v1; targets: vscode, zed, jetbrains -->
### Requirement: Show a lens
Verification-ID: req.lens.aaaaaaaaaaaa
#### Scenario: Lens on a function
Verification-ID: scn.lens.bbbbbbbbbbbb
- **WHEN** a function is anchored
- **THEN** a lens names the requirement
`)
	writeTargetedPlan(t, root, true, targetedEntry("scn.lens.bbbbbbbbbbbb", "vscode", "e2e"),
		targetedEntry("scn.lens.bbbbbbbbbbbb", "zed", "integration"))
	report := verifyTargeted(t, root, "proposal")
	missing := diagnosticsWithCode(report.Diagnostics, "PLAN_EVIDENCE_MISSING")
	if len(missing) != 1 || identityOf(missing[0]) != "scn.lens.bbbbbbbbbbbb" ||
		!strings.Contains(missing[0].Message, "on target jetbrains") || len(report.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v", report.Diagnostics)
	}
}

// @verifies scn.verificationstrategy.53e78ff15ea6.unit
func TestEvidenceForAnInapplicableTargetIsRejected(t *testing.T) {
	root := completeTargetedFixture(t)
	writeTargetedPlan(t, root, true,
		targetedEntry(shareTextID, "ios", "unit"), targetedEntry(shareTextID, "android", "unit"),
		targetedEntry(shareSheetID, "ios", "unit"), targetedEntry(shareSheetID, "android", "unit"))
	report := verifyTargeted(t, root, "proposal")
	codes := diagnosticCodes(report.Diagnostics)
	if !slices.Equal(codes, []string{"PLAN_TARGET_NOT_APPLICABLE"}) ||
		identityOf(report.Diagnostics[0]) != shareSheetID+".android.unit" ||
		!strings.Contains(report.Diagnostics[0].Message, "does not apply to (ios)") {
		t.Fatalf("diagnostics = %#v", report.Diagnostics)
	}
}

// @verifies scn.verificationstrategy.09bee2a82cfa.unit
func TestProposalAcceptsEveryRecordedApprovalProvenance(t *testing.T) {
	root := evidenceFixture(t)
	withVia := func(value EvidenceEntry, via string) EvidenceEntry {
		value = approved(t, root, value)
		value.Approval.Via = via
		return value
	}
	other := "scn.demo.cccccccccccc"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {
			withVia(entry(evidenceScenarioID, "unit", "Pure logic."), "cli"),
			withVia(entry(evidenceScenarioID, "integration", "Real files."), "agent-confirmed"),
			withVia(entry(evidenceScenarioID, "e2e", "Shipped binary."), "mcp-ui"),
		},
		other: {withVia(entry(other, "unit", "Pure logic."), "local-review")},
	})
	report := verifyFixture(t, root, "proposal")
	for _, code := range []string{"PLAN_EVIDENCE_INVALID", "PLAN_UNAPPROVED", "PLAN_APPROVAL_STALE"} {
		if found := diagnosticsWithCode(report.Diagnostics, code); len(found) != 0 {
			t.Fatalf("%s = %#v", code, found)
		}
	}
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {withVia(entry(evidenceScenarioID, "unit", "Pure logic."), "email")},
		other:              {withVia(entry(other, "unit", "Pure logic."), "local-review")},
	})
	invalid := diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics, "PLAN_EVIDENCE_INVALID")
	if len(invalid) != 1 || identityOf(invalid[0]) != evidenceScenarioID+".unit" ||
		!strings.Contains(invalid[0].Message, "via ui, cli, or agent-confirmed") {
		t.Fatalf("PLAN_EVIDENCE_INVALID = %#v", invalid)
	}
}

// historicalDesignTable is a design written under the earlier workflow: its
// verification table disagrees with the plan and claims an approval.
const historicalDesignTable = `## Decisions

Store values in memory.

## Verification plan (approved on 2026-01-01)

| Scenario | Level | Evidence ID | Rationale |
|---|---|---|---|
| ` + "`scn.demo.bbbbbbbbbbbb`" + ` | e2e | ` + "`scn.demo.bbbbbbbbbbbb.e2e`" + ` | Approved. |

Status: approved.
`

// @verifies scn.verificationstrategy.417f1b5fbda8.unit
func TestProposalIgnoresAVerificationTableInTheDesign(t *testing.T) {
	root := evidenceFixture(t)
	missing := "scn.demo.cccccccccccc"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
		missing:            {approved(t, root, entry(missing, "unit", "Pure logic."))},
	})
	outcome := func() string {
		report := verifyFixture(t, root, "proposal")
		content, err := MarshalDeterministic(struct {
			Diagnostics []Diagnostic
			Verdicts    any
			Stages      any
		}{report.Diagnostics, report.Verdicts, report.Stages})
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	without := outcome()
	unapproved := diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics, "PLAN_UNAPPROVED")
	if len(unapproved) != 1 || identityOf(unapproved[0]) != evidenceScenarioID+".unit" {
		t.Fatalf("PLAN_UNAPPROVED = %#v", unapproved)
	}
	writeFixture(t, root, "openspec/changes/example/design.md", historicalDesignTable)
	if with := outcome(); with != without {
		t.Fatalf("the design table changed the outcome:\nwithout: %s\nwith:    %s", without, with)
	}
	if readTestFile(t, root, "openspec/changes/example/design.md") != historicalDesignTable {
		t.Fatal("verification rewrote design.md")
	}
}

// @verifies scn.planapproval.a9372002be77.unit
func TestHumanOnlyProjectReportsAgentConfirmedApprovals(t *testing.T) {
	root := evidenceFixture(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	byAgent := approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic."))
	byAgent.Approval.Via = "agent-confirmed"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {byAgent},
		otherScenarioID:    {approved(t, root, entry(otherScenarioID, "unit", "Pure logic."))},
	})
	for _, stage := range []string{"proposal", "implementation"} {
		report := verifyFixture(t, root, stage)
		refused := diagnosticsWithCode(report.Diagnostics, "PLAN_APPROVAL_NOT_ALLOWED")
		if len(refused) != 1 || identityOf(refused[0]) != evidenceScenarioID+".unit" ||
			len(diagnosticsWithCode(report.Diagnostics, "PLAN_UNAPPROVED")) != 0 || report.Verdicts.Linkage != "fail" {
			t.Fatalf("%s diagnostics = %#v", stage, report.Diagnostics)
		}
		if evidence := report.Requirements[0].Scenarios[0].Evidence; evidence[0].Approval != "unapproved" {
			t.Fatalf("%s evidence = %#v", stage, evidence)
		}
	}
	var stdout, stderr bytes.Buffer
	Run([]string{"verify", "--stage", "proposal", "--change", "example", "--root", root}, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "PLAN_APPROVAL_NOT_ALLOWED") ||
		!strings.Contains(stdout.String(), "stele open --change example --phase plan") {
		t.Fatalf("report = %s", stdout.String())
	}

	archived := archivedFixture(t)
	writeFixture(t, archived, "stele.config.json", humanOnlyConfig)
	parsed, err := parseScopeSpecs(archived, verificationScope{currentSpecs: true})
	if err != nil {
		t.Fatal(err)
	}
	scenario := parsed.Requirements[0].Scenarios[0]
	archivedEntry := entry(evidenceScenarioID, "unit", "Pure logic.")
	archivedEntry.Approval = &EvidenceApproval{
		Approver: "Agent", Date: "2026-01-01", Via: "agent-confirmed",
		Digest: evidenceDigest(scenario, archivedEntry),
	}
	content, err := json.Marshal(evidencePlanFile{
		SchemaVersion: 2, ChangeID: "example",
		Scenarios: map[string]ScenarioEvidence{evidenceScenarioID: {Evidence: []EvidenceEntry{archivedEntry}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, archived, "openspec/changes/archive/2026-01-01-example/linkage-plan.json", string(content))
	report, err := verifyScope(verifyRequest{
		root: archived, scope: verificationScope{currentSpecs: true}, mode: "proposal",
	})
	if err != nil {
		t.Fatal(err)
	}
	if found := diagnosticsWithCode(report.Diagnostics, "PLAN_APPROVAL_NOT_ALLOWED"); len(found) != 0 {
		t.Fatalf("archived approvals were reported: %#v", found)
	}
}

// @verifies scn.statementapproval.ebbeccb7ee72.unit
func TestKeepAJointApprovalThroughWhitespaceAndPlacementEdits(t *testing.T) {
	root := threeEntryPlan(t)
	parsed, err := ParseSpecs(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	requirement := parsed.Requirements[0]
	evidence := map[string][]EvidenceEntry{}
	for id, planned := range readEvidencePlan(t, root, changePlanPath).Scenarios {
		evidence[id] = planned.Evidence
	}
	digest := statementDigest(requirement, evidence)
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		t.Fatalf("digest = %q", digest)
	}
	reordered := requirement
	reordered.Scenarios = slices.Clone(requirement.Scenarios)
	slices.Reverse(reordered.Scenarios)
	reordered.Title, reordered.Text = "  Return\tvalue ", "The system SHALL\n\nreturn  the stored value.\n"
	moved := map[string][]EvidenceEntry{}
	for id, entries := range evidence {
		moved[id] = slices.Clone(entries)
		slices.Reverse(moved[id])
		for index := range moved[id] {
			moved[id][index].Placement = "tests/elsewhere.test.mts"
		}
	}
	if statementDigest(reordered, moved) != digest {
		t.Fatal("order, whitespace, or placement changed the statement digest")
	}
	for name, change := range map[string]func(*Requirement, map[string][]EvidenceEntry){
		"title":     func(r *Requirement, _ map[string][]EvidenceEntry) { r.Title = "Return a value" },
		"wording":   func(r *Requirement, _ map[string][]EvidenceEntry) { r.Text = firstRequirementNew },
		"rationale": func(_ *Requirement, e map[string][]EvidenceEntry) { e[otherScenarioID][0].Rationale = "Other." },
		"target":    func(_ *Requirement, e map[string][]EvidenceEntry) { e[otherScenarioID][0].Target = "ios" },
		"level":     func(_ *Requirement, e map[string][]EvidenceEntry) { e[otherScenarioID][0].Level = "e2e" },
		"removed": func(_ *Requirement, e map[string][]EvidenceEntry) {
			e[evidenceScenarioID] = e[evidenceScenarioID][:1]
		},
	} {
		changed, entries := requirement, map[string][]EvidenceEntry{}
		for id, planned := range evidence {
			entries[id] = slices.Clone(planned)
		}
		change(&changed, entries)
		if statementDigest(changed, entries) == digest {
			t.Fatalf("%s left the statement digest unchanged", name)
		}
	}

	decide(t, root, approveTogether(firstRequirementID))
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, firstRequirementOld,
		"The system SHALL return\n\nthe stored\nvalue.", 1))
	plan := readEvidencePlan(t, root, changePlanPath)
	placed := plan.Scenarios[otherScenarioID].Evidence
	placed[0].Placement = "tests/value.test.mts"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: plan.Scenarios[evidenceScenarioID].Evidence, otherScenarioID: placed,
	})
	if state := statementOf(t, root, firstRequirementID).State; state != statementApproved {
		t.Fatalf("state = %s", state)
	}
	for _, found := range verifyFixture(t, root, "proposal").Diagnostics {
		if strings.HasPrefix(found.Code, "PLAN_") {
			t.Fatalf("finding %s %s", found.Code, found.Message)
		}
	}
}
