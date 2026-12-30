package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var expenseLine = regexp.MustCompile("(?i)^(?:i spent|spent|i paid|log(?: an)? expense(?: of)?|add(?: an)? expense(?: of)?|record(?: an)? expense(?: of)?) +(?:₹ *|rs[.]? +|inr +)?([0-9]{1,7}(?:[.][0-9]{1,2})?)(?: +(?:rupees?|rs|inr))? +(?:on|for) +([\\pL0-9][\\pL0-9 '&-]{0,69})$")
var priceLine = regexp.MustCompile("(?i)^(?:compare (?:the )?prices?(?: of| for)?|check prices? for|find the best price for) +([a-z0-9][a-z0-9 .+-]{1,79}?)(?: on (?:amazon and flipkart|flipkart and amazon))?$")
var wordsOnly = regexp.MustCompile("[a-z0-9]+")

func money(p int64) string {
	if p%100 == 0 {
		return fmt.Sprintf("%d rupees", p/100)
	}
	return fmt.Sprintf("%d rupees and %d paise", p/100, p%100)
}
func amount(s string) int64 {
	whole, fraction, _ := strings.Cut(s, ".")
	p, _ := strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
	return p
}

var groupedRupees = regexp.MustCompile("([0-9]{1,3},[0-9]{3}|[0-9],[0-9]{3},[0-9]{3}|[0-9]{1,2},[0-9]{2},[0-9]{3})([.]| |$)")

func financeStep(s string) (desktopStep, bool) {
	if !priceLine.MatchString(s) && !priceWatch.MatchString(strings.ToLower(s)) {
		if loc := groupedRupees.FindStringIndex(s); loc != nil && (loc[0] == 0 || !strings.ContainsRune("0123456789,", rune(s[loc[0]-1]))) {
			s = s[:loc[0]] + strings.ReplaceAll(s[loc[0]:loc[1]], ",", "") + s[loc[1]:]
		}
	}
	step := desktopStep{Operation: "task", Text: s}
	if moneyIntent(strings.ToLower(s)) {
		step.Control = "expenses_tools"
	} else if m := expenseLine.FindStringSubmatch(s); m != nil && amount(m[1]) > 0 {
		step.Control = "expense"
	} else if m := priceLine.FindStringSubmatch(s); m != nil && len(wordsOnly.FindAllString(strings.ToLower(m[1]), -1)) > 0 {
		step.Control = "prices"
	} else {
		switch strings.ToLower(s) {
		case "how much did i spend today", "how much have i spent today", "today's expenses", "todays expenses", "show my expenses", "show my expenses today", "list my expenses today", "what did i spend today":
			step.Control = "expenses_today"
		case "how much did i spend yesterday", "yesterday's expenses", "show my expenses yesterday":
			step.Control = "expenses_yesterday"
		case "how much did i spend this month", "how much have i spent this month", "monthly expenses", "show my monthly expenses":
			step.Control = "expenses_month"
		default:
			return desktopStep{}, false
		}
	}
	return step, true
}
func (a *authAPI) finance(ctx context.Context, p principal, s desktopStep) (string, error) {
	checked, ok := financeStep(s.Text)
	if !ok || checked.Control != s.Control {
		return "Invalid request. Please try again.", nil
	}
	s = checked
	if s.Control == "expenses_tools" {
		return a.moneyCommand(ctx, p, strings.ToLower(s.Text))
	}
	if s.Control == "prices" {
		return comparePrices(ctx, priceLine.FindStringSubmatch(s.Text)[1]), nil
	}
	if s.Control == "expense" {
		m := expenseLine.FindStringSubmatch(s.Text)
		var category string
		err := a.store.QueryRow(ctx, "INSERT INTO jarvis_expenses(user_id,paise,label) VALUES ($1,$2,$3) RETURNING category", p.owner, amount(m[1]), m[2]).Scan(&category)
		if err != nil {
			return "I could not verify that expense. Check your total before trying again.", nil
		}
		alert, err := a.budget(ctx, p, amount(m[1]))
		if err != nil {
			alert = " Budget check unavailable."
		}
		return "Recorded " + money(amount(m[1])) + " for " + m[2] + " under " + category + "." + alert, nil
	}
	now := time.Now().In(indiaTime)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, indiaTime)
	until := from.AddDate(0, 0, 1)
	period := "today"
	if s.Control == "expenses_yesterday" {
		until = from
		from = from.AddDate(0, 0, -1)
		period = "yesterday"
	}
	if s.Control == "expenses_month" {
		from = from.AddDate(0, 0, 1-now.Day())
		period = "this month"
	}
	var total, n int64
	var details string
	err := a.store.QueryRow(ctx, `SELECT coalesce(sum(paise),0)::bigint,count(*),coalesce(string_agg(label || ' ' || (paise::numeric/100)::numeric(12,2)::text || ' rupees', ', ' ORDER BY seq) FILTER(WHERE seq<=4),'') FROM (SELECT paise,label,row_number() OVER (ORDER BY recorded_at DESC,id DESC) seq FROM jarvis_expenses WHERE user_id=$1 AND recorded_at >= $2 AND recorded_at < $3) e`, p.owner, from, until).Scan(&total, &n, &details)
	if err != nil {
		return "I could not read your expense history.", nil
	}
	result := fmt.Sprintf("You logged %s across %d expenses %s.", money(total), n, period)
	if n > 0 {
		result += " Latest entries: " + details + "."
	}
	return result, nil
}

