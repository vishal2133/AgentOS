package main

import "testing"

func TestLongMemory(t *testing.T) {
	var m personalMemory
	m.add(speechTurn{"My name is Alex", "OK"})
	m.add(speechTurn{"Call me Vishal", "OK"})
	m.add(speechTurn{"My favourite programming language is Java", "OK"})
	m.add(speechTurn{"My favorite programming language is Python", "OK"})
	m.add(speechTurn{"Remember my password is private", "OK"})
	for i := 0; i < 105; i++ {
		m.add(speechTurn{"Other question", "Other answer"})
	}
	if len(m.History) != 100 || len(m.Profile) != 2 || m.Profile[0] != "Call me Vishal" || m.Profile[1] != "My favorite programming language is Python" {
		t.Fatal("retention or preference update failed")
	}
	m.add(speechTurn{"Which telescope did we discuss?", "Hubble"})
	for i := 0; i < 8; i++ {
		m.add(speechTurn{"unrelated", "unrelated"})
	}
	found := m.contextFor("What telescope did we discuss?")
	if len(found) != 3 || found[0].Answer != "Hubble" {
		t.Fatal("missing older relevant chat")
	}
}
