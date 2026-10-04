package stele

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Archive blocker codes, in the order the result lists them.
const (
	blockerPlanUnapproved        = "PLAN_UNAPPROVED"
	blockerPlanApprovalStale     = "PLAN_APPROVAL_STALE"
	blockerEvidenceFailed        = "EVIDENCE_FAILED"
	blockerEvidenceNotRun        = "EVIDENCE_NOT_RUN"
	blockerEvidenceStale         = "EVIDENCE_STALE"
	blockerCheckFailed           = "CHECK_FAILED"
	blockerReviewMissing         = "REVIEW_MISSING"
	blockerReviewStale           = "REVIEW_STALE"
	blockerReviewChangesRequired = "REVIEW_CHANGES_REQUESTED"
	blockerWorktreeDirty         = "WORKTREE_DIRTY"
	blockerUpstreamUnarchived    = "UPSTREAM_UNARCHIVED"
	blockerDependencyCycle       = "DEPENDENCY_CYCLE"
)

// archivedByFile is the record an archive writes into the archived change.
const archivedByFile = "archived-by.json"

// planCoveredCodes are verification findings that the plan and evidence
// blockers already report from the review snapshot.
var planCoveredCodes = []string{"PLAN_UNAPPROVED", "PLAN_APPROVAL_STALE", "PLAN_APPROVAL_NOT_ALLOWED"}

// Seams of the archive service that tests replace: the bundled OpenSpec
// run, implementation verification, the annotation repair, and the record
// writer.
var (
	runArchiveOpenSpec  = runBundledOpenSpec
	verifyArchiveScope  = verifyScope
	repairArchivedSpecs = func(root string, specs verificationScope, directory string) error {
		_, err := annotateScopes(root, []verificationScope{specs}, false, directory)
		return err
	}
	writeArchivedBy = writeJSON
)

// ArchiveBlocker is one reason a change cannot be archived yet.
type ArchiveBlocker struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Target  string `json:"target,omitempty"`
}

// ArchiveEligibility is core's answer to whether a change may be archived,
// bound to the digest of its current implementation review.
type ArchiveEligibility struct {
	SchemaVersion int              `json:"schemaVersion"`
	Change        string           `json:"change"`
	Eligible      bool             `json:"eligible"`
	Digest        string           `json:"digest"`
	Blockers      []ArchiveBlocker `json:"blockers"`
	// root and scope are the absolute project root and the change's
	// verification scope the result was computed for.
	root  string
	scope verificationScope
}

// ArchiveActor is who archived a change and how: the person's name and, where
// known, email, and ui, cli, or agent-confirmed. Login is only read: an
// earlier remote archive stored a Tailscale login there, which is never
// presented and never written again.
type ArchiveActor struct {
	Reviewer string `json:"reviewer"`
	Email    string `json:"email,omitempty"`
	Via      string `json:"via"`
	Login    string `json:"login,omitempty"`
}

// ArchiveRequest archives one change at the digest its reviewer saw.
type ArchiveRequest struct {
	Root           string
	Change         string
	ExpectedDigest string
	Actor          ArchiveActor
	// Date is the archive time; empty means now.
	Date string
}

// ArchiveResult is a completed archive: where the change went and which
// current specifications changed.
type ArchiveResult struct {
	SchemaVersion int          `json:"schemaVersion"`
	Archived      bool         `json:"archived"`
	Change        string       `json:"change"`
	Digest        string       `json:"digest"`
	ArchiveDir    string       `json:"archiveDir"`
	Specs         []string     `json:"specs"`
	Actor         ArchiveActor `json:"actor"`
	Date          string       `json:"date"`
}

// archivedByRecord is the archived-by.json record beside the archived change.
type archivedByRecord struct {
	SchemaVersion int          `json:"schemaVersion"`
	Change        string       `json:"change"`
	Digest        string       `json:"digest"`
	Revision      string       `json:"revision,omitempty"`
	Date          string       `json:"date"`
	Actor         ArchiveActor `json:"actor"`
}

// ArchiveBlockedError refuses an archive of a change with blockers.
type ArchiveBlockedError struct{ Eligibility ArchiveEligibility }

