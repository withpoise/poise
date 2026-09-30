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
		"only after the human explicitly confirmed the shown mappings in the conversation",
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
	phase  string
	via    string
	login  string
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
	report, model, err := loadUIContext(request.root, request.scope)
	if err != nil {
		return result, err
	}
	if model == nil {
		return result, errNoUIPlan
	}
	for _, item := range model.diagnostics {
		if item.Code == "UI_PLAN_INVALID" || item.Code == "UI_PLAN_UNSUPPORTED" {
			return result, fmt.Errorf("fix the UI plan before approving: %s", item.Message)
		}
	}
	phase := choose(request.phase == "", reviewPhasePlan, request.phase)
	if request.expectDigest != "" &&
		composeUIReview(report, model, request.scope, phase, uiReviewSelection{}).Digest != request.expectDigest {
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
	for _, state := range pending {
		decision := "approve"
		if request.mode == approveInteractively {
			decision = askUIDecision(reader, request.output, state, behavior, model.config)
		}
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
	for _, loaded := range model.plans {
		if _, modified := files[loaded.path]; modified {
			files[loaded.path] = canonicalUIPlan(loaded.plan)
		}
	}
	return result, writeFilesTogether(files)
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
				Revision: request.revision, Login: request.login,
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
	return choose(request.mode == approveConfirmedInChat, "agent-confirmed", "cli")
}

// askUIDecision shows one mapping with its inventory changes and reads
// approve, reject, or skip. The end of input skips the rest.
//
// @implements req.designcoverage.613b1f4c22b9
func askUIDecision(reader *bufio.Scanner, output io.Writer, state *uiScopeState,
	behavior map[string]reviewBehavior, config *UiConfig,
) string {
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

// uiApproveCommand runs `stele ui approve`.
func uiApproveCommand(parsed options, stdout, stderr io.Writer) int {
	mode, err := selectApprovalMode(parsed)
	if errors.Is(err, errApprovalNeedsConfirmation) {
		err = errUIApprovalNeedsConfirmation
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	approver := parsed.approver
	if approver == "" {
		approver = gitUserName(parsed.root)
	}
	if approver == "" {
		return writeCommandError(stderr, errors.New("no approver: set git config user.name or pass --by NAME"))
	}
	revision, _ := gitState(parsed.root)
	scope := resolveScope(parsed)
	result, err := approveUIMappings(uiApprovalRequest{
		root: parsed.root, scope: scope, selections: parsed.selections, mode: mode, approver: approver,
		date: approvalDate(), revision: choose(revision == "uncommitted", "", revision),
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
	via := choose(mode == approveConfirmedInChat, "agent-confirmed", "cli")
	for _, id := range result.Approved {
		_, _ = fmt.Fprintf(stdout, "✓ approved UI mapping %s by %s (via %s)\n", id, approver, via)
	}
	if len(result.Rejected) > 0 {
		_, _ = fmt.Fprintf(stdout, "Rejected, revise these UI mappings and ask again: %s\n",
			strings.Join(result.Rejected, ", "))
	}
	return 0
}
