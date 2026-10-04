package stele

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Agent events are an append-only feed of what happened in a project: plan
// and review decisions, UI approvals, archives, and request transitions.
// Core's decision services write them while they hold the project mutation
// lock; agents, the browser, MCP clients, and CI read them. Events are
// notifications: the decision records stay the authority, and no verdict,
// approval, or digest reads them.

const (
	eventSchemaVersion = 1
	eventsDirectory    = "events"
	requestsDirectory  = "requests"
	eventTimeLayout    = "2006-01-02T15:04:05.000Z"
	eventIDTimeLayout  = "20060102T150405.000Z"
)

// Event kinds.
const (
	eventPlanApproved     = "plan.approved"
	eventPlanRejected     = "plan.rejected"
	eventReviewRecorded   = "review.recorded"
	eventUIApproved       = "ui.approved"
	eventChangeArchived   = "change.archived"
	eventRequestCreated   = "request.created"
	eventRequestClaimed   = "request.claimed"
	eventRequestAnswered  = "request.answered"
	eventRequestWithdrawn = "request.withdrawn"
)

// eventKinds is the closed vocabulary of event kinds.
var eventKinds = []string{
	eventChangeArchived, eventPlanApproved, eventPlanRejected, eventRequestAnswered, eventRequestClaimed,
	eventRequestCreated, eventRequestWithdrawn, eventReviewRecorded, eventUIApproved,
}

// coordinationIDPattern is the form of an event or request ID: its time and
// the start of its content digest.
var coordinationIDPattern = regexp.MustCompile(`^\d{8}T\d{6}\.\d{3}Z-[0-9a-f]{12}$`)

// EventActor is who recorded a decision, and how.
type EventActor struct {
	Via   string `json:"via"`
	Name  string `json:"name"`
	Login string `json:"login,omitempty"`
}

// StartIntent is whether an approval asks an agent to start implementing,
// and whether the approval or the project default said so.
type StartIntent struct {
	Value  bool   `json:"value"`
	Source string `json:"source"`
}

// EventData holds the fields of an event's kind.
type EventData struct {
	Decision            string       `json:"decision,omitempty"`
	Approved            []string     `json:"approved,omitempty"`
	Rejected            []string     `json:"rejected,omitempty"`
	Skipped             []string     `json:"skipped,omitempty"`
	StartImplementation *StartIntent `json:"startImplementation,omitempty"`
	Phase               string       `json:"phase,omitempty"`
	Outcome             string       `json:"outcome,omitempty"`
	Note                string       `json:"note,omitempty"`
	Scopes              []string     `json:"scopes,omitempty"`
	ArchiveDir          string       `json:"archiveDir,omitempty"`
	Request             string       `json:"request,omitempty"`
	RequestKind         string       `json:"requestKind,omitempty"`
	State               string       `json:"state,omitempty"`
	Summary             string       `json:"summary,omitempty"`
	Commits             []string     `json:"commits,omitempty"`
	Evidence            []string     `json:"evidence,omitempty"`
}

// EventV1 is one stored event.
type EventV1 struct {
	SchemaVersion int        `json:"schemaVersion"`
	ID            string     `json:"id"`
	At            string     `json:"at"`
	Kind          string     `json:"kind"`
	Change        string     `json:"change"`
	Actor         EventActor `json:"actor"`
	Digest        string     `json:"digest"`
	Revision      string     `json:"revision,omitempty"`
	Data          EventData  `json:"data"`
}

// ListedEvent is an event as the feed lists it, with what is derived when
// it is listed.
type ListedEvent struct {
	EventV1
	ApprovalCurrent *bool `json:"approvalCurrent,omitempty"`
}

// CoordinationProblem is an event or request file the feed left out.
type CoordinationProblem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Path    string `json:"path"`
}

