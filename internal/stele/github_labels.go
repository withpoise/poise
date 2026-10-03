package stele

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Managed labels; publishing never adds, removes, or changes any other.
const (
	labelPlanApproved        = "stele:plan-approved"
	labelStartImplementation = "stele:start-implementation"
	labelChangesRequested    = "stele:changes-requested"
	labelArchived            = "stele:archived"
)

var managedGitHubLabels = []string{labelArchived, labelChangesRequested, labelPlanApproved, labelStartImplementation}

// GitHubLabels are the managed labels publishing derived, and what it added
// and removed to make the pull request carry exactly those.
type GitHubLabels struct {
	Derived []string `json:"derived"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
}

// GitHubDispatch is one repository_dispatch of a new event.
type GitHubDispatch struct {
	EventType string         `json:"eventType"`
	Event     string         `json:"event"`
	Change    string         `json:"change"`
	Payload   map[string]any `json:"payload"`
}

// touchedChanges lists the changes whose files differ from the merge base
// of a reference, active or archived at the head.
func touchedChanges(root, reference string) ([]GitHubChangeState, error) {
	_, changed, reason := changedSince(root, reference)
	if reason != "" {
		return nil, fmt.Errorf("the pull request's changes cannot be listed: %s %s", reference, reason)
	}
	seen := make(map[string]bool)
	states := make([]GitHubChangeState, 0)
	for path := range changed {
		parts := strings.Split(path, "/")
		if len(parts) < 4 || parts[0] != "openspec" || parts[1] != "changes" {
			continue
		}
		state := GitHubChangeState{Change: parts[2]}
		if parts[2] == "archive" {
			match := archivedChangePattern.FindStringSubmatch(parts[3])
			if match == nil || len(parts) < 5 {
				continue
			}
			state = GitHubChangeState{Change: match[2], Archived: true}
		} else if info, err := os.Stat(filepath.Join(root, "openspec", "changes", parts[2])); err != nil ||
			!info.IsDir() {
			continue
		}
		if key := fmt.Sprint(state.Archived, state.Change); !seen[key] {
			seen[key] = true
			states = append(states, state)
		}
	}
	sort.Slice(states, func(left, right int) bool { return states[left].Change < states[right].Change })
	return states, nil
}

// deriveGitHubLabels derives the managed labels of a pull request from the
// approval state and the events of the changes it touches: plan-approved
// when every touched active change's plan is approved, start-implementation
// when one of them also has a current approval with the start intent and
// no implementation review after it, changes-requested when the newest
// implementation review of one of them requests changes, and archived when
// every touched change is archived.
//
// @implements req.githubintegration.63f3e6b7a94b
// @implements req.githubintegration.a312582cf8a9
func deriveGitHubLabels(root, reference string) ([]GitHubChangeState, []string, error) {
	states, err := touchedChanges(root, reference)
	if err != nil {
		return nil, nil, err
	}
	active, approved, archived := 0, 0, 0
	labels := make([]string, 0)
	for index := range states {
		state := &states[index]
		if state.Archived {
			archived++
			continue
		}
		active++
		snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
			Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: state.Change},
		})
		state.PlanApproved = err == nil && snapshot.Status.PlanApproval == "approved"
		feed, _ := ListEvents(root, EventQuery{Change: state.Change}) // An empty cursor is always valid.
		for _, event := range feed.Events {
			switch {
			case event.Kind == eventPlanApproved:
				intent := event.Data.StartImplementation
				state.StartImplementation = intent != nil && intent.Value && *event.ApprovalCurrent
			case event.Kind == eventReviewRecorded && event.Data.Phase == reviewPhaseImplementation:
				state.StartImplementation = false
				state.ChangesRequested = event.Data.Outcome == "changes-requested"
			}
		}
		approved += map[bool]int{true: 1}[state.PlanApproved]
	}
	starting := slices.ContainsFunc(states, func(state GitHubChangeState) bool { return state.StartImplementation })
	if active > 0 && approved == active {
		labels = append(labels, labelPlanApproved)
		if starting {
			labels = append(labels, labelStartImplementation)
		}
	}
	if slices.ContainsFunc(states, func(state GitHubChangeState) bool { return state.ChangesRequested }) {
		labels = append(labels, labelChangesRequested)
	}
	if len(states) > 0 && archived == len(states) {
		labels = append(labels, labelArchived)
	}
	sort.Strings(labels)
	return states, labels, nil
}

// reconcileLabels makes the pull request carry exactly the derived managed
// labels, creating a missing label definition, and leaves every other label
// alone.
//
// @implements req.githubintegration.63f3e6b7a94b
func (client *githubClient) reconcileLabels(number int, labels *GitHubLabels) error {
	var present []struct {
		Name string `json:"name"`
	}
	issue := fmt.Sprintf("/repos/%s/issues/%d/labels", client.repository, number)
	if _, err := client.call("GET", issue+"?per_page=100", nil, &present); err != nil {
		return err
	}
	names := make([]string, 0, len(present))
	for _, label := range present {
		names = append(names, label.Name)
	}
	for _, label := range labels.Derived {
		if !slices.Contains(names, label) {
			labels.Add = append(labels.Add, label)
		}
	}
	for _, label := range managedGitHubLabels {
		if slices.Contains(names, label) && !slices.Contains(labels.Derived, label) {
			labels.Remove = append(labels.Remove, label)
		}
	}
	for _, label := range labels.Add {
		if err := client.ensureLabelDefinition(label); err != nil {
			return err
		}
	}
	if len(labels.Add) > 0 {
		if _, err := client.call("POST", issue, map[string][]string{"labels": labels.Add}, nil); err != nil {
			return err
		}
	}
	for _, label := range labels.Remove {
		if _, err := client.call("DELETE", issue+"/"+url.PathEscape(label), nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// ensureLabelDefinition creates a managed label's definition, with
// placeholder color and description pending design, when the repository has
// none.
func (client *githubClient) ensureLabelDefinition(label string) error {
	_, err := client.call("GET", "/repos/"+client.repository+"/labels/"+url.PathEscape(label), nil, nil)
	if !githubNotFound(err) {
		return err
	}
	_, err = client.call("POST", "/repos/"+client.repository+"/labels", map[string]string{
		"name": label, "color": "ededed", "description": "Managed by Stele (pending design)",
	}, nil)
	return err
}

// planDispatches lists one dispatch per valid event file the pushed commits
// added, in feed order.
//
// @implements req.githubintegration.ecfb8d3b7a67
func planDispatches(root string, payload githubEventPayload, publication GitHubPublication) []GitHubDispatch {
	dispatches := make([]GitHubDispatch, 0)
	if payload.Before == "" || strings.Trim(payload.Before, "0") == "" {
		return dispatches
	}
	added, ok := reviewGitBytes(root, "diff", "--name-only", "-z", "--no-renames", "--diff-filter=A",
		payload.Before, publication.HeadSHA, "--", "openspec/changes")
	if !ok {
		return dispatches
	}
	events := make([]EventV1, 0)
	for path := range bytes.SplitSeq(bytes.TrimRight(added, "\x00"), []byte{0}) {
		name := string(path)
		if filepath.Base(filepath.Dir(name)) != eventsDirectory {
			continue
		}
		if event, err := readEventFile(filepath.Join(root, filepath.FromSlash(name))); err == nil {
			events = append(events, event)
		}
	}
	sort.Slice(events, func(left, right int) bool { return events[left].ID < events[right].ID })
	for _, event := range events {
		payload := map[string]any{"change": event.Change, "event": event.ID, "kind": event.Kind}
		if intent := event.Data.StartImplementation; intent != nil {
			payload["startImplementation"] = intent.Value
		}
		if publication.PullRequest != nil {
			payload["pullRequest"] = publication.PullRequest.Number
		}
		dispatches = append(dispatches, GitHubDispatch{
			EventType: "stele." + event.Kind, Event: event.ID, Change: event.Change, Payload: payload,
		})
	}
	return dispatches
}

// dispatch sends one repository_dispatch.
//
// @implements req.githubintegration.ecfb8d3b7a67
func (client *githubClient) dispatch(dispatch GitHubDispatch) error {
	_, err := client.call("POST", "/repos/"+client.repository+"/dispatches", map[string]any{
		"event_type": dispatch.EventType, "client_payload": dispatch.Payload,
	}, nil)
	return err
}
