package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// errHumanApprovalRequired refuses an approval path that the human-only policy
// closes. It addresses the human and names no command for an agent.
var errHumanApprovalRequired = errors.New(
	"this project requires a human to approve (\"approval\": {\"agents\": false} in stele.config.json): " +
		"a human approves in an interactive terminal with `stele approve` or `stele ui approve`, " +
		"or in the browser review with `stele open`",
)

// approvalPolicy is the approval object of stele.config.json.
type approvalPolicy struct {
	Agents *bool `json:"agents"`
}

// humanOnly reports whether the project refuses approvals that agents record.
func (policy approvalPolicy) humanOnly() bool {
	return policy.Agents != nil && !*policy.Agents
}

// parseApprovalPolicy reads the approval object: only a boolean agents field.
//
// @implements req.planapproval.acc9b136f091
func parseApprovalPolicy(raw json.RawMessage) (approvalPolicy, error) {
	var policy approvalPolicy
	if len(raw) == 0 {
		return policy, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		return approvalPolicy{}, fmt.Errorf("invalid approval in stele.config.json: %w", err)
	}
	if policy.Agents == nil {
		return approvalPolicy{}, errors.New("invalid approval in stele.config.json: agents must be true or false")
	}
	return policy, nil
}

// projectApprovalPolicy reads the policy through the repository files. A
// missing or unreadable configuration is the default policy; commands reject
// an invalid one when they read the configuration.
func projectApprovalPolicy(files repoFiles, root string) approvalPolicy {
	config, err := readConfigFrom(files, root)
	if err != nil {
		return approvalPolicy{}
	}
	policy, _ := parseApprovalPolicy(config.Approval)
	return policy
}

// humanOnlyRefusal says why only a human in an interactive terminal may
// decide in a command, or returns nil: a claimed request of the change, or
// the project's human-only policy.
//
// @implements req.planapproval.acc9b136f091
// @implements req.agentrequests.5bc1972cfc53
func humanOnlyRefusal(parsed options) error {
	if parsed.changeID != "" {
		if request := claimedRequestOf(parsed.root, parsed.changeID); request != "" {
			return errClaimedRequest(request)
		}
	}
	if parsed.approvalPolicy.humanOnly() {
		return errHumanApprovalRequired
	}
	return nil
}

// refuseAgentApprovals marks the approvals of a change's plan that the
// human-only policy does not accept: those recorded with `via:
// agent-confirmed`.
//
// @implements req.planapproval.acc9b136f091
func refuseAgentApprovals(evidence map[string][]EvidenceEntry) {
	for _, entries := range evidence {
		for index := range entries {
			if entries[index].Approval != nil && entries[index].Approval.Via == "agent-confirmed" {
				entries[index].approvalRefused = true
			}
		}
	}
}
