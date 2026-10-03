package stele

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

// agentsConfig is the agents object of stele.config.json.
type agentsConfig struct {
	OnPlanApproved string `json:"onPlanApproved"`
}

// parseAgentsConfig reads the agents object: onPlanApproved is ask, the
// default, or start.
//
// @implements req.agentevents.cff08479c452
func parseAgentsConfig(raw json.RawMessage) (agentsConfig, error) {
	config := agentsConfig{OnPlanApproved: "ask"}
	if len(raw) == 0 {
		return config, nil
	}
	if err := decodeStrict(raw, &config); err != nil {
		return agentsConfig{}, fmt.Errorf("invalid agents in stele.config.json: %w", err)
	}
	if config.OnPlanApproved != "ask" && config.OnPlanApproved != "start" {
		return agentsConfig{}, fmt.Errorf("invalid agents.onPlanApproved in stele.config.json: %q must be "+
			"\"ask\" or \"start\"", config.OnPlanApproved)
	}
	return config, nil
}

// startIntent resolves whether an approval asks an agent to start
// implementing: the approval's own choice, or else the project default.
func startIntent(root string, requested *bool) StartIntent {
	if requested != nil {
		return StartIntent{Value: *requested, Source: "decision"}
	}
	config, _ := readConfig(root) // The command that approves already validated the configuration.
	agents, _ := parseAgentsConfig(config.Agents)
	return StartIntent{Value: agents.OnPlanApproved == "start", Source: "project-default"}
}

// changeEventDirectory is where the events of an active change are stored.
func changeEventDirectory(root, change string) string {
	return filepath.Join(root, "openspec", "changes", change)
}

// recordPlanEvents writes the plan.approved and plan.rejected events of the
// decisions one approval recorded. When the approval asks an agent to start
// it also opens one implement request and returns its ID. The caller holds
// the mutation lock.
//
// @implements req.agentevents.a1f2e9204986
// @implements req.agentrequests.bd97175598f3
func recordPlanEvents(
	request PlanApprovalRequest, current ReviewSnapshotV1, result PlanApprovalResult,
) (string, error) {
	change := current.Scope.ID
	directory := changeEventDirectory(request.Root, change)
	intent := startIntent(request.Root, request.StartImplementation)
	var starter *EventActor
	for _, decision := range result.Decisions {
		decided := map[string][]string{}
		for _, entry := range decision.Entries {
			decided[entry.Outcome] = append(decided[entry.Outcome], entry.ID)
		}
		actor := EventActor{Via: decision.Via, Name: decision.Reviewer, Login: decision.Login}
		base := EventV1{Change: change, Actor: actor, Digest: decision.ReviewDigest, Revision: decision.Revision}
		events := make([]EventV1, 0, 2)
		if approved := decided[outcomeApproved]; len(approved) > 0 {
			event := base
			event.Kind, event.Data = eventPlanApproved, EventData{
				Decision: decision.ID, Approved: approved, Rejected: decided[outcomeRejected],
				Skipped: decided[outcomeSkipped], StartImplementation: &intent,
			}
			events = append(events, event)
			if intent.Value {
				starter = &actor
			}
		}
		if rejected := decided[outcomeRejected]; len(rejected) > 0 {
			event := base
			event.Kind, event.Data = eventPlanRejected, EventData{
				Decision: decision.ID, Rejected: rejected,
				Note: decision.Note,
			}
			events = append(events, event)
		}
		for _, event := range events {
			if _, err := appendEvent(request.Root, directory, event); err != nil {
				return "", err
			}
		}
	}
	if starter == nil {
		return "", nil
	}
	// The decision was just composed from the same change; its plan review composes.
	snapshot, _ := ComposeReviewSnapshot(request.Root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: change},
	})
	opened, err := storeRequest(request.Root, RequestV1{
		Change: change, Kind: requestImplement, Phase: reviewPhasePlan, Target: RequestTarget{Kind: "change"},
		Note: "Start implementation after plan approval", Digest: snapshot.Digest, Requester: *starter,
	}, snapshot.Revision)
	return opened.ID, err
}

// recordChangeEvent writes one event of a change decision. Decisions about
// the current specifications write none. The caller holds the mutation lock.
//
// @implements req.agentevents.a1f2e9204986
func recordChangeEvent(root string, scope ReviewScope, event EventV1) error {
	if scope.Kind != "change" {
		return nil
	}
	event.Change = scope.ID
	if event.Actor.Via == "" {
		event.Actor.Via = "mcp-ui"
	}
	_, err := appendEvent(root, changeEventDirectory(root, scope.ID), event)
	return err
}
