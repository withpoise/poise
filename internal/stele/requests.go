package stele

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Agent requests are what a person asks a coding agent to do about a change.
// A request file holds only the ask; its state is folded from its events, so
// no file is ever rewritten. Exactly one agent claims a request, and no
// request operation approves or signs off anything.

const (
	requestSchemaVersion = 1
	requestNoteLimit     = 4000
)

// Request kinds.
const (
	requestFixAttention  = "fix-attention"
	requestImplement     = "implement"
	requestAddressReview = "address-review"
	requestPlan          = "plan"
)

// Request states.
const (
	requestOpen      = "open"
	requestClaimed   = "claimed"
	requestDone      = "done"
	requestDeclined  = "declined"
	requestBlocked   = "blocked"
	requestWithdrawn = "withdrawn"
	requestStale     = "stale"
)

var (
	requestKinds  = []string{requestAddressReview, requestFixAttention, requestImplement, requestPlan}
	requestStates = []string{
		requestBlocked, requestClaimed, requestDeclined, requestDone, requestOpen,
		requestStale, requestWithdrawn,
	}
	requestAnswerStates  = []string{requestBlocked, requestDeclined, requestDone}
	requestCommitPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	// agentDecisionVias are the provenances an agent records a decision with;
	// an MCP review decision records none.
	agentDecisionVias = []string{"agent-confirmed", "mcp-ui", ""}
)

// RequestTarget is what a request is about: an attention item, a
// requirement or scenario, a review to address, or the whole change.
type RequestTarget struct {
	Kind    string        `json:"kind"`
	ID      string        `json:"id,omitempty"`
	Code    string        `json:"code,omitempty"`
	Subject *ReviewTarget `json:"subject,omitempty"`
	Event   string        `json:"event,omitempty"`
}

// RequestV1 is one stored request.
type RequestV1 struct {
	SchemaVersion int           `json:"schemaVersion"`
	ID            string        `json:"id"`
	Change        string        `json:"change"`
	Kind          string        `json:"kind"`
	Phase         string        `json:"phase"`
	Target        RequestTarget `json:"target"`
	Note          string        `json:"note"`
	Digest        string        `json:"digest"`
	Requester     EventActor    `json:"requester"`
	CreatedAt     string        `json:"createdAt"`
}

// RequestAnswer is how the claimant answered a request.
type RequestAnswer struct {
	State    string     `json:"state"`
	Summary  string     `json:"summary"`
	Commits  []string   `json:"commits"`
	Evidence []string   `json:"evidence"`
	By       EventActor `json:"by"`
	At       string     `json:"at"`
}

// ListedRequest is a request with its derived state.
type ListedRequest struct {
	RequestV1
	State         string         `json:"state"`
	StaleReason   string         `json:"staleReason,omitempty"`
	DigestCurrent bool           `json:"digestCurrent"`
	Claimant      *EventActor    `json:"claimant,omitempty"`
	Answer        *RequestAnswer `json:"answer,omitempty"`
	// CanWithdraw is whether the viewer a host answers for may withdraw the
	// request; listings without a viewer leave it out.
	CanWithdraw *bool `json:"canWithdraw,omitempty"`
	archived    bool
	directory   string
}

// RequestList is what `stele requests --json` prints.
type RequestList struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Requests      []ListedRequest       `json:"requests"`
	Problems      []CoordinationProblem `json:"problems"`
}

// RequestRefusedError refuses a request operation; nothing was written.
type RequestRefusedError struct{ Reason string }

func (refused *RequestRefusedError) Error() string { return refused.Reason }

func refuseRequest(format string, arguments ...any) error {
	return &RequestRefusedError{Reason: fmt.Sprintf(format, arguments...)}
}

// RequestTargetError refuses a request whose target does not resolve.
type RequestTargetError struct{ Reason string }

func (unresolved *RequestTargetError) Error() string { return unresolved.Reason }

