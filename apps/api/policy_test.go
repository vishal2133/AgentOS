package main

import (
	"strings"
	"testing"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestPolicy(t *testing.T) {
	owner := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	agent := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	facts := db.PolicyFactsRow{UserID: owner, AgentOwner: owner, AgentID: agent, SnapshotAgent: agent,
		Name: "check_health", Enabled: true, Version: 1, GrantVersion: 1, LiveVersion: 1, MaxIterations: 2, TokenBudget: 100}
	req := toolRequest{Name: "check_health", Version: 1, Sequence: 2, Arguments: field[map[string]string]{value: map[string]string{"service": "agentos-db"}, set: true}}
	const proposal = `{"calls":[{"name":"check_health","arguments":{"service":"agentos-db"}}],"usage":{"iterations":1,"retries":0,"tool_calls":0,"input_tokens":20,"output_tokens":10,"reserved_unknown_tokens":0}}`
	steps := []db.ReadStepsRow{{Kind: "tools", Sequence: 1, Payload: []byte(proposal)}}
	for _, tc := range []struct {
		name    string
		change  func(*db.PolicyFactsRow)
		outcome policyOutcome
	}{
		{"permitted", func(*db.PolicyFactsRow) {}, allow},
		{"snapshot gate", func(f *db.PolicyFactsRow) { f.GrantGate = true }, requireApproval},
		{"live gate", func(f *db.PolicyFactsRow) { f.LiveGate = true }, requireApproval},
		{"disabled overrides gate", func(f *db.PolicyFactsRow) { f.LiveGate = true; f.Enabled = false }, deny},
		{"wrong owner", func(f *db.PolicyFactsRow) { f.UserID = agent }, deny},
		{"wrong agent", func(f *db.PolicyFactsRow) { f.SnapshotAgent = owner }, deny},
		{"wrong tool", func(f *db.PolicyFactsRow) { f.Name = "other" }, deny},
		{"changed version", func(f *db.PolicyFactsRow) { f.Version++ }, deny},
		{"changed grant", func(f *db.PolicyFactsRow) { f.GrantVersion++ }, deny},
		{"changed policy", func(f *db.PolicyFactsRow) { f.LiveVersion++ }, deny},
		{"tool limit", func(f *db.PolicyFactsRow) { f.Used = 1 }, deny},
		{"iteration limit", func(f *db.PolicyFactsRow) { f.MaxIterations = 1 }, deny},
		{"token limit", func(f *db.PolicyFactsRow) { f.TokenBudget = 30 }, deny},
		{"missing facts", func(f *db.PolicyFactsRow) { *f = db.PolicyFactsRow{} }, deny},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := facts
			tc.change(&f)
			got := evaluatePolicy(req, f, 1, steps)
			if got.outcome != tc.outcome || got.reason == "" || got != evaluatePolicy(req, f, 1, steps) {
				t.Fatal(got)
			}
		})
	}
	for _, invalid := range []string{
		strings.Replace(proposal, "agentos-db", "another-db", 1),
		strings.Replace(proposal, "20", "-1", 1),
		strings.Replace(proposal, "20", "null", 1),
		strings.Replace(proposal, "20", "2147483647", 1),
		strings.Replace(proposal, `"retries":0`, `"retries":1`, 1),
	} {
		steps[0].Payload = []byte(invalid)
		if evaluatePolicy(req, facts, 1, steps).outcome != deny {
			t.Fatal("invalid proposal accepted")
		}
	}
	req.Arguments.value["service"] = "another-db"
	steps[0].Payload = []byte(strings.Replace(proposal, "agentos-db", "another-db", 1))
	if evaluatePolicy(req, facts, 1, steps).outcome != deny {
		t.Fatal("unauthorized resource")
	}
}
