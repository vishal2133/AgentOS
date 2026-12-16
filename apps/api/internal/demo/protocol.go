// Package demo defines the private, fixed incident lab protocol.
package demo

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

const Backend = "demo-api"
const Dependency = "demo-db"
const Restart = "restart_test_container"

func Sign(key, data string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

type Observation struct {
	State  string   `json:"state,omitempty"`
	HTTP   int      `json:"http,omitempty"`
	Logs   []string `json:"logs,omitempty"`
	Memory int64    `json:"memory_bytes,omitempty"`
	CPU    int64    `json:"cpu_usage_usec,omitempty"`
}