// RequestCreation is a person's request about a change, at the digest they
// saw.
type RequestCreation struct {
	Root      string
	Change    string
	Phase     string
	Kind      string
	Target    RequestTarget
	Note      string
	Digest    string
	Requester EventActor
}

// validRequestText accepts 1 to 4,000 characters of plain text without
// control characters other than line breaks and tabs.
func validRequestText(field, text string) error {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || len([]rune(trimmed)) > requestNoteLimit ||
		strings.ContainsFunc(trimmed, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return fmt.Errorf("the %s must be 1 to %d characters of plain text", field, requestNoteLimit)
	}
	return nil
}

// validateCreation checks a request before any file is read.
func validateCreation(creation RequestCreation) error {
	if !slices.Contains(requestKinds, creation.Kind) {
		return fmt.Errorf("unknown request kind %q; use %s", creation.Kind, strings.Join(requestKinds, ", "))
	}
	if !validReviewPhase(creation.Phase) {
		return fmt.Errorf("unknown phase %q; use plan or implementation", creation.Phase)
	}
	if err := validateReviewer(creation.Requester.Name); err != nil {
		return err
	}
	return validRequestText("note", creation.Note)
}

// CreateRequest stores a person's request about an active change, only at
// the digest they saw and only for a target that resolves, and records its
// creation.
//
// @implements req.agentrequests.6cfc4dc7843e
func CreateRequest(creation RequestCreation) (ListedRequest, error) {
	if err := validateCreation(creation); err != nil {
		return ListedRequest{}, err
	}
	release, err := lockProjectMutations(creation.Root)
	if err != nil {
		return ListedRequest{}, err
	}
	defer release()
	snapshot, err := ComposeReviewSnapshot(creation.Root, ReviewRequest{
		Phase: creation.Phase, Scope: ReviewScope{Kind: "change", ID: creation.Change},
	})
	if err != nil {
		return ListedRequest{}, err
	}
	if creation.Digest != snapshot.Digest {
		return ListedRequest{}, &ReviewConflict{CurrentDigest: snapshot.Digest}
	}
	request := RequestV1{
		Change: creation.Change, Kind: creation.Kind, Phase: creation.Phase, Target: creation.Target,
		Note: strings.TrimSpace(creation.Note), Digest: snapshot.Digest,
		Requester: EventActor{
			Via: creation.Requester.Via, Name: strings.TrimSpace(creation.Requester.Name),
			Login: creation.Requester.Login,
		},
	}
	events, _ := readEventFeed(creation.Root)
	if reason := unresolvedTarget(request, snapshot, events); reason != "" {
		return ListedRequest{}, &RequestTargetError{Reason: reason}
	}
	return storeRequest(creation.Root, request, snapshot.Revision)
}

// storeRequest writes a request and its creation event at one time. The
// caller holds the project mutation lock and has validated the request.
func storeRequest(root string, request RequestV1, revision string) (ListedRequest, error) {
	directory := filepath.Join(root, "openspec", "changes", request.Change)
	at := nextEventTime(root)
	request.SchemaVersion, request.CreatedAt = requestSchemaVersion, at.Format(eventTimeLayout)
	request.ID = coordinationID(at, request)
	if err := writeCoordinationFile(filepath.Join(directory, requestsDirectory, request.ID+".json"),
		request); err != nil {
		return ListedRequest{}, err
	}
	_, err := writeEvent(directory, EventV1{
		Kind: eventRequestCreated, Change: request.Change, Actor: request.Requester, Digest: request.Digest,
		Revision: revision, Data: EventData{Request: request.ID, RequestKind: request.Kind},
	}, at)
	return ListedRequest{RequestV1: request, State: requestOpen, DigestCurrent: true}, err
}

