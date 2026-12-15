package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

// An omitted field means "leave unchanged". Reject explicit null.
type field[T any] struct {
	value T
	set   bool
}

func (f *field[T]) UnmarshalJSON(raw []byte) error {
	if f.set || bytes.Equal(raw, []byte("null")) {
		return errors.New("duplicate or null agent field")
	}
	f.set = true
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(&f.value)
}

type modelFields struct {
	Provider field[string] `json:"provider"`
	Model    field[string] `json:"model"`
}

type limitFields struct {
	Iterations field[int32] `json:"max_iterations"`
	Tools      field[int32] `json:"max_tool_calls"`
	Timeout    field[int32] `json:"timeout_seconds"`
	Tokens     field[int32] `json:"token_budget"`
	Retries    field[int32] `json:"max_retries"`
}

type agentInput struct {
	Name         field[string]      `json:"name"`
	Instructions field[string]      `json:"instructions"`
	Model        field[modelFields] `json:"model_config"`
	Limits       field[limitFields] `json:"limits"`
}

func bounded(f field[int32], low, high int32) bool {
	return !f.set || (f.value >= low && f.value <= high)
}

func (in *agentInput) valid(create bool) bool {
	if *in == (agentInput{}) || (create && (!in.Name.set || !in.Instructions.set)) {
		return false
	}
	name := strings.TrimSpace(in.Name.value)
	instructions := strings.TrimSpace(in.Instructions.value)
	if in.Name.set && (name == "" || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0) {
		return false
	}
	if in.Instructions.set && (instructions == "" || utf8.RuneCountInString(instructions) > 3000 || strings.ContainsRune(instructions, 0)) {
		return false
	}
	in.Name.value = name
	in.Instructions.value = instructions
	m, l := in.Model.value, in.Limits.value
	if (in.Model.set && m == (modelFields{})) || (in.Limits.set && l == (limitFields{})) {
		return false
	}
	return (!m.Provider.set || m.Provider.value == "ollama") && (!m.Model.set || m.Model.value == "qwen3:4b") &&
		bounded(l.Iterations, 1, 10) && bounded(l.Tools, 0, 15) && bounded(l.Timeout, 1, 180) &&
		bounded(l.Tokens, 1, 32768) && bounded(l.Retries, 0, 3)
}

func (f field[T]) or(fallback T) T {
	if f.set {
		return f.value
	}
	return fallback
}

func (in agentInput) create(owner pgtype.UUID) db.CreateAgentParams {
	m, l := in.Model.value, in.Limits.value
	return db.CreateAgentParams{
		UserID: owner, Name: in.Name.value, Instructions: in.Instructions.value,
		Provider: m.Provider.or("ollama"), Model: m.Model.or("qwen3:4b"),
		MaxIterations: l.Iterations.or(10), MaxToolCalls: l.Tools.or(15),
		TimeoutSeconds: l.Timeout.or(180), TokenBudget: l.Tokens.or(8192), MaxRetries: l.Retries.or(2),
	}
}

func (in agentInput) patch(owner, id pgtype.UUID) db.UpdateAgentParams {
	text := func(f field[string]) pgtype.Text { return pgtype.Text{String: f.value, Valid: f.set} }
	integer := func(f field[int32]) pgtype.Int4 { return pgtype.Int4{Int32: f.value, Valid: f.set} }
	m, l := in.Model.value, in.Limits.value
	return db.UpdateAgentParams{
		ID: id, UserID: owner, Name: text(in.Name), Instructions: text(in.Instructions),
		Provider: text(m.Provider), Model: text(m.Model),
		MaxIterations: integer(l.Iterations), MaxToolCalls: integer(l.Tools),
		TimeoutSeconds: integer(l.Timeout), TokenBudget: integer(l.Tokens), MaxRetries: integer(l.Retries),
	}
}
