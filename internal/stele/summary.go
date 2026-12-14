package stele

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	// summaryByteLimit keeps a summary and a marker line within GitHub's
	// 65,536-character comment limit.
	summaryByteLimit = 64000
	// stepSummaryByteLimit is GitHub's limit of one step's summary.
	stepSummaryByteLimit = 1 << 20
)

// stepSummaryModes are the accepted values of --step-summary.
var stepSummaryModes = map[string]bool{"auto": true, "never": true}

// summaryCommands are the commands that write pull request summaries.
var summaryCommands = map[string]bool{"check": true, "validate": true, "verify": true}

// summarySink collects the scopes of one command run for its pull request
// summary, which is written once, after the run. A nil sink collects nothing.
type summarySink struct {
	// file is the resolved --summary-file path, and step the GitHub Actions
	// step summary file, each empty when not written.
	file, step string
	all        bool
	// root is the project root, and base what --summary-base found before
	// the run; nil without a base or for the current specifications.
	root   string
	base   *summaryBase
	scopes []summaryScope
	// checks are the failed steps of stele check before validation.
	checks []string
}

// newSummarySink returns a sink when a summary file is requested or, with
// --step-summary=auto, when GitHub Actions names a step summary file.
func newSummarySink(command string, parsed options) *summarySink {
	if !summaryCommands[command] {
		return nil
	}
	sink := &summarySink{all: parsed.allScopes, root: parsed.root}
	if parsed.summaryPath != "" {
		sink.file = resolveWithin(parsed.root, parsed.summaryPath)
	}
	if parsed.stepSummaryMode == "auto" {
		actions, _ := lookupEnv("GITHUB_ACTIONS")
		step, _ := lookupEnv("GITHUB_STEP_SUMMARY")
		if actions == "true" {
			sink.step = step
		}
	}
	if sink.file == "" && sink.step == "" {
		return nil
	}
	if parsed.summaryBase != "" && !parsed.specs {
		sink.base = resolveSummaryBase(parsed.root, parsed.summaryBase)
	}
	return sink
}

// summarize records one scope's run for the summary.
func (parsed options) summarize(input humanReportInput) {
	if parsed.summary != nil {
		parsed.summary.scopes = append(parsed.summary.scopes, newSummaryScope(parsed.root, input))
	}
}

// recorded is how many scopes the sink holds; 0 for a nil sink.
func (sink *summarySink) recorded() int {
	if sink == nil {
		return 0
	}
	return len(sink.scopes)
}

// addUnchecked records a scope of an --all run that could not be checked.
func (sink *summarySink) addUnchecked(scope verificationScope) {
	if sink != nil {
		name, kind, label := scopeName(scope)
		sink.scopes = append(sink.scopes, summaryScope{
			name: name, kind: kind, label: label, verdict: " — could not be checked; see the job log",
			directory: changeDirectory(sink.root, scope),
		})
	}
}

// addCheckSteps records the failed steps of stele check.
func (sink *summarySink) addCheckSteps(steps []checkStepSummary) {
	if sink == nil {
		return
	}
	for _, step := range steps {
		if step.code != 0 {
			sink.checks = append(sink.checks, strings.ToLower(step.name)+" ("+step.detail+")")
		}
	}
}

// flush writes the summary to --summary-file and appends it to the step
// summary. Only a failure to write --summary-file is an error.
//
// @implements req.prsummary.72ec0abf573a
func (sink *summarySink) flush(stderr io.Writer) error {
	if sink == nil || len(sink.scopes) == 0 {
		return nil
	}
	sink.base.warn(stderr)
	document := sink.document()
	content := boundedSummary(document, summaryByteLimit)
	if sink.file != "" {
		if err := writeSummaryFile(sink.file, content); err != nil {
			return fmt.Errorf("cannot write the summary to %s: %w", sink.file, err)
		}
	}
	if sink.step != "" {
		appendStepSummary(sink.step, content, renderSummary(document, verdictOnlyLimits()), stderr)
	}
	return nil
}

func writeSummaryFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, []byte(content))
}

// appendStepSummary appends a summary to the GitHub Actions step summary,
// or only its verdict lines when the whole would pass GitHub's limit. It
// only warns: the step summary never changes a run's result.
//
// @implements req.prsummary.bf2538447e3f
func appendStepSummary(path, content, verdicts string, stderr io.Writer) {
	size := int64(0)
	if info, err := os.Stat(path); err == nil {
		size = info.Size()
	}
	separator := choose(size > 0, "\n", "")
	switch {
	case size+int64(len(separator+content)) <= stepSummaryByteLimit:
	case size+int64(len(separator+verdicts)) <= stepSummaryByteLimit:
		content = verdicts
	default:
		_, _ = fmt.Fprintln(stderr, "stele: warning: the step summary is full; the pull request summary was not added")
		return
	}
	if err := appendFile(path, separator+content); err != nil {
		_, _ = fmt.Fprintf(stderr, "stele: warning: cannot write the step summary: %s\n", err)
	}
}