// unresolvedTarget says why a request's target does not resolve in the
// change's current snapshot of its phase and the project's events, or
// returns "" when it does.
func unresolvedTarget(request RequestV1, snapshot ReviewSnapshotV1, events []EventV1) string {
	target := request.Target
	switch {
	case request.Kind == requestFixAttention && target.Kind == "attention" && target.Subject != nil:
		if !slices.ContainsFunc(snapshot.Attention, func(item ReviewAttentionItem) bool {
			return item.Code == target.Code && item.Target == *target.Subject
		}) {
			return fmt.Sprintf("the %s attention item is not in the change's current %s review", target.Code,
				request.Phase)
		}
	case request.Kind == requestImplement && (target.Kind == "requirement" || target.Kind == "scenario"):
		if !snapshotDeclares(snapshot, target.ID) {
			return fmt.Sprintf("the change does not declare %s %s", target.Kind, target.ID)
		}
	case request.Kind == requestAddressReview && target.Kind == "review":
		return unaddressableReview(events, request.Change, target.Event)
	case (request.Kind == requestImplement || request.Kind == requestPlan) && target.Kind == "change":
		if request.Kind == requestPlan && snapshot.Status.PlanApproval == "approved" {
			return "the change's plan is already approved"
		}
	default:
		return fmt.Sprintf("a %s request cannot target %q", request.Kind, target.Kind)
	}
	return ""
}

// snapshotDeclares reports whether a change's snapshot lists a requirement
// or scenario.
func snapshotDeclares(snapshot ReviewSnapshotV1, id string) bool {
	if snapshot.Plan != nil {
		return slices.ContainsFunc(snapshot.Plan.Requirements, func(requirement ReviewPlanRequirement) bool {
			return requirement.ID == id
		}) || slices.ContainsFunc(snapshot.Plan.Scenarios, func(scenario ReviewPlanScenario) bool {
			return scenario.ID == id
		})
	}
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			if requirement.ID == id || slices.ContainsFunc(requirement.Scenarios, func(scenario ReviewScenario) bool {
				return scenario.ID == id
			}) {
				return true
			}
		}
	}
	return false
}

// unaddressableReview says why a review event cannot be addressed: it is
// not a changes-requested review of the change, or a newer review of its
// phase superseded it.
func unaddressableReview(events []EventV1, change, id string) string {
	index := slices.IndexFunc(events, func(event EventV1) bool { return event.ID == id })
	if index < 0 || events[index].Kind != eventReviewRecorded || events[index].Change != change ||
		events[index].Data.Outcome != "changes-requested" {
		return fmt.Sprintf("%q is not a changes-requested review of the change", id)
	}
	for _, later := range events[index+1:] {
		if later.Kind == eventReviewRecorded && later.Change == change && later.Data.Phase == events[index].Data.Phase {
			return "a newer review decision superseded the review"
		}
	}
	return ""
}

// foldRequests reads the requests of the project, or of one change, and
// folds each one's state from the events, without deriving staleness.
func foldRequests(root, change string) ([]ListedRequest, []EventV1, []CoordinationProblem) {
	events, problems := readEventFeed(root)
	requests := make([]ListedRequest, 0)
	for _, directory := range coordinationDirectories(root) {
		if change != "" && directory.change != change {
			continue
		}
		for _, path := range coordinationFiles(directory.path, requestsDirectory) {
			request, err := readRequestFile(path)
			if err != nil {
				problems = append(problems, coordinationProblem(root, path, "REQUEST_INVALID", err))
				continue
			}
			listed := ListedRequest{RequestV1: request, archived: directory.archived, directory: directory.path}
			problems = append(problems, foldRequest(root, &listed, events, path)...)
			requests = append(requests, listed)
		}
	}
	sort.SliceStable(requests, func(left, right int) bool { return requests[left].ID < requests[right].ID })
	return requests, events, problems
}

