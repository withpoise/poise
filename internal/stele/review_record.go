package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	reviewRecordSchemaVersion = 1
	defaultReviewRecordPath   = "artifacts/review.json"
)

var writeReviewRecord = writeJSON

// ReviewDecision is one append-only, phase-scoped, revision-bound human
// decision.
type ReviewDecision struct {
	Phase     string          `json:"phase"`
	Scope     ReviewScope     `json:"scope"`
	Selection ReviewSelection `json:"selection,omitzero"`
	Reviewer  string          `json:"reviewer"`
	Date      string          `json:"date"`
	Decision  string          `json:"decision"`
	Note      string          `json:"note,omitempty"`
	Digest    string          `json:"snapshotDigest"`
	Revision  string          `json:"revision,omitempty"`
	// Email is the reviewer's email where the surface knows it. Via is how
	// the decision was made, ui, cli, or agent-confirmed; Login is only read:
	// an earlier remote-review decision stored a Tailscale login there, which
	// is never presented and never written again.
	Email string `json:"email,omitempty"`
	Via   string `json:"via,omitempty"`
	Login string `json:"login,omitempty"`
}

// presentedReviewDecision is a stored decision as it is shown: an earlier
// provenance read as ui, and no Tailscale login. The stored record is not
// changed.
//
// @implements req.revieweridentity.bfc7f72e8708
func presentedReviewDecision(decision ReviewDecision) ReviewDecision {
	decision.Via, decision.Login = presentedProvenance(decision.Via), ""
	return decision
}

// ReviewRecord is the versioned human-review history stored separately from
// plans and evidence.
type ReviewRecord struct {
	SchemaVersion int              `json:"schemaVersion"`
	Decisions     []ReviewDecision `json:"decisions"`
}

// HumanReviewState projects the newest applicable decision without hiding
// older or stale history.
type HumanReviewState struct {
	Status   string           `json:"status,omitempty"`
	Decision *ReviewDecision  `json:"decision,omitempty"`
	History  []ReviewDecision `json:"history,omitempty"`
}

// reviewRecordStore reads and atomically writes the human-review history. The
// local repository file is the only store; a remote store would implement the
// same interface.
type reviewRecordStore interface {
	Read() (ReviewRecord, error)
	Write(ReviewRecord) error
}

// localReviewRecordStore keeps the history in artifacts/review.json, beside
// the generated execution evidence.
type localReviewRecordStore struct {
	files repoFiles
	root  string
}

func newLocalReviewRecordStore(files repoFiles, root string) reviewRecordStore {
	return localReviewRecordStore{files: files, root: root}
}

func (store localReviewRecordStore) path() string {
	return filepath.Join(store.root, filepath.FromSlash(defaultReviewRecordPath))
}

// Read returns the stored history, or an empty one when none exists. A
// malformed or newer record is an error and is never silently replaced.
func (store localReviewRecordStore) Read() (ReviewRecord, error) {
	record := ReviewRecord{SchemaVersion: reviewRecordSchemaVersion, Decisions: []ReviewDecision{}}
	path := store.path()
	content, err := store.files.readFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return record, nil
	}
	if err != nil {
		return ReviewRecord{}, fmt.Errorf("read %s: %w", filepath.ToSlash(path), err)
	}
	var stored ReviewRecord
	if err := json.Unmarshal(content, &stored); err != nil {
		return ReviewRecord{}, fmt.Errorf("invalid %s: %w", filepath.ToSlash(path), err)
	}
	if stored.SchemaVersion != reviewRecordSchemaVersion {
		return ReviewRecord{}, fmt.Errorf("unsupported review record schema version %d in %s; expected %d",
			stored.SchemaVersion, filepath.ToSlash(path), reviewRecordSchemaVersion)
	}
	for _, decision := range stored.Decisions {
		if decision.Via == viaPolicy {
			return ReviewRecord{}, fmt.Errorf("invalid %s: a review decision cannot be recorded with via policy",
				filepath.ToSlash(path))
		}
	}
	if stored.Decisions == nil {
		stored.Decisions = []ReviewDecision{}
	}
	return stored, nil
}