func appendFile(path, content string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(content)
	return errors.Join(writeErr, file.Close())
}

// summaryScope is what the summary shows of one scope.
type summaryScope struct {
	name, kind, label string
	validationCommand string
	passed            bool
	// verdict is the reason text after the verdict, as the terminal verdict
	// line gives it.
	verdict      string
	status       []string
	attention    []summaryEntry
	capabilities []summaryCapability
	delta        bool
	ui           []string
	revision     string
	dirty        bool
	// directory is a change's directory and anchored the files of its
	// resolved anchors, both relative to the root; changed and touched say
	// whether a pull request changes its directory and how many changed
	// files hold its anchors.
	directory string
	anchored  []string
	changed   bool
	touched   int
}

// summaryEntry is one attention item with its sub-items.
type summaryEntry struct {
	text  string
	items []string
}

// document assembles the recorded scopes in the order they are shown: for
// --all, every change in run order and then the current specifications.
// Against a base, only the changes the pull request changes get a section,
// and the others follow as lines, those with touched anchors first.
func (sink *summarySink) document() summaryDocument {
	document := summaryDocument{all: sink.all, table: sink.scopes, checks: sink.checks, base: sink.base}
	for _, scope := range sink.scopes {
		if scope.kind != "change" {
			continue
		}
		if sink.base.compared() {
			sink.base.classify(&scope)
		}
		if sink.all && sink.base.compared() && !scope.changed {
			document.others = append(document.others, scope)
			continue
		}
		document.sections = append(document.sections, scope)
	}
	slices.SortStableFunc(document.others, func(a, b summaryScope) int {
		return boolCount(b.touched > 0) - boolCount(a.touched > 0)
	})
	for _, scope := range sink.scopes {
		if scope.kind == "specs" {
			document.sections = append(document.sections, scope)
		}
	}
	for _, scope := range sink.scopes {
		if scope.revision != "" {
			document.revision, document.dirty = scope.revision, scope.dirty
			break
		}
	}
	return document
}

// newSummaryScope builds a scope's summary from the same input as its
// terminal report, so the two never disagree.
//
// @implements req.prsummary.7fe609b17f0b
func newSummaryScope(root string, input humanReportInput) summaryScope {
	report := *input.report
	human := buildHumanReport(input)
	name, kind, label := scopeName(input.scope)
	scope := summaryScope{
		name: name, kind: kind, label: label, passed: input.passed,
		validationCommand: scopedValidationCommand(input.scope),
		verdict:           strings.TrimPrefix(human.verdict, choose(input.passed, "PASSED  ", "FAILED  ")+label),
		revision:          choose(report.Repository.Revision == "uncommitted", "", report.Repository.Revision),
		dirty:             report.Repository.Dirty,
		anchored:          anchoredFiles(report),
	}
	index := newReportIndex(input)
	tests := classifyTests(input, index)
	statuses := evidenceStatuses(tests)
	scenarios := make(map[string]ScenarioReport)
	for _, requirement := range report.Requirements {
		for _, scenario := range requirement.Scenarios {
			scenarios[scenario.ID] = scenario
		}
	}
	var breaking []summaryBreaking
	if input.scope.currentSpecs {
		scope.capabilities = specsCapabilities(report)
	} else {
		parsed, _ := parseScopeSpecs(root, input.scope)
		scope.delta, scope.directory = true, changeDirectory(root, input.scope)
		scope.capabilities, breaking = changeDelta(deltaInput{
			root: root, scope: input.scope, parsed: parsed, scenarios: scenarios,
			evidence: func(scenario ScenarioReport) (string, string) {
				return scenarioApproval(scenario.Evidence), scenarioEvidenceStatus(scenario, statuses, report.Mode)
			},
		})
	}
	scope.status = summaryStatus(report)
	scope.attention = summaryAttention(breaking, human, tests, report)
	scope.ui = summaryUI(report.UI)
	return scope
}