// readRequestFile reads and validates one request file.
func readRequestFile(path string) (RequestV1, error) {
	var request RequestV1
	content, err := os.ReadFile(path)
	if err == nil {
		err = decodeStrict(content, &request)
	}
	if err != nil {
		return RequestV1{}, fmt.Errorf("not a valid request: %w", err)
	}
	at, timeErr := time.Parse(eventTimeLayout, request.CreatedAt)
	id := request.ID
	request.ID = ""
	switch {
	case request.SchemaVersion != requestSchemaVersion || !slices.Contains(requestKinds, request.Kind) ||
		request.Change == "" || timeErr != nil:
		return RequestV1{}, errors.New("not a valid request: unsupported version or kind, or no change or time")
	case id != coordinationID(at, request) || filepath.Base(path) != id+".json":
		return RequestV1{}, errors.New("the request's ID does not match its content or file name")
	}
	request.ID = id
	return request, nil
}

// foldRequest derives a request's state, claimant, and answer from its
// events in feed order. A claim recorded after another claimant's is
// reported as lost.
//
// @implements req.agentrequests.9c9b60de33c1
func foldRequest(root string, request *ListedRequest, events []EventV1, path string) []CoordinationProblem {
	request.State = requestOpen
	problems := make([]CoordinationProblem, 0)
	for _, event := range events {
		if event.Data.Request != request.ID || event.Change != request.Change {
			continue
		}
		switch {
		case event.Kind == eventRequestClaimed && request.State == requestOpen:
			request.State, request.Claimant = requestClaimed, &event.Actor
		case event.Kind == eventRequestClaimed && request.State == requestClaimed &&
			event.Actor.Name != request.Claimant.Name:
			problems = append(problems, coordinationProblem(root, path, "REQUEST_CLAIM_LOST",
				fmt.Errorf("%s claimed request %s after %s; the earlier claim holds", event.Actor.Name, request.ID,
					request.Claimant.Name)))
		case event.Kind == eventRequestAnswered && request.State == requestClaimed &&
			event.Actor.Name == request.Claimant.Name:
			request.State = event.Data.State
			request.Answer = &RequestAnswer{
				State: event.Data.State, Summary: event.Data.Summary, Commits: event.Data.Commits,
				Evidence: event.Data.Evidence, By: event.Actor, At: event.At,
			}
		case event.Kind == eventRequestWithdrawn && (request.State == requestOpen || request.State == requestClaimed):
			request.State = requestWithdrawn
		}
	}
	return problems
}

// ListRequests lists the requests of the project, or of one change, with
// their states; an open request whose target no longer resolves, or whose
// change was archived, is stale.
//
// @implements req.agentrequests.9c9b60de33c1
func ListRequests(root, change string, states []string) RequestList {
	requests, events, problems := foldRequests(root, change)
	snapshots := make(map[string]*ReviewSnapshotV1)
	list := RequestList{SchemaVersion: 1, Requests: []ListedRequest{}, Problems: problems}
	for _, request := range requests {
		snapshot := requestSnapshot(root, request, snapshots)
		request.DigestCurrent = snapshot != nil && snapshot.Digest == request.Digest
		if request.State == requestOpen {
			request.StaleReason = requestStaleReason(request.RequestV1, request.archived, snapshot, events)
			request.State = choose(request.StaleReason == "", requestOpen, requestStale)
		}
		if len(states) == 0 || slices.Contains(states, request.State) {
			list.Requests = append(list.Requests, request)
		}
	}
	return list
}

// requestSnapshot is the current whole-change snapshot of a request's change
// and phase, composed once per list, or nil for an archived or broken
// change.
func requestSnapshot(root string, request ListedRequest, snapshots map[string]*ReviewSnapshotV1) *ReviewSnapshotV1 {
	if request.archived {
		return nil
	}
	key := request.Change + "\x00" + request.Phase
	if snapshot, seen := snapshots[key]; seen {
		return snapshot
	}
	var composed *ReviewSnapshotV1
	if snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: request.Phase, Scope: ReviewScope{Kind: "change", ID: request.Change},
	}); err == nil {
		composed = &snapshot
	}
	snapshots[key] = composed
	return composed
}

