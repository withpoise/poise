package stele

import "slices"

// The provenance values a decision records: how it was made. A person
// decided in a review UI (viaUI), at a terminal or by its flags (viaCLI), or
// an agent recorded a confirmation a human gave in conversation
// (viaAgentConfirmed).
const (
	viaUI             = "ui"
	viaCLI            = "cli"
	viaAgentConfirmed = "agent-confirmed"
)

// viaRow is one row of the provenance table: a value new decisions
// record, and the earlier values that read as it.
type viaRow struct {
	value   string
	earlier []string
}

// provenances is the one place that defines how a decision is recorded. A
// later change adds a value by adding a row; a value outside the table is
// refused.
var viaTable = []viaRow{
	{value: viaUI, earlier: []string{"local-review", "remote-review", "mcp-ui"}},
	{value: viaCLI},
	{value: viaAgentConfirmed},
}

// readProvenance reads a stored or requested `via`: a value of the table as
// itself, an earlier value as the value it reads as, and anything else as
// unknown. Stored files keep the value they hold.
//
// @implements req.revieweridentity.bfc7f72e8708
func readProvenance(via string) (string, bool) {
	for _, row := range viaTable {
		if row.value == via || slices.Contains(row.earlier, via) {
			return row.value, true
		}
	}
	return "", false
}

// recordableProvenance reports whether a new decision may record the value:
// exactly one of the table's values, never an earlier one.
//
// @implements req.revieweridentity.a280f1d17867
func recordableProvenance(via string) bool {
	return slices.ContainsFunc(viaTable, func(row viaRow) bool { return row.value == via })
}

// presentedProvenance is the `via` shown for a stored one: the table value an
// earlier value reads as, and an empty or unknown value as stored.
func presentedProvenance(via string) string {
	if read, known := readProvenance(via); known {
		return read
	}
	return via
}

// provenanceNames lists the values a new decision may record, for messages.
func provenanceNames() []string {
	names := make([]string, 0, len(viaTable))
	for _, row := range viaTable {
		names = append(names, row.value)
	}
	return names
}

// knownProvenance reports whether a stored `via` is a value of the table or
// an earlier value that reads as one.
func knownProvenance(via string) bool {
	_, known := readProvenance(via)
	return known
}

// presentedApproval is an approval record as a review shows it: an earlier
// provenance read as ui. The stored plan is not changed.
//
// @implements req.revieweridentity.bfc7f72e8708
func presentedApproval(approval *EvidenceApproval) *EvidenceApproval {
	if approval == nil {
		return nil
	}
	presented := *approval
	presented.Via = presentedProvenance(presented.Via)
	return &presented
}
