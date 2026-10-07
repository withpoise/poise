package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
)

// statementScenario and statementEntry are the parts of a scenario and of an
// evidence entry that a statement digest binds. Placement is advisory and
// left out, as in an evidence digest.
type statementScenario struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type statementEntry struct {
	ID        string `json:"id"`
	Target    string `json:"target,omitempty"`
	Level     string `json:"level"`
	Rationale string `json:"rationale"`
}

// normalizedText collapses every run of whitespace, so whitespace-only edits
// keep a statement digest.
func normalizedText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// statementDigest fingerprints a statement: a requirement's title and
// wording, every scenario under it, and every planned evidence entry of those
// scenarios, each sorted by ID with whitespace collapsed.
//
// @implements req.statementapproval.3e9fcb0ed0e5
// @implements req.statementapproval.80f14c756674
func statementDigest(requirement Requirement, evidence map[string][]EvidenceEntry) string {
	scenarios := make([]statementScenario, 0, len(requirement.Scenarios))
	entries := make([]statementEntry, 0)
	for _, scenario := range requirement.Scenarios {
		scenarios = append(scenarios, statementScenario{ID: scenario.ID, Text: normalizedScenarioText(scenario)})
		for _, entry := range evidence[scenario.ID] {
			entries = append(entries, statementEntry{
				ID: entry.ID, Target: entry.Target, Level: entry.Level, Rationale: entry.Rationale,
			})
		}
	}
	slices.SortFunc(scenarios, func(a, b statementScenario) int { return strings.Compare(a.ID, b.ID) })
	slices.SortStableFunc(entries, func(a, b statementEntry) int { return strings.Compare(a.ID, b.ID) })
	// Strings and slices of string structs cannot fail to marshal.
	payload, _ := json.Marshal(struct {
		RequirementID string              `json:"requirementId"`
		Title         string              `json:"title"`
		Text          string              `json:"text"`
		Scenarios     []statementScenario `json:"scenarios"`
		Entries       []statementEntry    `json:"entries"`
	}{requirement.ID, normalizedText(requirement.Title), normalizedText(requirement.Text), scenarios, entries})
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// markStatementDigests records on each planned entry the current statement
// digest of its requirement, computed once per requirement.
func markStatementDigests(requirements []Requirement, evidence map[string][]EvidenceEntry) {
	for _, requirement := range requirements {
		digest := statementDigest(requirement, evidence)
		for _, scenario := range requirement.Scenarios {
			entries := evidence[scenario.ID]
			for index := range entries {
				entries[index].statement = digest
			}
		}
	}
}

// hasStatementApproval reports whether any planned entry carries an approval
// made together with its requirement.
func hasStatementApproval(evidence map[string][]EvidenceEntry) bool {
	for _, entries := range evidence {
		for _, entry := range entries {
			if entry.Approval != nil && entry.Approval.StatementDigest != "" {
				return true
			}
		}
	}
	return false
}

// markSpecStatements marks the entries of a plan read without its
// specifications, parsing the specifications only when an approval needs
// the comparison. A requirement that does not parse leaves its entries
// unmarked, so their joint approvals read as stale rather than current.
func markSpecStatements(parse func() (ParsedSpecs, error), evidence map[string][]EvidenceEntry) {
	if hasStatementApproval(evidence) {
		parsed, _ := parse()
		markStatementDigests(parsed.Requirements, evidence)
	}
}

// statementMoved reports whether an entry's approval was made together with
// a statement whose digest is no longer current.
//
// @implements req.statementapproval.80f14c756674
func statementMoved(entry EvidenceEntry) bool {
	return entry.Approval != nil && entry.Approval.StatementDigest != "" &&
		entry.Approval.StatementDigest != entry.statement
}
