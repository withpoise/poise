package stele

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var errUIApprovalNeedsConfirmation = errors.New(
	"stele ui approve needs a human decision: run it in an interactive terminal to review each UI mapping, " +
		"pass --all --yes to approve every pending mapping, or, as an agent, pass --confirmed-in-chat " +
		"--expect-digest DIGEST only after the human explicitly confirmed the mappings shown with that digest " +
		"in the conversation; stele ui approve --show prints the pending mappings and their review digest",
)

// uiApprovalRequest selects the UI mappings to decide and how.
type uiApprovalRequest struct {
	root         string
	scope        verificationScope
	selections   []string
	mode         approvalMode
	approver     string
	date         string
	revision     string
	expectDigest string
	// phase is the UI review phase the expected digest belongs to, plan
	// when empty; via, when set, is the provenance of a host approval, and
	// requires every selection to be pending or stale.
	phase string
	via   string
	// email is the approver's email where the surface knows it.
	email  string
	input  io.Reader
	output io.Writer
}

// approveUIMappings records approvals for the pending and stale mappings of
// the selected scopes, and writes each approved scope's current inventory as
// its durable snapshot, without thumbnails, beside the plan. The plans and
// snapshots are written together or not at all. Only this function writes UI
// approvals.
//
// @implements req.uiverification.54c3d4cf9e98
// @implements req.designcoverage.613b1f4c22b9
func approveUIMappings(request uiApprovalRequest) (approvalResult, error) {
	result := approvalResult{Approved: []string{}, Rejected: []string{}}
	report, model, err := loadApprovableUI(request.root, request.scope)
	if err != nil {
		return result, err
	}
	phase := choose(request.phase == "", reviewPhasePlan, request.phase)
	review := composeUIReview(report, model, request.scope, phase, uiReviewSelection{})
	if request.expectDigest != "" && review.Digest != request.expectDigest {
		return result, errUISnapshotStale
	}
	if err := refuseDecidedScopes(model, request); err != nil {
		return result, err
	}
	pending, err := pendingUIScopes(model, request.selections)
	if err != nil {
		return result, err
	}
	reader := bufio.NewScanner(request.input)
	files := make(map[string][]byte)
	behavior := reportBehavior(report)
	decided := make([]*uiScopeState, 0, len(pending))
	outcomes := make(map[string]string, len(pending))
	for _, state := range pending {
		decision := "approve"
		if request.mode == approveInteractively {
			decision = askUIDecision(reader, request.output, state, behavior, model.config)
		}
		decided = append(decided, state)
		outcomes[state.scope.ID] = map[string]string{
			"approve": outcomeApproved, "reject": outcomeRejected, "skip": outcomeSkipped,
		}[decision]
		switch decision {
		case "approve":
			approveUIScope(state, request)
			snapshot := filepath.Join(filepath.Dir(state.plan.path), uiInventoriesDir, state.scope.ID+".json")
			files[snapshot], _ = MarshalDeterministic(withoutThumbnails(*state.current))
			files[state.plan.path] = nil
			result.Approved = append(result.Approved, state.scope.ID)
		case "reject":
			result.Rejected = append(result.Rejected, state.scope.ID)
		}
	}
	if len(result.Approved) == 0 && len(result.Rejected) == 0 {
		return result, nil
	}
	for _, loaded := range model.plans {
		if _, modified := files[loaded.path]; modified {
			files[loaded.path] = canonicalUIPlan(loaded.plan)
		}
	}
	template := PlanDecision{
		Kind: decisionKindUI, Phase: phase, Reviewer: request.approver, Date: request.date,
		Via: uiApprovalVia(request), Email: request.email, Revision: request.revision,
		Scope: ReviewScope{Kind: review.Scope.Kind, ID: review.Scope.ID}, ReviewDigest: review.Digest,
	}
	if err := addUIDecisions(files, decided, outcomes, template); err != nil {
		return approvalResult{Approved: []string{}, Rejected: []string{}}, err
	}
	return result, writeUIDecision(request.root, template, files, result.Approved)
}

// writeUIDecision writes a UI mapping decision under the project mutation
// lock, unless an agent records it while a request of the change is
// claimed, and records the ui.approved event of the approved scopes.
//
// @implements req.agentevents.a1f2e9204986
// @implements req.agentrequests.5bc1972cfc53
func writeUIDecision(root string, template PlanDecision, files map[string][]byte, approved []string) error {
	release, err := lockProjectMutations(root)
	if err != nil {
		return err
	}
	defer release()
	if err := refuseWhileClaimed(root, template.Scope, agentPath(template.Via, false)); err != nil {
		return err
	}
	if err := writeFilesTogether(files); err != nil || len(approved) == 0 {
		return err
	}
	return recordChangeEvent(root, template.Scope, EventV1{
		Kind: eventUIApproved, Actor: EventActor{Via: template.Via, Name: template.Reviewer},
		Digest: template.ReviewDigest, Revision: template.Revision, Data: EventData{Scopes: approved},
	})
}