func (blocked *ArchiveBlockedError) Error() string {
	codes := make([]string, 0, len(blocked.Eligibility.Blockers))
	for _, blocker := range blocked.Eligibility.Blockers {
		codes = append(codes, blocker.Code)
	}
	return fmt.Sprintf("change %s cannot be archived yet: %s", blocked.Eligibility.Change,
		strings.Join(slices.Compact(codes), ", "))
}

// errArchiveUnknownChange refuses a change that is not active.
var errArchiveUnknownChange = errors.New("no active change")

// activeChangeDirectory returns the directory of an active change, or an
// error for a name that is not one.
func activeChangeDirectory(root, change string) (string, error) {
	if change == "" || change == "archive" || change != filepath.Base(change) || strings.HasPrefix(change, ".") {
		return "", fmt.Errorf("%w named %q", errArchiveUnknownChange, change)
	}
	directory := filepath.Join(root, "openspec", "changes", change)
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w named %q", errArchiveUnknownChange, change)
	}
	return directory, nil
}

// ComputeArchiveEligibility decides from the saved repository whether a
// change may be archived. It writes nothing.
//
// @implements req.changearchive.7aba6611ea54
func ComputeArchiveEligibility(root, change string) (ArchiveEligibility, error) {
	absolute, err := absolutePath(root)
	if err != nil {
		return ArchiveEligibility{}, err
	}
	if _, err := activeChangeDirectory(absolute, change); err != nil {
		return ArchiveEligibility{}, err
	}
	scope := ReviewScope{Kind: "change", ID: change}
	verification, err := reviewVerificationScope(absolute, diskFiles{}, scope)
	if err != nil {
		return ArchiveEligibility{}, err
	}
	snapshot, err := ComposeReviewSnapshot(absolute, ReviewRequest{Phase: reviewPhaseImplementation, Scope: scope})
	if err != nil {
		return ArchiveEligibility{}, err
	}
	checks, err := archiveCheckBlockers(absolute, verification)
	if err != nil {
		return ArchiveEligibility{}, err
	}
	// The snapshot has just read the record, so it reads again.
	record, _ := newLocalReviewRecordStore(diskFiles{}, absolute).Read()
	blockers := slices.Concat(planBlockers(snapshot), evidenceBlockers(snapshot), checks,
		reviewBlockers(record, scope, snapshot.Digest), worktreeBlockers(absolute, change, snapshot),
		dependencyBlockers(loadChangeGraph(absolute, verification), change))
	return ArchiveEligibility{
		SchemaVersion: 1, Change: change, Eligible: len(blockers) == 0, Digest: snapshot.Digest, Blockers: blockers,
		root: absolute, scope: verification,
	}, nil
}

func planBlockers(snapshot ReviewSnapshotV1) []ArchiveBlocker {
	blockers := make([]ArchiveBlocker, 0)
	for _, evidence := range reviewEvidenceOf(snapshot) {
		switch evidence.Approval {
		case "approved":
		case "stale":
			blockers = append(blockers, ArchiveBlocker{
				Code: blockerPlanApprovalStale, Target: evidence.ID,
				Message: fmt.Sprintf("The approval of %s no longer matches its scenario or plan entry.", evidence.ID),
			})
		default:
			blockers = append(blockers, ArchiveBlocker{
				Code: blockerPlanUnapproved, Target: evidence.ID,
				Message: fmt.Sprintf("%s has no approval this project accepts.", evidence.ID),
			})
		}
	}
	return blockers
}

func evidenceBlockers(snapshot ReviewSnapshotV1) []ArchiveBlocker {
	blockers := make([]ArchiveBlocker, 0)
	for _, evidence := range reviewEvidenceOf(snapshot) {
		execution := evidence.Execution
		switch {
		case execution.Status == "not-run":
			blockers = append(blockers, ArchiveBlocker{
				Code: blockerEvidenceNotRun, Target: evidence.ID,
				Message: fmt.Sprintf("%s has no stored run.", evidence.ID),
			})
		case execution.Status != "passed":
			blockers = append(blockers, ArchiveBlocker{
				Code: blockerEvidenceFailed, Target: evidence.ID,
				Message: fmt.Sprintf("The last run of %s was %s.", evidence.ID, execution.Status),
			})
		case execution.Freshness == "stale" || evidence.SourceComparison.Status == "changed":
			blockers = append(blockers, ArchiveBlocker{
				Code: blockerEvidenceStale, Target: evidence.ID,
				Message: fmt.Sprintf("%s passed on inputs or test sources that changed since.", evidence.ID),
			})
		}
	}
	return blockers
}