// Write replaces the stored history in one atomic rename.
func (store localReviewRecordStore) Write(record ReviewRecord) error {
	return writeReviewRecord(store.path(), record)
}

// RecordReviewRequest is an explicit optimistic-concurrency mutation.
type RecordReviewRequest struct {
	Root           string
	Review         ReviewRequest
	Reviewer       string
	Decision       string
	Note           string
	ExpectedDigest string
	Date           string
	Email          string
	Via            string
	// Agent marks a request made by an MCP tool call, which an agent can make;
	// an empty Via is one.
	Agent bool
}

// ReviewConflict reports the current digest after a stale action.
type ReviewConflict struct{ CurrentDigest string }

func (conflict *ReviewConflict) Error() string {
	return fmt.Sprintf("review snapshot is stale; current digest is %s", conflict.CurrentDigest)
}

// RecordReviewDecision appends a decision only when the reviewer saw the exact
// current snapshot of the same phase and scope. A plan-phase decision never
// approves a verification entry, and no decision changes a deterministic
// verdict.
//
// @implements req.reviewservice.958a10cbb96e
func RecordReviewDecision(request RecordReviewRequest) (ReviewSnapshotV1, error) {
	if err := validateReviewer(request.Reviewer); err != nil {
		return ReviewSnapshotV1{}, err
	}
	if request.Via == "" {
		// A review decision that names no surface is an MCP tool call, which an
		// agent can make; the review UI of the chat records ui.
		request.Via, request.Agent = viaUI, true
	}
	if !recordableOutsidePlan(request.Via) {
		return ReviewSnapshotV1{}, fmt.Errorf("unsupported review provenance %q; use %s", request.Via,
			strings.Join(provenanceNames(true), ", "))
	}
	if request.Decision != "approved" && request.Decision != "changes-requested" {
		return ReviewSnapshotV1{}, fmt.Errorf("unknown review decision %q", request.Decision)
	}
	release, err := lockProjectMutations(request.Root)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	defer release()
	current, err := ComposeReviewSnapshot(request.Root, request.Review)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	if request.ExpectedDigest == "" || request.ExpectedDigest != current.Digest {
		return current, &ReviewConflict{CurrentDigest: current.Digest}
	}
	files := request.Review.files
	if files == nil {
		files = diskFiles{}
	}
	store := newLocalReviewRecordStore(files, request.Root)
	record, err := store.Read()
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	date := request.Date
	if date == "" {
		date = time.Now().UTC().Format(time.RFC3339)
	}
	record.Decisions = append(record.Decisions, ReviewDecision{
		Phase: current.Phase, Scope: current.Scope, Selection: current.Selection,
		Reviewer: strings.TrimSpace(request.Reviewer), Email: strings.TrimSpace(request.Email), Date: date,
		Decision: request.Decision, Note: request.Note, Digest: current.Digest, Revision: current.Revision,
		Via: request.Via,
	})
	if err := store.Write(record); err != nil {
		return ReviewSnapshotV1{}, err
	}
	if err := recordChangeEvent(request.Root, current.Scope, EventV1{
		Kind: eventReviewRecorded, Actor: EventActor{
			Via: request.Via, Name: strings.TrimSpace(request.Reviewer),
		},
		Digest: current.Digest, Revision: current.Revision,
		Data: EventData{Phase: current.Phase, Outcome: request.Decision, Note: request.Note},
	}); err != nil {
		return ReviewSnapshotV1{}, err
	}
	return ComposeReviewSnapshot(request.Root, request.Review)
}

// validateReviewer accepts one non-empty line of at most 200 characters.
func validateReviewer(reviewer string) error {
	trimmed := strings.TrimSpace(reviewer)
	if trimmed == "" {
		return errors.New("reviewer is required")
	}
	if len([]rune(trimmed)) > 200 {
		return errors.New("reviewer must be at most 200 characters")
	}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return errors.New("reviewer must be one line")
	}
	return nil
}

// validateEmail accepts the one-line email of a person: no whitespace or
// control character, an @ with text on both sides, and at most 254
// characters. Stele records what a surface identified and does not verify it.
func validateEmail(email string) error {
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" || strings.Contains(domain, "@") || len(email) > 254 ||
		strings.ContainsFunc(email, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return errors.New("email must be one line of at most 254 characters, as name@host")
	}
	return nil
}