// EventFeed is what `stele events --json` prints.
type EventFeed struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Events        []ListedEvent         `json:"events"`
	Cursor        string                `json:"cursor"`
	TimedOut      bool                  `json:"timedOut"`
	Problems      []CoordinationProblem `json:"problems"`
}

// EventQuery filters the feed.
type EventQuery struct {
	Since  string
	Change string
	Kinds  []string
	// Limit, when positive, keeps only the newest Limit of the selected
	// events.
	Limit int
}

// eventClock is the time of a new event; tests replace it.
var eventClock = time.Now

// writeCoordinationFile writes an event or request file; tests replace it.
var writeCoordinationFile = writeJSON

// coordinationDirectory is one change directory that may hold events and
// requests: active or archived, with the change it belongs to.
type coordinationDirectory struct {
	path     string
	change   string
	archived bool
}

// coordinationDirectories lists the active changes, then the archived ones,
// each in name order.
func coordinationDirectories(root string) []coordinationDirectory {
	changes := filepath.Join(root, "openspec", "changes")
	directories := make([]coordinationDirectory, 0)
	entries, _ := os.ReadDir(changes) // A project without changes has no events.
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "archive" && !strings.HasPrefix(entry.Name(), ".") {
			directories = append(directories, coordinationDirectory{
				path: filepath.Join(changes, entry.Name()), change: entry.Name(),
			})
		}
	}
	archived, _ := os.ReadDir(filepath.Join(changes, "archive")) // A project may have no archive.
	for _, entry := range archived {
		if match := archivedChangePattern.FindStringSubmatch(entry.Name()); match != nil && entry.IsDir() {
			directories = append(directories, coordinationDirectory{
				path: filepath.Join(changes, "archive", entry.Name()), change: match[2], archived: true,
			})
		}
	}
	return directories
}

// isCoordinationPath reports whether a slash path is a file below the
// advisory, events, or requests directory of an active or archived change.
// Such files are never reviewed inputs.
//
// @implements req.advisoryreview.7c019f15b49a Keep advisory files out of what is reviewed
// @implements req.agentevents.0a0f3e2936ba
func isCoordinationPath(file string) bool {
	folder := coordinationFolder(file)
	return folder == advisoryDirectory || folder == eventsDirectory || folder == requestsDirectory
}

// isEventOrRequestPath reports whether a slash path is a file below the
// events or requests directory of an active or archived change, the files
// that also never make the repository count as having uncommitted changes.
func isEventOrRequestPath(file string) bool {
	folder := coordinationFolder(file)
	return folder == eventsDirectory || folder == requestsDirectory
}

// coordinationFolder is the directory directly below the change that holds
// a slash path, or "" when the path is not below an active or archived
// change directory.
func coordinationFolder(file string) string {
	parts := strings.Split(file, "/")
	if len(parts) < 5 || parts[0] != "openspec" || parts[1] != "changes" {
		return ""
	}
	if parts[2] == "archive" {
		if len(parts) < 6 {
			return ""
		}
		return parts[4]
	}
	return parts[3]
}

// coordinationID is the ID of an event or request: its time and the first
// twelve hexadecimal characters of the digest of its content without the ID.
func coordinationID(at time.Time, content any) string {
	// Events and requests are strings, numbers, and slices; marshaling cannot fail.
	encoded, _ := json.Marshal(content)
	sum := sha256.Sum256(encoded)
	return at.UTC().Format(eventIDTimeLayout) + "-" + hex.EncodeToString(sum[:])[:12]
}

// nextEventTime is the time of a new event: now, or one millisecond after
// the newest stored event, so one machine's events keep their order.
func nextEventTime(root string) time.Time {
	at := eventClock().UTC().Truncate(time.Millisecond)
	events, _ := readEventFeed(root)
	if len(events) > 0 {
		// A stored event's time was validated when it was read.
		newest, _ := time.Parse(eventTimeLayout, events[len(events)-1].At)
		if !at.After(newest) {
			at = newest.Add(time.Millisecond)
		}
	}
	return at
}