// addUIDecisions appends one UI mapping decision per UI plan it decides to
// the approval log beside that plan, as version 2, among the files written
// together with the approvals.
//
// @implements req.uiverification.54c3d4cf9e98
func addUIDecisions(
	files map[string][]byte,
	decided []*uiScopeState,
	outcomes map[string]string,
	template PlanDecision,
) error {
	order := make([]string, 0)
	byPlan := make(map[string][]DecidedEntry)
	for _, state := range decided {
		path := state.plan.path
		if _, seen := byPlan[path]; !seen {
			order = append(order, path)
		}
		byPlan[path] = append(byPlan[path], DecidedEntry{
			ID: state.scope.ID, Outcome: outcomes[state.scope.ID], Digest: state.mapping,
			InventoryDigest: state.current.Digest,
		})
	}
	for _, path := range order {
		logPath := approvalLogPath(path)
		log, err := readApprovalLog(diskFiles{}, logPath)
		if err != nil {
			return err
		}
		decision := template
		decision.Entries = byPlan[path]
		decision.ID = decisionID(decision)
		log.SchemaVersion = max(log.SchemaVersion, approvalLogUIVersion)
		log.Decisions = append(log.Decisions, decision)
		stampLogVersion(&log)
		// A log is strings, slices, and maps of strings; marshaling cannot fail.
		files[logPath], _ = MarshalDeterministic(log)
	}
	return nil
}

// loadApprovableUI loads the UI review of a scope whose UI plan can be
// approved: it exists and is valid.
func loadApprovableUI(root string, scope verificationScope) (Report, *uiModel, error) {
	report, model, err := loadUIContext(root, scope)
	if err != nil {
		return Report{}, nil, err
	}
	if model == nil {
		return Report{}, nil, errNoUIPlan
	}
	for _, item := range model.diagnostics {
		if item.Code == "UI_PLAN_INVALID" || item.Code == "UI_PLAN_UNSUPPORTED" {
			return Report{}, nil, fmt.Errorf("fix the UI plan before approving: %s", item.Message)
		}
	}
	return report, model, nil
}

// refuseDecidedScopes refuses a host approval that names an approved scope:
// the browser approves only what it showed as pending or stale.
func refuseDecidedScopes(model *uiModel, request uiApprovalRequest) error {
	for _, selection := range request.selections {
		if state := model.scopes[selection]; request.via != "" && state != nil && state.approval == "approved" {
			return fmt.Errorf("%w: UI scope %s is already approved", errUISelection, selection)
		}
	}
	return nil
}

// pendingUIScopes lists the selected scopes whose mapping is pending or
// stale. An unknown selection fails, and so does a pending scope without an
// inventory, which has nothing to review yet.
func pendingUIScopes(model *uiModel, selections []string) ([]*uiScopeState, error) {
	for _, value := range selections {
		if state := model.scopes[value]; state == nil || !state.selected {
			return nil, fmt.Errorf("%w: %s names no UI scope", errUISelection, value)
		}
	}
	pending := make([]*uiScopeState, 0)
	for _, state := range model.selectedScopes() {
		if state.approval == "approved" || (len(selections) > 0 && !contains(selections, state.scope.ID)) {
			continue
		}
		if state.current == nil {
			return nil, fmt.Errorf("UI scope %s has no inventory to approve; run stele ui discover first",
				state.scope.ID)
		}
		pending = append(pending, state)
	}
	return pending, nil
}

// approveUIScope writes the approval record into the scope of its plan.
func approveUIScope(state *uiScopeState, request uiApprovalRequest) {
	for index := range state.plan.plan.Scopes {
		scope := &state.plan.plan.Scopes[index]
		if scope.ID == state.scope.ID {
			scope.Approval = &UiApproval{
				Approver: request.approver, Date: request.date, Digest: state.mapping,
				InventoryDigest: state.current.Digest, Via: uiApprovalVia(request),
				Revision: request.revision,
			}
		}
	}
}

// uiApprovalVia is the provenance a UI approval records: the host's, or
// the command line's by its mode.
func uiApprovalVia(request uiApprovalRequest) string {
	if request.via != "" {
		return request.via
	}
	return choose(request.mode == approveConfirmedInChat, viaAgentConfirmed, viaCLI)
}