// archiveCheckBlockers runs the checks of `stele check --change` on the saved
// state without running tests: identities, annotations, OpenSpec strict
// validation, and implementation verification with the stored evidence. It
// reports each error the plan and evidence blockers do not already cover,
// and each UI scope whose captures did not pass.
func archiveCheckBlockers(root string, scope verificationScope) ([]ArchiveBlocker, error) {
	blockers := make([]ArchiveBlocker, 0)
	identities, _ := checkIdentities(root, []verificationScope{scope})
	annotations, _ := checkAnnotations(root, []verificationScope{scope})
	for _, step := range []checkStepSummary{identities, annotations} {
		if step.code != 0 {
			blockers = append(blockers, ArchiveBlocker{
				Code: blockerCheckFailed, Message: step.name + ": " + step.detail,
			})
		}
	}
	if passed, err := validateProjectOpenSpec(root, scope); !passed {
		blockers = append(blockers, ArchiveBlocker{
			Code: blockerCheckFailed, Message: "OpenSpec strict validation failed: " + errorText(err),
		})
	}
	report, err := verifyArchiveScope(verifyRequest{root: root, scope: scope, mode: "implementation"})
	if err != nil {
		return nil, err
	}
	for _, item := range report.Diagnostics {
		if item.Severity != "error" || slices.Contains(planCoveredCodes, item.Code) {
			continue
		}
		blocker := ArchiveBlocker{Code: blockerCheckFailed, Message: item.Code + ": " + item.Message}
		if item.Source != nil {
			blocker.Target = fmt.Sprintf("%s:%d", item.Source.Path, item.Source.Line)
		}
		blockers = append(blockers, blocker)
	}
	return append(blockers, uiBlockers(report.UI)...), nil
}

// uiBlockers reports each UI scope whose captures did not pass.
func uiBlockers(section *UiReportSection) []ArchiveBlocker {
	blockers := make([]ArchiveBlocker, 0)
	if section == nil {
		return blockers
	}
	for _, ui := range section.Scopes {
		if ui.Verdict == "passed" {
			continue
		}
		code := map[string]string{"failed": blockerEvidenceFailed, "stale": blockerEvidenceStale}[ui.Verdict]
		blockers = append(blockers, ArchiveBlocker{
			Code: choose(code == "", blockerEvidenceNotRun, code), Target: ui.ID,
			Message: fmt.Sprintf("The captures of UI scope %s are %s.", ui.ID, ui.Verdict),
		})
	}
	return blockers
}

func errorText(err error) string {
	if err == nil {
		return "no details"
	}
	return err.Error()
}

// reviewBlockers applies the human review rule: the newest whole-change
// implementation approval must be at the current digest, and no
// changes-requested decision on the change may follow it.
func reviewBlockers(record ReviewRecord, scope ReviewScope, digest string) []ArchiveBlocker {
	approval := -1
	for index, decision := range record.Decisions {
		if decision.Phase == reviewPhaseImplementation && decision.Scope == scope &&
			decision.Selection == (ReviewSelection{}) && decision.Decision == "approved" {
			approval = index
		}
	}
	if approval < 0 {
		return []ArchiveBlocker{{
			Code: blockerReviewMissing, Target: scope.ID,
			Message: "No human approved the implementation review of the whole change.",
		}}
	}
	blockers := make([]ArchiveBlocker, 0)
	approved := record.Decisions[approval]
	if approved.Digest != digest {
		blockers = append(blockers, ArchiveBlocker{
			Code: blockerReviewStale, Target: scope.ID,
			Message: fmt.Sprintf("%s approved the implementation on %s at %s; the review is now %s.",
				approved.Reviewer, approved.Date, approved.Digest, digest),
		})
	}
	for _, decision := range record.Decisions[approval+1:] {
		if decision.Phase == reviewPhaseImplementation && decision.Scope == scope &&
			decision.Decision == "changes-requested" {
			blockers = append(blockers, ArchiveBlocker{
				Code: blockerReviewChangesRequired, Target: decisionTarget(scope, decision.Selection),
				Message: fmt.Sprintf("%s requested changes on %s after the approval.",
					decision.Reviewer, decision.Date),
			})
		}
	}
	return blockers
}

