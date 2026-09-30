package stele

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Stale reason codes, in the order a reason lists them.
const (
	staleInputsChanged   = "inputs-changed"
	staleAdaptersChanged = "adapters-changed"
	staleScopeChanged    = "scope-changed"
	staleEvidenceFormat  = "evidence-format"
)

// staleFileLimit is how many files each list of a machine-readable reason
// names; staleSummaryFiles is how many a human-readable summary names.
const (
	staleFileLimit    = 50
	staleSummaryFiles = 3
)

// StaleReason says why a stored execution is stale, derived only from its
// recorded input set and the current one.
type StaleReason struct {
	Codes    []string       `json:"codes"`
	Changed  *StaleFiles    `json:"changed,omitempty"`
	Added    *StaleFiles    `json:"added,omitempty"`
	Removed  *StaleFiles    `json:"removed,omitempty"`
	Adapters []StaleAdapter `json:"adapters,omitempty"`
	Scope    *StaleScope    `json:"scope,omitempty"`
	// SchemaVersion is the version of evidence recorded before scoped inputs.
	SchemaVersion int `json:"schemaVersion,omitempty"`
}

// StaleFiles is a sorted list of at most fifty files and the list's total.
type StaleFiles struct {
	Files []string `json:"files"`
	Total int      `json:"total"`
}

// StaleAdapter is an adapter whose identity differs between the recorded
// and the current input set; a side is nil when the adapter is absent there.
type StaleAdapter struct {
	Name     string        `json:"name"`
	Recorded *InputAdapter `json:"recorded,omitempty"`
	Current  *InputAdapter `json:"current,omitempty"`
}

// StaleScope is a change of scope, with the current widening reasons.
type StaleScope struct {
	Recorded string          `json:"recorded"`
	Current  string          `json:"current"`
	Widened  []InputWidening `json:"widened,omitempty"`
}

// inputFreshness is, by test, the stale reason of every judged execution,
// nil when it is current, and why the evidence file as a whole is stale, if
// it is, for executions that were not judged one by one.
type inputFreshness struct {
	reasons map[testGroupKey]*StaleReason
	file    *StaleReason
}

// reason returns why an execution is stale, or nil when it is current.
func (freshness inputFreshness) reason(execution TestExecution) *StaleReason {
	if reason, found := freshness.reasons[executionKey(execution)]; found {
		return reason
	}
	return freshness.file
}

// current marks executions that ran again as current, and forgets the
// file's reason, since every stored execution was judged one by one.
func (freshness *inputFreshness) current(executions []TestExecution) {
	if freshness.reasons == nil {
		freshness.reasons = map[testGroupKey]*StaleReason{}
	}
	for _, execution := range executions {
		freshness.reasons[executionKey(execution)] = nil
	}
	freshness.file = nil
}

// digestFreshness judges evidence by digest equality alone, for a caller that
// has the digest of the current inputs but not the repository files.
func digestFreshness(evidence *Evidence, digest string) inputFreshness {
	freshness := inputFreshness{reasons: map[testGroupKey]*StaleReason{}}
	if evidence == nil {
		return freshness
	}
	changed := &StaleReason{Codes: []string{staleInputsChanged}}
	if evidence.InputDigest != digest {
		freshness.file = changed
	}
	for _, execution := range evidence.Executions {
		freshness.reasons[executionKey(execution)] = nil
		if cmp.Or(execution.InputDigest, evidence.InputDigest) != digest {
			freshness.reasons[executionKey(execution)] = changed
		}
	}
	return freshness
}

// stale reports whether an execution is stale.
func (freshness inputFreshness) stale(execution TestExecution) bool {
	return freshness.reason(execution) != nil
}