// askUIDecision shows one mapping with its inventory changes and reads
// approve, reject, or skip. The end of input skips the rest.
//
// @implements req.designcoverage.613b1f4c22b9
func askUIDecision(reader *bufio.Scanner, output io.Writer, state *uiScopeState,
	behavior map[string]reviewBehavior, config *UiConfig,
) string {
	describeUIScope(output, state, behavior, config)
	for {
		_, _ = fmt.Fprint(output, "Approve, reject, or skip? [a/r/s] ")
		if !reader.Scan() {
			_, _ = fmt.Fprintln(output)
			return "skip"
		}
		switch strings.ToLower(strings.TrimSpace(reader.Text())) {
		case "a", "approve", "y", "yes":
			return "approve"
		case "r", "reject":
			return "reject"
		case "", "s", "skip":
			return "skip"
		}
	}
}

// describeUIScope shows one mapping: its linked behavior, design,
// entrypoint, variants, inventory, member changes, and design coverage.
//
// @implements req.designcoverage.613b1f4c22b9
func describeUIScope(output io.Writer, state *uiScopeState, behavior map[string]reviewBehavior, config *UiConfig) {
	scope := state.scope
	_, _ = fmt.Fprintf(output, "\n%s %s%s (%s)\n", scope.ID, scope.Kind, choose(scope.Title != "", " "+scope.Title, ""),
		state.approval)
	for _, id := range scope.linkedBehavior() {
		_, _ = fmt.Fprintf(output, "  behavior:   %s %s\n", id, behavior[id].title)
	}
	_, _ = fmt.Fprintf(output, "  design:     %s %s%s %s\n", scope.Design.Provider, state.locator,
		choose(scope.Design.Selector != "", " selector "+scope.Design.Selector, ""), scope.Design.Digest)
	_, _ = fmt.Fprintf(output, "  entrypoint: %s %s%s\n", scope.Entrypoint.Kind, scope.Entrypoint.Ref,
		choose(scope.Target != "", " · target "+scope.Target, ""))
	for _, variant := range scope.Variants {
		_, _ = fmt.Fprintf(output, "  variant:    %s (%s)\n", variant.Key, environmentText(scope.environment(variant)))
	}
	_, _ = fmt.Fprintf(output, "  inventory:  %s · %s\n", plural(len(state.current.Members), "member"),
		state.current.Digest)
	for _, member := range state.current.Members {
		_, _ = fmt.Fprintf(output, "    %s %s %s\n", member.Key, member.Kind, member.Title)
	}
	if summary := state.delta.summary(); summary != "" {
		_, _ = fmt.Fprintf(output, "  changes:    %s\n", summary)
	}
	var coverage strings.Builder
	renderDesignCoverage(&coverage, designCoverage(state, config, reviewPhasePlan, nil), reportStyle{})
	_, _ = io.WriteString(output, coverage.String())
}

// writeFilesTogether writes every file or none: each is written to a
// temporary file first, then all are renamed into place, and a failed
// rename restores the files already replaced.
func writeFilesTogether(files map[string][]byte) error {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	temporary := make([]string, 0, len(paths))
	cleanup := func() {
		for _, name := range temporary {
			_ = os.Remove(name)
		}
	}
	for _, path := range paths {
		name, err := writeTemporary(path, files[path])
		if err != nil {
			cleanup()
			return err
		}
		temporary = append(temporary, name)
	}
	previous := make(map[string][]byte)
	for index, path := range paths {
		if content, err := os.ReadFile(path); err == nil {
			previous[path] = content
		}
		if err := renameFile(temporary[index], path); err != nil {
			for _, replaced := range paths[:index] {
				restoreFile(replaced, previous[replaced])
			}
			cleanup()
			return err
		}
	}
	return nil
}

// writeTemporary writes content to a temporary file beside path.
func writeTemporary(path string, content []byte) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	file, err := createTemporaryFile(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(content)
	err = errors.Join(writeErr, file.Close(), os.Chmod(file.Name(), 0o644))
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return file.Name(), err
}

// restoreFile puts back a replaced file's previous content, or removes a
// file that did not exist before.
func restoreFile(path string, content []byte) {
	if content == nil {
		_ = os.Remove(path)
		return
	}
	_ = os.WriteFile(path, content, 0o644)
}

// selectUIApprovalMode adds the summary modes to the approval modes of
// `stele ui approve`: the read-only summary, approval by a shown digest,
// and one question after the summary.
//
// @implements req.uiverification.54c3d4cf9e98
func selectUIApprovalMode(parsed options) (approvalMode, error) {
	if parsed.show {
		if parsed.all || parsed.yes || parsed.confirmedInChat || parsed.expectDigest != "" {
			return 0, errors.New("--show only prints the UI mappings; it cannot be combined with --all, --yes, " +
				"--confirmed-in-chat, or --expect-digest")
		}
		return approveShow, nil
	}
	if parsed.all && !parsed.yes && parsed.expectDigest != "" {
		parsed.yes = true
	}
	mode, err := selectApprovalMode(parsed, "stele ui approve")
	if errors.Is(err, errApprovalNeedsConfirmation) {
		err = errUIApprovalNeedsConfirmation
	}
	if mode == approveInteractively && parsed.all {
		return approveAfterSummary, err
	}
	return mode, err
}

