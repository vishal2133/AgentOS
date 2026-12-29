package main

import "testing"

func TestActiveSearch(t *testing.T) {
	for _, q := range []string{"Search here for Graph Algorithms", "Use the search bar to search for Graph Algorithms", "Type Graph Algorithms in the search box and click search", "Enter Graph Algorithms into the search field and submit"} {
		steps, ok := parsePlan(q)
		if !ok || len(steps) != 1 || steps[0].Operation != "screen" || steps[0].Control != "typesubmit" || steps[0].Text != "Graph Algorithms" {
			t.Errorf("%s %#v", q, steps)
		}
		if _, ok := validateProposal([]string{q}); ok {
			t.Error("planner submitted search")
		}
	}
	for _, q := range []string{"Search here for hello;world", "Search here for dogs then open calculator", "type hello in the password field and submit"} {
		if steps, ok := parsePlan(q); ok {
			t.Errorf("unexpected plan %#v", steps)
		}
	}
}