// requestStaleReason says why an open request is stale, or returns "".
func requestStaleReason(request RequestV1, archived bool, snapshot *ReviewSnapshotV1, events []EventV1) string {
	switch {
	case archived:
		return "the change was archived"
	case snapshot == nil:
		return "the change's review cannot be composed"
	default:
		return unresolvedTarget(request, *snapshot, events)
	}
}

// RequestAction is an agent's or a person's operation on one request.
type RequestAction struct {
	Root     string
	Request  string
	Actor    EventActor
	State    string
	Summary  string
	Commits  []string
	Evidence []string
}

// requestTransition validates and records one transition of a request
// under the project mutation lock, and returns the request as it is after.
func requestTransition(
	action RequestAction, check func(*ListedRequest) error, event func(ListedRequest) EventV1,
) (ListedRequest, error) {
	if err := validateReviewer(action.Actor.Name); err != nil {
		return ListedRequest{}, err
	}
	release, err := lockProjectMutations(action.Root)
	if err != nil {
		return ListedRequest{}, err
	}
	defer release()
	list := ListRequests(action.Root, "", nil)
	index := slices.IndexFunc(list.Requests, func(request ListedRequest) bool { return request.ID == action.Request })
	if index < 0 {
		return ListedRequest{}, refuseRequest("no request %q", action.Request)
	}
	request := list.Requests[index]
	if err := check(&request); err != nil {
		return ListedRequest{}, err
	}
	recorded := event(request)
	recorded.Change, recorded.Actor = request.Change, action.Actor
	recorded.Data.Request = request.ID
	if _, err := appendEvent(action.Root, request.directory, recorded); err != nil {
		return ListedRequest{}, err
	}
	after := ListRequests(action.Root, request.Change, nil)
	return after.Requests[slices.IndexFunc(after.Requests, func(listed ListedRequest) bool {
		return listed.ID == request.ID
	})], nil
}

// ClaimRequest claims an open request for one agent; exactly one claim of a
// request succeeds.
//
// @implements req.agentrequests.fe398d252be9
func ClaimRequest(action RequestAction) (ListedRequest, error) {
	return requestTransition(action, func(request *ListedRequest) error {
		switch request.State {
		case requestOpen:
			return nil
		case requestStale:
			return refuseRequest("request %s is stale: %s", request.ID, request.StaleReason)
		case requestClaimed:
			return refuseRequest("request %s is already claimed by %s", request.ID, request.Claimant.Name)
		default:
			return refuseRequest("request %s is %s", request.ID, request.State)
		}
	}, func(request ListedRequest) EventV1 {
		return EventV1{Kind: eventRequestClaimed, Digest: request.Digest}
	})
}

// AnswerRequest records the claimant's answer to a claimed request.
//
// @implements req.agentrequests.9f725f5aec04
func AnswerRequest(action RequestAction) (ListedRequest, error) {
	if !slices.Contains(requestAnswerStates, action.State) {
		return ListedRequest{}, fmt.Errorf("unknown answer state %q; use done, declined, or blocked", action.State)
	}
	if err := validRequestText("summary", action.Summary); err != nil {
		return ListedRequest{}, err
	}
	for _, commit := range action.Commits {
		if !requestCommitPattern.MatchString(commit) {
			return ListedRequest{}, fmt.Errorf("%q is not a full Git object name", commit)
		}
	}
	return requestTransition(action, func(request *ListedRequest) error {
		switch {
		case request.State != requestClaimed:
			return refuseRequest("request %s is %s, not claimed", request.ID, request.State)
		case request.Claimant.Name != action.Actor.Name:
			return refuseRequest("request %s is claimed by %s; only the claimant answers", request.ID,
				request.Claimant.Name)
		}
		return answerAllowed(action, request.RequestV1)
	}, func(request ListedRequest) EventV1 {
		return EventV1{Kind: eventRequestAnswered, Digest: request.Digest, Data: EventData{
			State: action.State, Summary: strings.TrimSpace(action.Summary), Commits: action.Commits,
			Evidence: action.Evidence,
		}}
	})
}

