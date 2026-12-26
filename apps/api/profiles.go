package main

import "strings"

type agentProfile struct {
	Route       string  `json:"route"`
	Temperature float64 `json:"temperature"`
}

// Exact catalog names select preferences. Preferences never confer a grant.
var catalogProfiles = map[string]agentProfile{
	"DSA Mentor":                            {"auto", 0.3},
	"Senior Code Reviewer":                  {"groq", 0.2},
	"Personal Interview Coach":              {"auto", 0.4},
	"System Design Architect":               {"groq", 0.3},
	"Core CS Tutor":                         {"local", 0.3},
	"AgentOS Technical Mentor":              {"groq", 0.2},
	"Debugging and Root Cause Investigator": {"groq", 0.1},
	"Go Programming Mentor":                 {"local", 0.3},
	"PostgreSQL and Database Engineer":      {"auto", 0.2},
	"DevOps Incident Investigator":          {"auto", 0.1},
	"Test Engineer":                         {"groq", 0.2},
	"AI and LLM Engineering Mentor":         {"groq", 0.3},
	"Prompt Engineer":                       {"groq", 0.4},
	"University Exam Preparation Assistant": {"local", 0.3},
	"Resume and Internship Strategist":      {"groq", 0.4},
	"Software Project Critic":               {"groq", 0.3},
	"Personal Productivity Manager":         {"local", 0.4},
	"Professional Communication Assistant":  {"local", 0.5},
	"Research and Document Analyst":         {"groq", 0.2},
	"Personal JARVIS Assistant":             {"local", 0.5},
}

const investigator = "DevOps Incident Investigator"

func profileFor(name string) agentProfile {
	for key, profile := range catalogProfiles {
		if strings.EqualFold(name, key) {
			return profile
		}
	}
	return agentProfile{}
}

func (p agentProfile) preferGroq(task string) bool {
	if p.Route != "auto" {
		return p.Route == "groq"
	}
	if len(task) >= 400 {
		return true
	}
	lower := strings.ToLower(task)
	for _, term := range []string{"optimiz", "optimis", "complexity", "debug", "review", "compare", "explain in detail", "trade-off", "query plan", "mock interview"} {
		if strings.Contains(lower, term) {
			return true
		}
	}
	return false
}

func profileAllows(name, tool string) bool {
	if profileFor(name).Route == "" {
		return true
	}
	if !strings.EqualFold(name, investigator) {
		return false
	}
	switch tool {
	case "get_container_status", "get_application_logs", "get_resource_metrics", "check_service_health", "check_dependency_health":
		return true
	}
	return false
}