// evidenceStatuses gives each evidence ID with executions its status:
// failed when a current run failed, else stale when a run used other
// inputs, else passed.
func evidenceStatuses(tests testSummary) map[string]string {
	statuses := make(map[string]string)
	record := func(executions []TestExecution, status string) {
		for _, execution := range executions {
			for _, id := range execution.EvidenceIDs {
				if statusRank(status) > statusRank(statuses[id]) {
					statuses[id] = status
				}
			}
		}
	}
	record(tests.passed, "passed")
	record(tests.stale, "stale")
	record(tests.failed, "failed")
	return statuses
}

func statusRank(status string) int {
	return map[string]int{"passed": 1, "stale": 2, "failed": 3}[status]
}

// scenarioApproval is the plan approval of a scenario's evidence entries.
func scenarioApproval(evidence []PlannedEvidence) string {
	if len(evidence) == 0 {
		return "–"
	}
	approved, stale := 0, 0
	for _, entry := range evidence {
		approved += boolCount(entry.Approval == "approved")
		stale += boolCount(entry.Approval == "stale")
	}
	switch {
	case stale > 0:
		return "stale"
	case approved == len(evidence):
		return "approved"
	}
	return fmt.Sprintf("%d of %d approved", approved, len(evidence))
}

// scenarioEvidenceStatus lists each planned entry's level and status, or the
// scenario's execution without planned entries.
func scenarioEvidenceStatus(scenario ScenarioReport, statuses map[string]string, mode string) string {
	if len(scenario.Evidence) == 0 {
		return strings.ReplaceAll(scenario.Execution.Outcome, "-", " ")
	}
	parts := make([]string, 0, len(scenario.Evidence))
	for _, entry := range scenario.Evidence {
		status := statuses[entry.ID]
		if status == "" {
			status = choose(mode == "implementation" && !anchoredEvidence(scenario, entry.ID), "missing", "not run")
		}
		parts = append(parts, joinNonEmpty(" ", entry.Target, entry.Level, status))
	}
	return strings.Join(parts, " · ")
}

func anchoredEvidence(scenario ScenarioReport, id string) bool {
	for _, link := range scenario.TestLinks {
		if link.EvidenceID == id && link.State == "resolved" {
			return true
		}
	}
	return false
}

// specsCapabilities counts the requirements, scenarios, and passed scenarios
// of each capability of the current specifications.
func specsCapabilities(report Report) []summaryCapability {
	order := make([]string, 0)
	counts := make(map[string][3]int)
	for _, requirement := range report.Requirements {
		name := capabilityOf(requirement.Source.Path)
		if _, seen := counts[name]; !seen {
			order = append(order, name)
		}
		value := counts[name]
		value[0]++
		for _, scenario := range requirement.Scenarios {
			value[1]++
			value[2] += boolCount(scenario.Execution.Outcome == "passed")
		}
		counts[name] = value
	}
	capabilities := make([]summaryCapability, 0, len(order))
	for _, name := range order {
		value := counts[name]
		capabilities = append(capabilities, summaryCapability{name: name, line: fmt.Sprintf("%s · %s · %d passed",
			plural(value[0], "requirement"), plural(value[1], "scenario"), value[2])})
	}
	return capabilities
}

// summaryStatus is the status line: the verdicts, plan approval, and human
// review, which never changes a verdict.
func summaryStatus(report Report) []string {
	status := []string{
		"Linkage **" + report.Verdicts.Linkage + "**",
		"Tests **" + strings.ReplaceAll(report.Verdicts.Execution, "-", " ") + "**",
	}
	if report.Verdicts.UI != "" {
		status = append(status, "UI **"+strings.ReplaceAll(report.Verdicts.UI, "-", " ")+"**")
	}
	approved, planned := 0, 0
	for _, counts := range planApprovals(&report) {
		approved, planned = approved+counts[0], planned+counts[1]
	}
	if planned > 0 {
		status = append(status, fmt.Sprintf("Plan **%d of %d approved**", approved, planned))
	}
	review := "Human review **" + strings.ReplaceAll(report.Stages.Review.Status, "-", " ") + "**"
	if revision := report.Stages.Review.ReviewedRevision; revision != nil && *revision != "" {
		review += " at " + summaryCode(shortRevision(*revision))
	}
	return append(status, review)
}

func shortRevision(revision string) string {
	if len(revision) > 12 {
		return revision[:12]
	}
	return revision
}