// judge decides, for every execution of stored evidence, whether its input
// set computed now still has the recorded digest, and why not. Evidence
// recorded before scoped inputs is stale throughout.
//
// @implements req.execution.7e4755bd8f60
// @implements req.execution.1940e05730f9
func (inputs *inputContext) judge(evidence *Evidence) (inputFreshness, error) {
	freshness := inputFreshness{reasons: map[testGroupKey]*StaleReason{}}
	if evidence == nil {
		return freshness, nil
	}
	if evidence.SchemaVersion < evidenceSchemaVersion {
		freshness.file = &StaleReason{Codes: []string{staleEvidenceFormat}, SchemaVersion: evidence.SchemaVersion}
	}
	recorded := make(map[string]InputSet, len(evidence.InputSets))
	for _, set := range evidence.InputSets {
		recorded[set.Digest] = set
	}
	definitions := make([]executionInputs, 0, len(evidence.Executions))
	for _, execution := range evidence.Executions {
		if _, found := recorded[execution.InputDigest]; found && evidence.SchemaVersion >= evidenceSchemaVersion {
			definitions = append(definitions, inputsOf(execution))
		}
	}
	if err := inputs.prepare(definitions); err != nil {
		return inputFreshness{}, err
	}
	for _, execution := range evidence.Executions {
		set, found := recorded[execution.InputDigest]
		switch {
		case evidence.SchemaVersion < evidenceSchemaVersion:
			freshness.reasons[executionKey(execution)] = &StaleReason{
				Codes: []string{staleEvidenceFormat}, SchemaVersion: evidence.SchemaVersion,
			}
			continue
		case !found:
			// Evidence that does not record the execution's input set cannot
			// say which input changed, only that the inputs differ.
			freshness.reasons[executionKey(execution)] = &StaleReason{Codes: []string{staleInputsChanged}}
			continue
		}
		freshness.reasons[executionKey(execution)] = nil
		if current := inputs.inputsFor(inputsOf(execution)); current.set.Digest != execution.InputDigest {
			freshness.reasons[executionKey(execution)] = staleReason(set, current)
		}
	}
	return freshness, nil
}

// staleReason compares a recorded input set with the current one.
func staleReason(recorded InputSet, current computedInputs) *StaleReason {
	reason := &StaleReason{Codes: []string{}}
	changed, added, removed := []string{}, []string{}, []string{}
	for file, digest := range current.set.Files {
		previous, known := recorded.Files[file]
		switch {
		case !known:
			added = append(added, file)
		case previous != digest:
			changed = append(changed, file)
		}
	}
	for file := range recorded.Files {
		if _, kept := current.set.Files[file]; !kept {
			removed = append(removed, file)
		}
	}
	reason.Changed, reason.Added, reason.Removed = staleFiles(changed), staleFiles(added), staleFiles(removed)
	if reason.Changed != nil || reason.Added != nil || reason.Removed != nil {
		reason.Codes = append(reason.Codes, staleInputsChanged)
	}
	if reason.Adapters = adapterChanges(recorded.Adapters, current.set.Adapters); len(reason.Adapters) > 0 {
		reason.Codes = append(reason.Codes, staleAdaptersChanged)
	}
	if recorded.Scope != current.set.Scope {
		reason.Codes = append(reason.Codes, staleScopeChanged)
		reason.Scope = &StaleScope{Recorded: recorded.Scope, Current: current.set.Scope, Widened: current.widened}
	}
	return reason
}

// staleFiles sorts a file list and keeps its first fifty, or nil when empty.
func staleFiles(files []string) *StaleFiles {
	if len(files) == 0 {
		return nil
	}
	slices.Sort(files)
	return &StaleFiles{Files: files[:min(len(files), staleFileLimit)], Total: len(files)}
}