func decisionTarget(scope ReviewScope, selection ReviewSelection) string {
	switch {
	case selection.ScenarioID != "":
		return selection.ScenarioID
	case selection.RequirementID != "":
		return selection.RequirementID
	case selection.Path != "":
		return selection.Path
	}
	return scope.ID
}

// worktreeBlockers reports uncommitted paths of the change: its directory,
// the current specifications of its capabilities, and its changed files.
// Generated artifacts and advisories never block.
//
// @implements req.advisoryreview.007cb66c2a0b
func worktreeBlockers(root, change string, snapshot ReviewSnapshotV1) []ArchiveBlocker {
	paths := []string{"openspec/changes/" + change}
	for _, capability := range snapshot.SpecChanges {
		paths = append(paths, "openspec/specs/"+capability.Capability)
	}
	for _, file := range snapshot.Implementation.ChangedFiles {
		if !strings.HasPrefix(file.Path, "artifacts/") {
			paths = append(paths, file.Path)
		}
	}
	output, ok := executeReviewGit(root, append([]string{
		"status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--",
	}, paths...)...)
	if !ok {
		return []ArchiveBlocker{{
			Code: blockerWorktreeDirty, Message: "Stele could not read the Git status of the change's files.",
		}}
	}
	dirty := make([]string, 0)
	for entry := range bytes.SplitSeq(output, []byte{0}) {
		if len(entry) > 3 && !isCoordinationPath(filepath.ToSlash(string(entry[3:]))) {
			dirty = append(dirty, filepath.ToSlash(string(entry[3:])))
		}
	}
	sort.Strings(dirty)
	blockers := make([]ArchiveBlocker, 0, len(dirty))
	for _, path := range slices.Compact(dirty) {
		blockers = append(blockers, ArchiveBlocker{
			Code: blockerWorktreeDirty, Target: path, Message: path + " has uncommitted changes.",
		})
	}
	return blockers
}

// ArchiveChange archives a change at the expected digest: it recomputes
// eligibility under the project mutation lock, runs the bundled OpenSpec
// archive and the annotation repair, checks that no history was lost, and
// records who archived it beside the archived change.
//
// @implements req.changearchive.c6ddece3b48c
func ArchiveChange(request ArchiveRequest) (ArchiveResult, error) {
	if !recordableProvenance(request.Actor.Via) {
		return ArchiveResult{}, fmt.Errorf("unsupported archive provenance %q; use %s", request.Actor.Via,
			strings.Join(provenanceNames(), ", "))
	}
	if request.Actor.Via == viaAgentConfirmed && projectApprovalPolicy(diskFiles{}, request.Root).humanOnly() {
		return ArchiveResult{}, errHumanApprovalRequired
	}
	release, err := lockProjectMutations(request.Root)
	if err != nil {
		return ArchiveResult{}, err
	}
	defer release()
	if err := refuseWhileClaimed(request.Root, ReviewScope{Kind: "change", ID: request.Change},
		agentPath(request.Actor.Via, false)); err != nil {
		return ArchiveResult{}, err
	}
	eligibility, err := ComputeArchiveEligibility(request.Root, request.Change)
	if err != nil {
		return ArchiveResult{}, err
	}
	if request.ExpectedDigest != eligibility.Digest {
		return ArchiveResult{}, &ReviewConflict{CurrentDigest: eligibility.Digest}
	}
	if !eligibility.Eligible {
		return ArchiveResult{}, &ArchiveBlockedError{Eligibility: eligibility}
	}
	return archiveEligibleChange(request, eligibility)
}