// answerAllowed checks an answer against the change: every evidence ID is
// an entry of its plan, and a plan request is done only when the plan
// awaits approval.
//
// @implements req.agentrequests.5bc1972cfc53
func answerAllowed(action RequestAction, request RequestV1) error {
	if len(action.Evidence) > 0 {
		snapshot, err := ComposeReviewSnapshot(action.Root, ReviewRequest{
			Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: request.Change},
		})
		if err != nil {
			return err
		}
		for _, id := range action.Evidence {
			if !slices.ContainsFunc(snapshot.Plan.Entries,
				func(entry ReviewPlanEntry) bool { return entry.EvidenceID == id }) {
				return refuseRequest("%s is not an evidence entry of the change's plan", id)
			}
		}
	}
	if request.Kind != requestPlan || action.State != requestDone {
		return nil
	}
	report, err := RunVerification(action.Root, request.Change, "proposal", "")
	if err != nil {
		return err
	}
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Severity == "error" && diagnostic.Code != "PLAN_UNAPPROVED" {
			return refuseRequest("the plan does not await approval yet: %s %s", diagnostic.Code, diagnostic.Message)
		}
	}
	return nil
}

// WithdrawRequest records that the requester withdrew an open, stale, or
// claimed request.
//
// @implements req.agentrequests.bdf673fbd51d
func WithdrawRequest(action RequestAction) (ListedRequest, error) {
	return requestTransition(action, func(request *ListedRequest) error {
		switch {
		case !requesterIs(request.Requester, action.Actor):
			return refuseRequest("only %s, who asked, withdraws request %s", request.Requester.Name, request.ID)
		case !withdrawableState(request.State):
			return refuseRequest("request %s is %s", request.ID, request.State)
		}
		return nil
	}, func(request ListedRequest) EventV1 {
		return EventV1{Kind: eventRequestWithdrawn, Digest: request.Digest}
	})
}

// requesterIs reports whether actor is the person who made a request: the
// same reviewer name, and for a remote request also the same login.
func requesterIs(requester, actor EventActor) bool {
	return requester.Name == strings.TrimSpace(actor.Name) &&
		(requester.Via != remoteReviewVia || requester.Login == actor.Login)
}

// withdrawableState reports whether a request in this state may still be
// withdrawn.
func withdrawableState(state string) bool {
	return state == requestOpen || state == requestStale || state == requestClaimed
}

// markWithdrawable sets canWithdraw on a request for the viewer, by the
// rule of withdrawal itself.
//
// @implements req.agentrequests.9d7e3ab6aaa8
func markWithdrawable(request *ListedRequest, viewer EventActor) {
	can := requesterIs(request.Requester, viewer) && withdrawableState(request.State)
	request.CanWithdraw = &can
}

// claimedRequestOf names a claimed request of a change, or returns "".
func claimedRequestOf(root, change string) string {
	requests, _, _ := foldRequests(root, change)
	for _, request := range requests {
		if request.State == requestClaimed && !request.archived {
			return request.ID
		}
	}
	return ""
}

// errClaimedRequest refuses an agent's decision while a request of the
// change is claimed.
func errClaimedRequest(request string) error {
	return fmt.Errorf("request %s of this change is claimed, so a human decides: in an interactive terminal "+
		"with `stele approve`, `stele ui approve`, or `stele archive`, or in the browser review with `stele open`",
		request)
}

// refuseWhileClaimed refuses a decision an agent records about a change
// while one of its requests is claimed.
//
// @implements req.agentrequests.5bc1972cfc53
func refuseWhileClaimed(root string, scope ReviewScope, via string) error {
	if scope.Kind != "change" || !slices.Contains(agentDecisionVias, via) {
		return nil
	}
	if request := claimedRequestOf(root, scope.ID); request != "" {
		return errClaimedRequest(request)
	}
	return nil
}