// adapterChanges lists the adapters whose identity differs, by name.
func adapterChanges(recorded, current []InputAdapter) []StaleAdapter {
	byName := func(adapters []InputAdapter) map[string]InputAdapter {
		result := make(map[string]InputAdapter, len(adapters))
		for _, adapter := range adapters {
			result[adapter.Name] = adapter
		}
		return result
	}
	before, after := byName(recorded), byName(current)
	names := slices.Sorted(maps.Keys(before))
	for name := range after {
		if _, known := before[name]; !known {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	changes := make([]StaleAdapter, 0)
	for _, name := range names {
		previous, wasKnown := before[name]
		now, isKnown := after[name]
		if wasKnown && isKnown && previous == now {
			continue
		}
		change := StaleAdapter{Name: name}
		if wasKnown {
			change.Recorded = &previous
		}
		if isKnown {
			change.Current = &now
		}
		changes = append(changes, change)
	}
	return changes
}

// mergeStaleReasons combines the reasons of several executions, such as the
// tests of one evidence entry, into one; nil when none is stale.
func mergeStaleReasons(reasons []*StaleReason) *StaleReason {
	stale := slices.DeleteFunc(slices.Clone(reasons), func(reason *StaleReason) bool { return reason == nil })
	if len(stale) == 0 {
		return nil
	}
	merged := &StaleReason{}
	codes := map[string]bool{}
	for _, reason := range stale {
		for _, code := range reason.Codes {
			codes[code] = true
		}
		for _, adapter := range reason.Adapters {
			named := func(known StaleAdapter) bool { return known.Name == adapter.Name }
			if !slices.ContainsFunc(merged.Adapters, named) {
				merged.Adapters = append(merged.Adapters, adapter)
			}
		}
		merged.Scope = cmp.Or(merged.Scope, reason.Scope)
		merged.SchemaVersion = max(merged.SchemaVersion, reason.SchemaVersion)
	}
	for _, code := range []string{staleInputsChanged, staleAdaptersChanged, staleScopeChanged, staleEvidenceFormat} {
		if codes[code] {
			merged.Codes = append(merged.Codes, code)
		}
	}
	merged.Changed = mergeStaleFiles(stale, func(reason *StaleReason) *StaleFiles { return reason.Changed })
	merged.Added = mergeStaleFiles(stale, func(reason *StaleReason) *StaleFiles { return reason.Added })
	merged.Removed = mergeStaleFiles(stale, func(reason *StaleReason) *StaleFiles { return reason.Removed })
	slices.SortFunc(merged.Adapters, func(a, b StaleAdapter) int { return strings.Compare(a.Name, b.Name) })
	return merged
}

// mergeStaleFiles combines one file list of several reasons, keeping the
// largest total when a list was capped.
func mergeStaleFiles(reasons []*StaleReason, list func(*StaleReason) *StaleFiles) *StaleFiles {
	files := make([]string, 0)
	total := 0
	for _, reason := range reasons {
		if listed := list(reason); listed != nil {
			files = append(files, listed.Files...)
			total = max(total, listed.Total)
		}
	}
	slices.Sort(files)
	merged := staleFiles(slices.Compact(files))
	if merged != nil {
		merged.Total = max(merged.Total, total)
	}
	return merged
}

// staleSummary is a reason's summary, or plain "stale" without a reason.
func staleSummary(reason *StaleReason) string {
	if reason == nil {
		return "stale"
	}
	return reason.summary()
}

// summary is a reason in one line for people, such as `stale: src/money.ts
// changed`, naming at most three files.
func (reason *StaleReason) summary() string {
	parts := make([]string, 0, len(reason.Codes))
	for _, code := range reason.Codes {
		switch code {
		case staleInputsChanged:
			parts = append(parts, reason.filesSummary())
		case staleAdaptersChanged:
			parts = append(parts, adaptersSummary(reason.Adapters))
		case staleScopeChanged:
			parts = append(parts, scopeSummary(reason.Scope))
		case staleEvidenceFormat:
			parts = append(parts, fmt.Sprintf("recorded before scoped inputs (evidence schema %d)",
				reason.SchemaVersion))
		}
	}
	return "stale: " + strings.Join(parts, "; ")
}

func (reason *StaleReason) filesSummary() string {
	files := make([]string, 0)
	total := 0
	for _, list := range []*StaleFiles{reason.Changed, reason.Added, reason.Removed} {
		if list != nil {
			files = append(files, list.Files...)
			total += list.Total
		}
	}
	slices.Sort(files)
	files = slices.Compact(files)
	if len(files) == 0 {
		return "inputs changed"
	}
	named := strings.Join(files[:min(len(files), staleSummaryFiles)], ", ")
	if others := total - min(len(files), staleSummaryFiles); others > 0 {
		return fmt.Sprintf("%s and %d more inputs changed", named, others)
	}
	return named + " changed"
}

func adaptersSummary(adapters []StaleAdapter) string {
	parts := make([]string, 0, len(adapters))
	for _, adapter := range adapters {
		switch {
		case adapter.Recorded == nil:
			parts = append(parts, adapter.Name+" added")
		case adapter.Current == nil:
			parts = append(parts, adapter.Name+" removed")
		case adapter.Recorded.Version != adapter.Current.Version:
			parts = append(parts, fmt.Sprintf("%s changed from %s to %s", adapter.Name, adapter.Recorded.Version,
				adapter.Current.Version))
		default:
			parts = append(parts, adapter.Name+" changed")
		}
	}
	return strings.Join(parts, ", ")
}

func scopeSummary(scope *StaleScope) string {
	if scope.Current == inputScopeScoped {
		return "inputs are now scoped"
	}
	causes := make([]string, 0, len(scope.Widened))
	for _, widening := range scope.Widened {
		causes = append(causes, widening.describe())
	}
	return "inputs widened to the repository (" + strings.Join(causes, ", ") + ")"
}

// describe names a widening reason for people.
func (widening InputWidening) describe() string {
	switch widening.Code {
	case wideningUnresolved:
		return fmt.Sprintf("%s:%d imports %q, which does not resolve", widening.Path, widening.Line,
			widening.Specifier)
	case wideningUnanalyzed:
		return widening.Path + " could not be analyzed"
	default:
		return widening.Path + " is end-to-end evidence without declared inputs"
	}
}