// summaryAttention lists what needs a reviewer: breaking changes, findings
// grouped by code, failed tests without their output, stale tests, failed
// UI captures, and a human review that requested changes or went stale.
func summaryAttention(breaking []summaryBreaking, human humanReport, tests testSummary,
	report Report,
) []summaryEntry {
	entries := make([]summaryEntry, 0)
	for _, item := range breaking {
		text := "**Breaking:** removes requirement " + summaryText(item.title) + " " + summaryCode(item.id)
		if !item.requirement {
			text = "**Breaking:** removes scenario " + summaryText(item.title) + " " + summaryCode(item.id) +
				" of requirement " + summaryText(item.owner)
		}
		entries = append(entries, summaryEntry{text: text})
	}
	for _, group := range human.groups {
		entry := summaryEntry{text: fmt.Sprintf("%s %s ×%d — %s", choose(group.severity == "error", markFail, markWarn),
			summaryCode(group.code), len(group.items), summaryText(group.meaning))}
		for index, item := range group.items {
			if index == reportItemLimit {
				entry.items = append(entry.items, fmt.Sprintf("… %d more", len(group.items)-reportItemLimit))
				break
			}
			entry.items = append(entry.items, joinNonEmpty(" ", summaryCodeOrEmpty(item.id),
				choose(item.id != "", summaryText(item.title), ""), summaryCodeOrEmpty(item.location),
				choose(item.detail != "", "— "+summaryText(item.detail), "")))
		}
		entries = append(entries, entry)
	}
	for _, execution := range tests.failed {
		location := execution.Path
		if line := tests.lines[execution.Path+"\x00"+pointerValue(execution.Selector)]; line > 0 {
			location = fmt.Sprintf("%s:%d", execution.Path, line)
		}
		name := pointerValue(execution.Selector)
		if name == "" {
			name = "(no exact test name)"
		}
		ids := make([]string, 0, len(execution.EvidenceIDs))
		for _, id := range execution.EvidenceIDs {
			ids = append(ids, summaryCode(id))
		}
		entries = append(entries, summaryEntry{text: joinNonEmpty(" · ",
			markFail+" Test failed: "+summaryText(name)+" — "+summaryCode(location), strings.Join(ids, " "))})
	}
	if stale := len(tests.stale); stale > 0 {
		entries = append(entries, summaryEntry{text: markWarn + " " + plural(stale, "stale test") +
			"; run `stele test` to refresh the evidence"})
	}
	if failed := failedCaptures(report.UI); failed > 0 {
		entries = append(entries, summaryEntry{text: markFail + " " + plural(failed, "failed UI capture")})
	}
	switch report.Stages.Review.Status {
	case "changes-requested", "stale":
		entries = append(entries, summaryEntry{
			text: markWarn + " Human review " + strings.ReplaceAll(report.Stages.Review.Status, "-", " "),
		})
	}
	return entries
}

func failedCaptures(section *UiReportSection) int {
	failed := 0
	if section != nil {
		for _, scope := range section.Scopes {
			for _, capture := range scope.Captures {
				failed += boolCount(capture.State == "failed")
			}
		}
	}
	return failed
}

// summaryUI gives one line per UI scope with the number of required captures
// in each state, never their references, media, or findings.
func summaryUI(section *UiReportSection) []string {
	if section == nil {
		return nil
	}
	lines := make([]string, 0, len(section.Scopes))
	for _, scope := range section.Scopes {
		counts := make(map[string]int)
		for _, capture := range scope.Captures {
			counts[capture.State]++
		}
		parts := []string{
			joinNonEmpty(" ", summaryCode(scope.ID), summaryText(scope.Kind), summaryText(scope.Target)),
			"mapping " + summaryText(scope.Approval), summaryText(strings.ReplaceAll(scope.Verdict, "-", " ")),
			fmt.Sprintf("%d passed", counts["passed"]),
		}
		states := mapsKeysInt(counts)
		sort.SliceStable(states, func(i, j int) bool { return uiStateRank(states[i]) < uiStateRank(states[j]) })
		for _, state := range states {
			if state != "passed" {
				label := summaryText(strings.ReplaceAll(state, "-", " "))
				parts = append(parts, fmt.Sprintf("%d %s", counts[state], label))
			}
		}
		lines = append(lines, strings.Join(parts, " · "))
	}
	return lines
}

func mapsKeysInt(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// scopedValidationCommand preserves a partial gate when a summary links to its full report.
func scopedValidationCommand(scope verificationScope) string {
	if len(scope.paths) == 0 {
		return ""
	}
	var command strings.Builder
	command.WriteString("stele validate --specs")
	for _, path := range scope.paths {
		command.WriteString(" --path '" + strings.ReplaceAll(path, "'", "'\"'\"'") + "'")
	}
	for _, target := range scope.selected {
		command.WriteString(" --target '" + strings.ReplaceAll(target, "'", "'\"'\"'") + "'")
	}
	return command.String()
}