func archiveEligibleChange(request ArchiveRequest, eligibility ArchiveEligibility) (ArchiveResult, error) {
	root, digest := eligibility.root, eligibility.Digest
	changes := filepath.Join(root, "openspec", "changes")
	history := filepath.Join(changes, "archive")
	changeFiles := treeDigests(filepath.Join(changes, request.Change))
	archived := treeDigests(history)
	specs := filepath.Join(root, "openspec", "specs")
	specsBefore := treeDigests(specs)
	if output, err := runArchiveOpenSpec(root, "archive", request.Change, "--yes"); err != nil {
		return ArchiveResult{}, fmt.Errorf("OpenSpec archive failed: %s", choose(output == "", err.Error(), output))
	}
	directory, err := newArchiveDirectory(history, request.Change, archived)
	if err != nil {
		return ArchiveResult{}, err
	}
	if err := checkArchiveHistory(history, directory, changeFiles, archived); err != nil {
		return ArchiveResult{}, err
	}
	specsScope := eligibility.scope
	specsScope.changeID, specsScope.currentSpecs = "", true
	if err := repairArchivedSpecs(root, specsScope, filepath.Join(history, directory)); err != nil {
		return ArchiveResult{}, fmt.Errorf("the change is archived, but repairing the specifications failed; "+
			"run `stele annotate --specs --targets-from openspec/changes/archive/%s`: %w", directory, err)
	}
	date := request.Date
	if date == "" {
		date = time.Now().UTC().Format(time.RFC3339)
	}
	revision, _ := gitState(root)
	record := archivedByRecord{
		SchemaVersion: 1, Change: request.Change, Digest: digest, Date: date, Actor: request.Actor,
		Revision: choose(revision == "uncommitted", "", revision),
	}
	if err := writeArchivedBy(filepath.Join(history, directory, archivedByFile), record); err != nil {
		return ArchiveResult{}, err
	}
	if _, err := appendEvent(root, filepath.Join(history, directory), EventV1{
		Kind: eventChangeArchived, Change: request.Change,
		Actor:  EventActor{Via: request.Actor.Via, Name: request.Actor.Reviewer},
		Digest: digest, Revision: record.Revision,
		Data: EventData{ArchiveDir: "openspec/changes/archive/" + directory},
	}); err != nil {
		return ArchiveResult{}, err
	}
	return ArchiveResult{
		SchemaVersion: 1, Archived: true, Change: request.Change, Digest: digest,
		ArchiveDir: "openspec/changes/archive/" + directory, Specs: changedSpecs(specsBefore, treeDigests(specs)),
		Actor: request.Actor, Date: date,
	}, nil
}

// treeDigests maps each file below a directory, by slash path relative to
// it, to its content digest. A missing directory has none.
func treeDigests(directory string) map[string]string {
	digests := make(map[string]string)
	_ = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		// An unreadable entry has no digest, so a check that needs it fails.
		if err == nil && !entry.IsDir() {
			if content, readErr := os.ReadFile(path); readErr == nil {
				relative, _ := filepath.Rel(directory, path)
				sum := sha256.Sum256(content)
				digests[filepath.ToSlash(relative)] = hex.EncodeToString(sum[:])
			}
		}
		return nil
	})
	return digests
}

// newArchiveDirectory finds the one archive directory OpenSpec created for
// the change.
func newArchiveDirectory(history, change string, before map[string]string) (string, error) {
	existing := make(map[string]bool)
	for path := range before {
		existing[strings.SplitN(path, "/", 2)[0]] = true
	}
	entries, _ := os.ReadDir(history)
	created := make([]string, 0, 1)
	for _, entry := range entries {
		if entry.IsDir() && !existing[entry.Name()] && strings.HasSuffix(entry.Name(), "-"+change) {
			created = append(created, entry.Name())
		}
	}
	if len(created) != 1 {
		return "", fmt.Errorf("OpenSpec did not create one archive directory for %s (found %d)", change, len(created))
	}
	return created[0], nil
}

// checkArchiveHistory confirms that every earlier archived file is unchanged
// and every file of the change arrived unchanged in its archive directory.
func checkArchiveHistory(history, directory string, changeFiles, archived map[string]string) error {
	after := treeDigests(history)
	lost := make([]string, 0)
	for path, digest := range archived {
		if after[path] != digest {
			lost = append(lost, "openspec/changes/archive/"+path)
		}
	}
	for path, digest := range changeFiles {
		if after[directory+"/"+path] != digest {
			lost = append(lost, "openspec/changes/archive/"+directory+"/"+path)
		}
	}
	if len(lost) > 0 {
		sort.Strings(lost)
		return fmt.Errorf("the archive changed or lost history: %s", strings.Join(lost, ", "))
	}
	return nil
}

// changedSpecs lists the current specification files an archive created or
// changed, as project paths.
func changedSpecs(before, after map[string]string) []string {
	changed := make([]string, 0)
	for path, digest := range after {
		if before[path] != digest {
			changed = append(changed, "openspec/specs/"+path)
		}
	}
	sort.Strings(changed)
	return changed
}
