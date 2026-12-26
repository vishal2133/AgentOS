package main

import (
	"fmt"
	"testing"

	"agentos.local/api/internal/db"
)

func TestCheckpointLimits(t *testing.T) {
	limits := db.LockToolClaimRow{Iterations: 2, Retries: 1, Tokens: 100, Budget: 1}
	data := func(i, r, tokens, reserve, calls int) []byte {
		return []byte(fmt.Sprintf(`{"usage":{"iterations":%d,"retries":%d,"input_tokens":%d,"output_tokens":0,"reserved_unknown_tokens":%d,"tool_calls":%d}}`, i, r, tokens, reserve, calls))
	}
	started := db.ReadStepsRow{Kind: "model_started", Payload: data(1, 0, 0, 50, 0)}
	second := db.ReadStepsRow{Kind: "model_started", Payload: data(2, 0, 0, 100, 0)}
	for _, tc := range []struct {
		kind    string
		history []db.ReadStepsRow
		payload []byte
		want    string
	}{
		{"model_started", nil, started.Payload, ""},
		{"model_started", nil, data(1, 0, 0, 101, 0), "token_budget"},
		{"model_started", nil, data(3, 0, 0, 1, 0), "iteration_limit"},
		{"model_started", nil, data(1, 0, 0, 1, 2), "tool_limit"},
		{"model_started", nil, data(1, 2, 0, 1, 0), "retry_limit"},
		{"model_started", nil, data(1, 0, -1, 1, 0), "invalid_usage"},
		{"model_started", nil, []byte(`{"usage":{}}`), "invalid_usage"},
		{"retry", []db.ReadStepsRow{started}, data(1, 1, 0, 50, 0), ""},
		{"retry", []db.ReadStepsRow{started}, []byte(`{"reason":"truncated","usage":{"iterations":1,"retries":1,"input_tokens":10,"output_tokens":40,"reserved_unknown_tokens":0,"tool_calls":0}}`), ""},
		{"retry", []db.ReadStepsRow{started}, []byte(`{"reason":"invalid_response","usage":{"iterations":1,"retries":1,"input_tokens":10,"output_tokens":40,"reserved_unknown_tokens":50,"tool_calls":0}}`), "retry_limit"},
		{"retry", []db.ReadStepsRow{started}, data(1, 1, 0, 0, 0), "retry_limit"},
		{"final", nil, data(1, 0, 10, 0, 0), "step_order"},
		{"final", []db.ReadStepsRow{started, second}, data(2, 0, 50, 0, 0), "usage_regression"},
		{"final", []db.ReadStepsRow{started, second}, data(2, 0, 50, 50, 0), ""},
	} {
		if got := checkUsage(limits, tc.history, tc.kind, tc.payload); got != tc.want {
			t.Errorf("%s %s: got %q want %q", tc.kind, tc.payload, got, tc.want)
		}
	}
}
