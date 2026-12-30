package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFinanceCommands(t *testing.T) {
	for q, c := range map[string]string{"I spent 120.50 rupees on lunch.": "expense", "Log an expense of 40 for tea": "expense", "How much did I spend today?": "expenses_today", "How much did I spend yesterday?": "expenses_yesterday", "How much have I spent this month?": "expenses_month", "Compare prices for Logitech M170 on Amazon and Flipkart": "prices"} {
		steps, ok := parsePlan(q)
		if !ok || len(steps) != 1 || steps[0].Control != c {
			t.Error(q, steps)
		}
		if _, ok := validateProposal([]string{q}); ok {
			t.Error("planner", q)
		}
	}
	if amount("12.3") != 1230 || amount("20.01") != 2001 {
		t.Fatal("paise")
	}
	for _, q := range []string{"I spent 0 on lunch", "I spent -4 on tea", "I spent 1.999 on tea", "I spent 50 on tea then open Gmail"} {
		if _, ok := parsePlan(q); ok {
			t.Error(q)
		}
	}
	out := priceAnswer("Logitech M170", [2][]listing{{{"Logitech B170", 1}, {"Logitech M170", 800}}, {{"Logitech M170", 650}}})
	if !strings.Contains(out, "150 rupees less") || strings.Contains(out, "B170") {
		t.Fatal(out)
	}
}
func TestExpenseRollback(t *testing.T) {
	if os.Getenv("TEST_EXPENSES") != "1" {
		t.Skip()
	}
	pool := localPool()
	defer pool.Close()
	ctx := t.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var p principal
	err = tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text || '@example.invalid','test-only') RETURNING id").Scan(&p.owner)
	if err != nil {
		t.Fatal(err)
	}
	a := authAPI{store: tx}
	for _, q := range []string{"I spent 100.50 on lunch", "I spent 40 on tea", "How much did I spend today", "How much did I spend yesterday"} {
		s, _ := taskStep(q)
		msg, err := a.finance(ctx, p, s)
		if err != nil || strings.Contains(msg, "could not") || s.Control == "expenses_today" && !strings.Contains(msg, "140 rupees and 50 paise") || s.Control == "expenses_yesterday" && !strings.Contains(msg, "0 rupees") {
			t.Fatal(msg, err)
		}
	}
}

func TestLivePrices(t *testing.T) {
	if os.Getenv("TEST_LIVE_PRICES") != "1" {
		t.Skip()
	}
	step, ok := taskStep("Compare prices for Logitech B170 on Amazon and Flipkart")
	if !ok {
		t.Fatal("unrecognized")
	}
	msg, err := (&authAPI{}).finance(t.Context(), principal{}, step)
	t.Log(msg)
	if err != nil || strings.Count(msg, "rupees for") < 2 {
		t.Fatal("no full match")
	}
}

func TestMoneyTools(t *testing.T) {
	if os.Getenv("TEST_EXPENSES") != "1" {
		t.Skip()
	}
	pool := localPool()
	defer pool.Close()
	ctx := t.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var p principal
	err = tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text || '@example.invalid','test-only') RETURNING id").Scan(&p.owner)
	if err != nil {
		t.Fatal(err)
	}
	a := authAPI{store: tx}
	check := func(q, want string) {
		steps, ok := parsePlan(q)
		if !ok || len(steps) != 1 {
			t.Fatal(q, steps)
		}
		msg, err := a.finance(ctx, p, steps[0])
		if err != nil || !strings.Contains(msg, want) {
			t.Fatal(q, msg, err)
		}
	}
	check("Set my monthly budget to 1,000 rupees", "1000 rupees left")
	check("I spent 800 on lunch", "80 percent")
	check("I spent 200 on metro", "reached")
	check("I spent 40 on tea", "over your monthly budget by 40")
	check("Show my spending by category", "food 840")
	check("Show my budget", "40 rupees over")
	check("Let me know when Logitech B170 gets cheaper", "Tracking")
	check("List price watches", "awaiting")
	next := func(price int) string {
		_, err = tx.Exec(ctx, "update jarvis_price_watches set next_check=now() where user_id=$1", p.owner)
		if err != nil {
			t.Fatal(err)
		}
		msg := a.pollWith(ctx, p, func(context.Context, string) ([2][]listing, bool) {
			return [2][]listing{{{"Logitech B170", price}}, {}}, true
		})
		select {
		case watchSlot <- struct{}{}:
			<-watchSlot
		case <-time.After(time.Second * 5):
			t.Fatal("timeout")
		}
		return msg
	}
	if next(700) != "" || next(600) != "" || !strings.Contains(next(600), "700 to 600") || next(600) != "" {
		t.Fatal("notification delivery")
	}
	check("List price watches", "600 rupees")
	check("Stop tracking Logitech B170", "Stopped")
	check("Remove my budget", "removed")
}
func TestPriceVariant(t *testing.T) {
	w := watchState{product: "mouse"}
	w.update([2][]listing{{{"mouse blue", 800}}, {}})
	if w.update([2][]listing{{{"mouse green", 500}}, {}}) != "" || w.previous[0].Price != 800 {
		t.Fatal("wrong variant")
	}
}