// appendEvent writes one event below a change directory at the next event
// time. The caller holds the project mutation lock.
//
// @implements req.agentevents.836619a5bf59
func appendEvent(root, directory string, event EventV1) (EventV1, error) {
	return writeEvent(directory, event, nextEventTime(root))
}

// writeEvent stamps an event with its time and ID and writes it, never over
// an existing file.
func writeEvent(directory string, event EventV1, at time.Time) (EventV1, error) {
	event.SchemaVersion, event.ID = eventSchemaVersion, ""
	event.At = at.Format(eventTimeLayout)
	event.ID = coordinationID(at, event)
	return event, writeCoordinationFile(filepath.Join(directory, eventsDirectory, event.ID+".json"), event)
}

// readEventFeed reads every event of the project in feed order and reports
// the files that are not valid events.
func readEventFeed(root string) ([]EventV1, []CoordinationProblem) {
	events := make([]EventV1, 0)
	problems := make([]CoordinationProblem, 0)
	for _, directory := range coordinationDirectories(root) {
		for _, path := range coordinationFiles(directory.path, eventsDirectory) {
			event, err := readEventFile(path)
			if err != nil {
				problems = append(problems, coordinationProblem(root, path, "EVENT_INVALID", err))
				continue
			}
			events = append(events, event)
		}
	}
	sort.SliceStable(events, func(left, right int) bool { return events[left].ID < events[right].ID })
	return events, problems
}

// coordinationFiles lists the JSON files of a change's events or requests
// directory.
func coordinationFiles(directory, folder string) []string {
	matches, _ := filepath.Glob(filepath.Join(directory, folder, "*.json")) // The pattern is well formed.
	return matches
}

func coordinationProblem(root, path, code string, err error) CoordinationProblem {
	relative, _ := filepath.Rel(root, path)
	return CoordinationProblem{Code: code, Message: err.Error(), Path: filepath.ToSlash(relative)}
}

// readEventFile reads and validates one event file: a known kind and
// version, a change, and an ID that matches both its content and the file
// name.
func readEventFile(path string) (EventV1, error) {
	var event EventV1
	content, err := os.ReadFile(path)
	if err == nil {
		err = decodeStrict(content, &event)
	}
	if err != nil {
		return EventV1{}, fmt.Errorf("not a valid event: %w", err)
	}
	at, timeErr := time.Parse(eventTimeLayout, event.At)
	switch {
	case event.SchemaVersion != eventSchemaVersion:
		return EventV1{}, fmt.Errorf("unsupported event schema version %d", event.SchemaVersion)
	case !slices.Contains(eventKinds, event.Kind):
		return EventV1{}, fmt.Errorf("unknown event kind %q", event.Kind)
	case event.Change == "" || timeErr != nil:
		return EventV1{}, errors.New("an event needs a change and a time")
	case event.ID != coordinationIDOf(event, at) || filepath.Base(path) != event.ID+".json":
		return EventV1{}, errors.New("the event's ID does not match its content or file name")
	}
	return event, nil
}

// coordinationIDOf recomputes a stored event's ID.
func coordinationIDOf(event EventV1, at time.Time) string {
	event.ID = ""
	return coordinationID(at, event)
}

var errEventCursor = errors.New("--since must be an event ID such as 20261003T104512.123Z-3f2a9c1b7d4e")