type listing struct {
	Title string
	Price int
}

func bestPrices(q string, rows [2][]listing) [2]listing {
	var best [2]listing
	terms := wordsOnly.FindAllString(strings.ToLower(q), -1)
	for i, list := range rows {
		for _, item := range list {
			if item.Price <= 0 || item.Price > 99999999 || len(item.Title) > 720 {
				continue
			}
			title := " " + strings.Join(wordsOnly.FindAllString(strings.ToLower(item.Title), -1), " ") + " "
			match := len(terms) > 0
			for _, t := range terms {
				if !strings.Contains(title, " "+t+" ") {
					match = false
					break
				}
			}
			if match && (best[i].Price == 0 || item.Price < best[i].Price) {
				best[i] = item
			}
		}
	}
	return best
}
func priceAnswer(q string, rows [2][]listing) string {
	best := bestPrices(q, rows)
	answer := ""
	for i, store := range []string{"Amazon India", "Flipkart"} {
		if best[i].Price == 0 {
			answer += store + ": no matching price verified. "
			continue
		}
		answer += fmt.Sprintf("%s: %d rupees for %s. ", store, best[i].Price, best[i].Title)
	}
	if best[0].Price != 0 && best[1].Price != 0 {
		diff := best[0].Price - best[1].Price
		if diff == 0 {
			answer += "Same listed price. "
		} else {
			lower := "Flipkart"
			if diff < 0 {
				lower = "Amazon"
				diff = -diff
			}
			answer += fmt.Sprintf("%s lists a match for %d rupees less. ", lower, diff)
		}
		answer += "Check variants and delivery fees."
	}
	return strings.TrimSpace(answer)
}
func comparePrices(ctx context.Context, q string) string {
	rows, ok := lookupPrices(ctx, q)
	if !ok {
		return "I couldn't check prices right now. Try again later."
	}
	return priceAnswer(q, rows)
}
func lookupPrices(ctx context.Context, q string) ([2][]listing, bool) {
	dir, err := filepath.Abs("../web")
	if err != nil {
		return [2][]listing{}, false
	}
	bounded, cancel := context.WithTimeout(ctx, 32*time.Second)
	defer cancel()
	cmd := exec.CommandContext(bounded, "node.exe", "prices.mjs")
	cmd.Dir = dir
	cmd.Env = desktopEnvironment()
	cmd.WaitDelay = time.Second
	payload, _ := json.Marshal(q)
	cmd.Stdin = strings.NewReader(string(payload))
	out, err := cmd.Output()
	var rows [2][]listing
	if err != nil || len(out) > 65536 || json.Unmarshal(out, &rows) != nil {
		return [2][]listing{}, false
	}
	return rows, true
}
