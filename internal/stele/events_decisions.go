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
func startIntent(root string, requested *bool) bool {
	if requested != nil {
		return *requested
	}
	config, _ := readConfig(root) // The command that approves already validated the configuration.
	agents, _ := parseAgentsConfig(config.Agents)
	return agents.OnPlanApproved == "start"
}

// changeEventDirectory is where the events of an active change are stored.
func changeEventDirectory(root, change string) string {
	return filepath.Join(root, "openspec", "changes", change)
}

// recordPlanEvents writes the plan.approved and plan.rejected events of the
// decisions one approval recorded, and returns the start intent the
// plan.approved events recorded: false when the approval approved nothing.
// The caller holds the mutation lock.
//
// @implements req.agentevents.a1f2e9204986
// @implements req.agentevents.cff08479c452
func recordPlanEvents(request PlanApprovalRequest, current ReviewSnapshotV1, result PlanApprovalResult) (bool, error) {
	change := current.Scope.ID
	directory := changeEventDirectory(request.Root, change)
	intent := startIntent(request.Root, request.StartImplementation)
	started := false
	for _, decision := range result.Decisions {
		decided := map[string][]string{}
		for _, entry := range decision.Entries {
			decided[entry.Outcome] = append(decided[entry.Outcome], entry.ID)
		}
		base := EventV1{
			Change: change, Actor: EventActor{Via: decision.Via, Name: decision.Reviewer, Login: decision.Login},
			Digest: decision.ReviewDigest, Revision: decision.Revision,
		}
		events := make([]EventV1, 0, 2)
		if approved := decided[outcomeApproved]; len(approved) > 0 {
			event := base
			event.Kind, event.Data = eventPlanApproved, EventData{
				Decision: decision.ID, Approved: approved, Rejected: decided[outcomeRejected],
				Skipped: decided[outcomeSkipped], StartImplementation: &intent,
			}
			events = append(events, event)
			started = started || intent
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
				return false, err
			}
		}
	}
	return started, nil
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