// ListEvents lists the valid events of the project after the query's cursor,
// of its change and kinds, in feed order, with the derived currency of each
// plan approval. A limit keeps only the newest events, before currency is
// derived.
//
// @implements req.agentevents.77d8dc370191
// @implements req.agentevents.75661f4d564d
func ListEvents(root string, query EventQuery) (EventFeed, error) {
	if query.Since != "" && !coordinationIDPattern.MatchString(query.Since) {
		return EventFeed{}, errEventCursor
	}
	events, problems := readEventFeed(root)
	feed := EventFeed{SchemaVersion: 1, Events: []ListedEvent{}, Cursor: query.Since, Problems: problems}
	for _, event := range events {
		if event.ID <= query.Since || (query.Change != "" && event.Change != query.Change) ||
			(len(query.Kinds) > 0 && !slices.Contains(query.Kinds, event.Kind)) {
			continue
		}
		feed.Events = append(feed.Events, ListedEvent{EventV1: presentedEvent(event)})
		feed.Cursor = event.ID
	}
	if query.Limit > 0 && len(feed.Events) > query.Limit {
		feed.Events = slices.Clone(feed.Events[len(feed.Events)-query.Limit:])
	}
	deriveApprovalCurrency(root, feed.Events)
	return feed, nil
}

// presentedEvent is a stored event as it is shown. The actor of a decision
// event reads an earlier provenance as ui and shows no Tailscale login; the
// stored file is not changed. The actor of a request event describes where
// the request came from and is shown as stored.
//
// @implements req.revieweridentity.bfc7f72e8708
func presentedEvent(event EventV1) EventV1 {
	if slices.Contains(decisionEventKinds, event.Kind) {
		event.Actor.Via, event.Actor.Login = presentedProvenance(event.Actor.Via), ""
	}
	return event
}

// decisionEventKinds are the events a decision writes.
var decisionEventKinds = []string{
	eventPlanApproved, eventPlanRejected, eventReviewRecorded, eventUIApproved, eventChangeArchived,
}

// deriveApprovalCurrency sets approvalCurrent on each plan approval: true
// while every entry it approved still carries an approval that names its
// decision and is not stale.
//
// @implements req.agentevents.2e909f6f42d8
func deriveApprovalCurrency(root string, events []ListedEvent) {
	plans := make(map[string]*ReviewPlan)
	for index := range events {
		event := &events[index]
		if event.Kind != eventPlanApproved {
			continue
		}
		plan, seen := plans[event.Change]
		if !seen {
			snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
				Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: event.Change},
			})
			if err == nil {
				plan = snapshot.Plan
			}
			plans[event.Change] = plan
		}
		current := plan != nil && approvedEntriesCurrent(plan, event.Data)
		event.ApprovalCurrent = &current
	}
}

// approvedEntriesCurrent reports whether every entry a plan approval
// approved is still approved by its decision.
func approvedEntriesCurrent(plan *ReviewPlan, data EventData) bool {
	for _, id := range data.Approved {
		index := slices.IndexFunc(plan.Entries, func(entry ReviewPlanEntry) bool { return entry.EvidenceID == id })
		if index < 0 || plan.Entries[index].Approval != "approved" || plan.Entries[index].ApprovalRecord == nil ||
			plan.Entries[index].ApprovalRecord.Decision != data.Decision {
			return false
		}
	}
	return true
}

// eventPollInterval is how often a wait reads the feed; tests shorten it.
var eventPollInterval = 500 * time.Millisecond

// WaitForEvents waits until the feed holds an event of the query after its
// cursor, or after the newest stored event without one, and lists the new
// events; when the timeout passes first it lists none and says it timed
// out.
//
// @implements req.agentevents.c34fef6575b7
func WaitForEvents(ctx context.Context, root string, query EventQuery, timeout time.Duration) (EventFeed, error) {
	if query.Since == "" {
		if events, _ := readEventFeed(root); len(events) > 0 {
			query.Since = events[len(events)-1].ID
		}
	}
	deadline := time.Now().Add(timeout)
	for {
		feed, err := ListEvents(root, query)
		if err != nil || len(feed.Events) > 0 {
			return feed, err
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			feed.TimedOut = true
			return feed, nil
		}
		select {
		case <-ctx.Done():
			return feed, ctx.Err()
		case <-time.After(min(remaining, eventPollInterval)):
		}
	}
}