// showUIMappings prints the selected pending and stale mappings, the
// plan-phase UI review digest, and the command that approves exactly
// them, and returns that digest and how many mappings it showed.
//
// @implements req.uiverification.54c3d4cf9e98
func showUIMappings(parsed options, scope verificationScope, stdout io.Writer) (string, int, error) {
	report, model, err := loadApprovableUI(parsed.root, scope)
	if err != nil {
		return "", 0, err
	}
	pending, err := pendingUIScopes(model, parsed.selections)
	if err != nil {
		return "", 0, err
	}
	digest := composeUIReview(report, model, scope, reviewPhasePlan, uiReviewSelection{}).Digest
	if len(pending) == 0 {
		_, _ = fmt.Fprintf(stdout, "No pending or stale UI mappings to decide in %s.\n",
			strings.TrimPrefix(scopeFlagOf(parsed), "--"))
		return digest, 0, nil
	}
	_, _ = fmt.Fprintf(stdout, "UI mapping approval, %s\n%s to decide\n", strings.TrimPrefix(scopeFlagOf(parsed), "--"),
		plural(len(pending), "UI mapping"))
	behavior := reportBehavior(report)
	for _, state := range pending {
		describeUIScope(stdout, state, behavior, model.config)
	}
	selections := ""
	if len(parsed.selections) > 0 {
		selections = " " + strings.Join(parsed.selections, " ")
	}
	_, _ = fmt.Fprintf(stdout, "\nUI review digest: %s\n", digest)
	_, _ = fmt.Fprintf(stdout, "Approve exactly these UI mappings: stele ui approve %s%s --all --expect-digest %s\n",
		scopeFlagOf(parsed), selections, digest)
	return digest, len(pending), nil
}

// summarizeUIMappings prints the summary of `stele ui approve --show` and
// `--all` in a terminal and, for --all, asks once. It returns the digest
// shown and whether to approve every mapping shown, or else the exit code.
func summarizeUIMappings(
	parsed options,
	scope verificationScope,
	mode approvalMode,
	stdout, stderr io.Writer,
) (string, int, bool) {
	digest, count, err := showUIMappings(parsed, scope, stdout)
	switch {
	case errors.Is(err, errNoUIPlan):
		return "", reportNoUIPlan(parsed, scope, stdout), false
	case err != nil:
		return "", writeCommandError(stderr, err), false
	case mode == approveShow || count == 0:
		return "", 0, false
	case !confirmAllShown(bufio.NewScanner(standardInput), stdout, count, "UI mappings"):
		_, _ = fmt.Fprintln(stdout, "Nothing was approved.")
		return "", 0, false
	}
	return digest, 0, true
}

// uiApproveCommand runs `stele ui approve`.
func uiApproveCommand(parsed options, stdout, stderr io.Writer) int {
	mode, err := selectUIApprovalMode(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	approver, email := gitIdentity(parsed.root, parsed.approver)
	if approver == "" && mode != approveShow {
		return writeCommandError(stderr, errors.New("no approver: set git config user.name or pass --by NAME"))
	}
	scope := resolveScope(parsed)
	if mode == approveShow || mode == approveAfterSummary {
		digest, code, decide := summarizeUIMappings(parsed, scope, mode, stdout, stderr)
		if !decide {
			return code
		}
		mode, parsed.expectDigest = approveAll, digest
	}
	revision, _ := gitState(parsed.root)
	result, err := approveUIMappings(uiApprovalRequest{
		root: parsed.root, scope: scope, selections: parsed.selections, mode: mode, approver: approver,
		email: email, date: approvalDate(), revision: choose(revision == "uncommitted", "", revision),
		expectDigest: parsed.expectDigest, input: standardInput, output: stdout,
	})
	if errors.Is(err, errNoUIPlan) {
		return reportNoUIPlan(parsed, scope, stdout)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if len(result.Approved) == 0 && len(result.Rejected) == 0 {
		_, _ = fmt.Fprintln(stdout, "No pending or stale UI mappings were decided.")
		return 0
	}
	via := choose(mode == approveConfirmedInChat, viaAgentConfirmed, viaCLI)
	for _, id := range result.Approved {
		_, _ = fmt.Fprintf(stdout, "✓ approved UI mapping %s by %s (via %s)\n", id, approver, via)
	}
	if len(result.Rejected) > 0 {
		_, _ = fmt.Fprintf(stdout, "Rejected, revise these UI mappings and ask again: %s\n",
			strings.Join(result.Rejected, ", "))
	}
	return 0
}
