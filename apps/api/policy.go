package main

import (
	"encoding/json"
	"maps"

	"agentos.local/api/internal/db"
)

type policyOutcome string

const (
	deny            policyOutcome = "DENY"
	allow           policyOutcome = "ALLOW"
	requireApproval policyOutcome = "REQUIRE_APPROVAL"
)

type decision struct {
	outcome policyOutcome
	reason  string
}

// The caller locks the live claim and reads the facts and ordered checkpoints
// in that transaction. No identity, grant or limit comes from the tool request.
func evaluatePolicy(in toolRequest, f db.PolicyFactsRow, budget int32, history []db.ReadStepsRow) decision {
	if !f.UserID.Valid || f.UserID != f.AgentOwner || !f.AgentID.Valid || f.AgentID != f.SnapshotAgent {
		return decision{deny, "identity"}
	}
	handler, ok := registry[in.Name]
	if !ok || handler.execute == nil || handler.valid == nil || !f.Enabled || f.Name != in.Name ||
		in.Version != handler.version || in.Version != f.Version || f.Version != f.LiveVersion || f.Version != f.GrantVersion {
		return decision{deny, "permission"}
	}
	if !handler.valid(in.Arguments.value) {
		return decision{deny, "arguments"}
	}
	if f.Used < 0 || f.Used >= int64(budget) {
		return decision{deny, "tool_limit"}
	}

	// Match the next call in the saved batch even across lease changes.
	i := len(history) - 1
	for i >= 0 && history[i].Kind == "tool_result" {
		i--
	}
	if int(in.Sequence) != len(history)+1 || i < 0 || history[i].Kind != "tools" {
		return decision{deny, "proposal"}
	}
	var proposal struct {
		Calls []json.RawMessage `json:"calls"`
		Usage map[string]*int32 `json:"usage"`
	}
	index := len(history) - 1 - i
	if json.Unmarshal(history[i].Payload, &proposal) != nil || index >= len(proposal.Calls) {
		return decision{deny, "proposal"}
	}
	var call struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if json.Unmarshal(proposal.Calls[index], &call) != nil || call.Name != in.Name || !maps.Equal(call.Arguments, in.Arguments.value) {
		return decision{deny, "proposal"}
	}
	u := proposal.Usage
	for _, key := range []string{"iterations", "retries", "input_tokens", "output_tokens", "reserved_unknown_tokens", "tool_calls"} {
		if u[key] == nil || *u[key] < 0 {
			return decision{deny, "usage"}
		}
	}
	tokens := int64(*u["input_tokens"]) + int64(*u["output_tokens"]) + int64(*u["reserved_unknown_tokens"])
	if *u["iterations"] < 1 || *u["iterations"] >= f.MaxIterations || *u["retries"] > f.MaxRetries ||
		tokens >= int64(f.TokenBudget) || int64(*u["tool_calls"])+int64(index) != f.Used ||
		int64(*u["tool_calls"])+int64(len(proposal.Calls)) > int64(budget) {
		return decision{deny, "execution_limit"}
	}
	if handler.mandatory && !restartJustified(history) {
		return decision{deny, "insufficient_evidence"}
	}
	if handler.mandatory || f.LiveGate || f.GrantGate {
		return decision{requireApproval, "approval_required"}
	}
	return decision{allow, "permitted"}
}
