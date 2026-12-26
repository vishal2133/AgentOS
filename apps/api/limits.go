package main

import (
	"encoding/json"

	"agentos.local/api/internal/db"
)

type usage struct {
	iterations, retries, input, output, reserved, calls int64
}

func readUsage(data []byte) (usage, bool) {
	var body struct {
		Usage map[string]*int32 `json:"usage"`
	}
	if json.Unmarshal(data, &body) != nil || len(body.Usage) != 6 {
		return usage{}, false
	}
	var u usage
	for k, dst := range map[string]*int64{"iterations": &u.iterations, "retries": &u.retries, "input_tokens": &u.input, "output_tokens": &u.output, "reserved_unknown_tokens": &u.reserved, "tool_calls": &u.calls} {
		v := body.Usage[k]
		if v == nil || *v < 0 {
			return usage{}, false
		}
		*dst = int64(*v)
	}
	return u, true
}

// Only the latest in-flight reservation can be reconciled. Earlier interrupted
// attempts remain charged even when a replacement worker starts a new turn.
func checkUsage(l db.LockToolClaimRow, history []db.ReadStepsRow, kind string, data []byte) string {
	u, ok := readUsage(data)
	if !ok {
		return "invalid_usage"
	}
	if u.iterations > int64(l.Iterations) {
		return "iteration_limit"
	}
	if u.retries > int64(l.Retries) {
		return "retry_limit"
	}
	if u.calls > int64(l.Budget) {
		return "tool_limit"
	}
	if u.input+u.output+u.reserved > int64(l.Tokens) {
		return "token_budget"
	}
	var prev usage
	var last string
	var before int64
	var pending int
	for _, s := range history {
		last = s.Kind
		if last == "tool_result" {
			prev.calls++
			pending--
			continue
		}
		before = prev.reserved
		prev, ok = readUsage(s.Payload)
		if !ok {
			return "invalid_history"
		}
		if last == "tools" {
			var b struct {
				Calls []json.RawMessage `json:"calls"`
			}
			if json.Unmarshal(s.Payload, &b) != nil {
				return "invalid_history"
			}
			pending = len(b.Calls)
		}
	}
	if last == "final" || pending != 0 || u.calls != prev.calls {
		return "step_order"
	}
	if kind == "incident_started" {
		if u.iterations != prev.iterations+1 || u.input != 0 || u.output != 0 || u.reserved != 0 || u.retries != 0 {
			return "invalid_usage"
		}
		return ""
	}
	if kind == "model_started" {
		if u.iterations != prev.iterations+1 || u.retries != prev.retries || u.input != prev.input || u.output != prev.output || u.reserved <= prev.reserved {
			return "invalid_reservation"
		}
		return ""
	}
	if (last != "model_started" && last != "incident_started") || u.iterations != prev.iterations {
		return "step_order"
	}
	if last == "incident_started" && u != prev {
		return "invalid_usage"
	}
	if kind == "retry" {
		var retry struct{ Reason string }
		if json.Unmarshal(data, &retry) == nil && (retry.Reason == "truncated" || retry.Reason == "invalid_response" || retry.Reason == "result_too_large") {
			if last != "model_started" || u.retries != prev.retries+1 || u.iterations >= int64(l.Iterations) || u.input < prev.input || u.output <= prev.output || u.reserved != before {
				return "retry_limit"
			}
			return ""
		}
		if u.retries != prev.retries+1 || u.input != prev.input || u.output != prev.output || u.reserved != prev.reserved || u.iterations >= int64(l.Iterations) {
			return "retry_limit"
		}
		return ""
	}
	if u.input < prev.input || u.output < prev.output || u.retries != prev.retries || u.reserved != before {
		return "usage_regression"
	}
	if kind == "tools" {
		var b struct {
			Calls []json.RawMessage `json:"calls"`
		}
		if json.Unmarshal(data, &b) != nil || len(b.Calls) == 0 || int64(len(b.Calls))+u.calls > int64(l.Budget) || u.iterations >= int64(l.Iterations) {
			return "tool_limit"
		}
	}
	return ""
}