// humanReviewFor projects the newest decision for exactly one phase, scope,
// and selection. It is stale when the decision's digest no longer matches.
func humanReviewFor(
	record ReviewRecord,
	phase string,
	scope ReviewScope,
	selection ReviewSelection,
	digest string,
) HumanReviewState {
	state := HumanReviewState{Status: "not-reviewed", History: []ReviewDecision{}}
	for _, decision := range record.Decisions {
		if decision.Phase == phase && decision.Scope == scope && decision.Selection == selection {
			state.History = append(state.History, presentedReviewDecision(decision))
		}
	}
	if len(state.History) == 0 {
		return state
	}
	decision := state.History[len(state.History)-1]
	state.Decision = &decision
	state.Status = choose(decision.Digest == digest, decision.Decision, "stale")
	return state
}

// humanReviewForSelections returns the first selection's state that has a
// decision, so a narrow decision recorded with or without its path shows.
func humanReviewForSelections(
	record ReviewRecord,
	full ReviewSnapshotV1,
	selections []ReviewSelection,
) HumanReviewState {
	for _, selection := range selections {
		digest := reviewSnapshotDigest(focusReview(full, selection))
		if state := humanReviewFor(record, full.Phase, full.Scope, selection, digest); state.Decision != nil {
			return state
		}
	}
	return HumanReviewState{Status: "not-reviewed", History: []ReviewDecision{}}
}

// collectNestedHumanReview projects the decisions on each specification file,
// requirement, and scenario of an implementation review. It reads the review
// before any human review is projected into it, keyed by nestedReviewKey.
func collectNestedHumanReview(full ReviewSnapshotV1, record ReviewRecord) map[string]HumanReviewState {
	states := make(map[string]HumanReviewState)
	if full.Implementation == nil {
		return states
	}
	for _, specification := range full.Implementation.Specifications {
		path := specification.Path
		states[nestedReviewKey("specification", path, "")] = humanReviewForSelections(record, full,
			[]ReviewSelection{{Path: path}})
		for _, requirement := range specification.Requirements {
			states[nestedReviewKey("requirement", path, requirement.ID)] = humanReviewForSelections(record, full,
				[]ReviewSelection{{Path: path, RequirementID: requirement.ID}, {RequirementID: requirement.ID}})
			for _, scenario := range requirement.Scenarios {
				states[nestedReviewKey("scenario", path, scenario.ID)] = humanReviewForSelections(record, full,
					[]ReviewSelection{{Path: path, ScenarioID: scenario.ID}, {ScenarioID: scenario.ID}})
			}
		}
	}
	return states
}

func applyNestedHumanReview(full *ReviewSnapshotV1, states map[string]HumanReviewState) {
	if full.Implementation == nil {
		return
	}
	specifications := full.Implementation.Specifications
	for specification := range specifications {
		path := specifications[specification].Path
		specifications[specification].HumanReview = states[nestedReviewKey("specification", path, "")]
		requirements := specifications[specification].Requirements
		for requirement := range requirements {
			requirements[requirement].HumanReview = states[nestedReviewKey("requirement", path,
				requirements[requirement].ID)]
			scenarios := requirements[requirement].Scenarios
			for scenario := range scenarios {
				scenarios[scenario].HumanReview = states[nestedReviewKey("scenario", path, scenarios[scenario].ID)]
			}
		}
	}
}

func nestedReviewKey(kind, path, id string) string {
	return kind + "\x00" + path + "\x00" + id
}

// projectReportReview applies only a current or stale implementation-phase
// change-level decision and leaves deterministic verdicts untouched.
func projectReportReview(root string, scope verificationScope, report *Report) error {
	if scope.currentSpecs {
		return nil
	}
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "change", ID: scope.changeID},
	})
	if err != nil {
		return err
	}
	state := snapshot.HumanReview
	if state.Decision == nil {
		return nil
	}
	if revision := state.Decision.Revision; revision != "" {
		report.Stages.Review.ReviewedRevision = &revision
	}
	report.Stages.Review.Status = state.Status
	return nil
}
