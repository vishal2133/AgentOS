package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"regexp"
	"strings"
	"time"
)

var budgetSet = regexp.MustCompile("^(?:set|change|update) (?:my |a )?(?:monthly )?budget (?:to |of )?(?:rs[.]? |₹ *)?([0-9]{1,7}(?:[.][0-9]{1,2})?)(?: rupees?)?$")
var priceWatch = regexp.MustCompile("^(track the price of|track price of|watch the price of|watch price of|notify me when the price drops for|stop tracking|stop watching) ([a-z0-9][a-z0-9 .+-]{1,79})$")

var priceDrops = regexp.MustCompile("^(?:let me know|notify me|tell me) (?:when|if) (?:the price of )?([a-z0-9][a-z0-9 .+-]{1,79}?) (?:drops in price|gets cheaper|goes on sale|drops)$")

func normalizeMoney(s string) string {
	if m := priceDrops.FindStringSubmatch(s); m != nil {
		return "track price of " + m[1]
	}
	switch s {
	case "how much do i have left", "how much is left in my budget", "what's my budget", "what is my budget", "budget status":
		return "show my budget"
	case "where did my money go", "where did my money go this month", "break down my spending":
		return "show spending by category"
	}
	return s
}
func moneyIntent(s string) bool {
	s = normalizeMoney(s)
	switch s {
	case "show my budget", "check my budget", "how much budget is left", "what is my monthly budget", "show my monthly budget", "remove my budget", "show spending by category", "show my spending by category", "show my spending categories", "list price watches", "show my price alerts", "list my price alerts":
		return true
	}
	return budgetSet.MatchString(s) || priceWatch.MatchString(s)
}
func (a *authAPI) budget(ctx context.Context, p principal, added int64) (string, error) {
	now := time.Now().In(indiaTime)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, indiaTime)
	var limit, total int64
	err := a.store.QueryRow(ctx, `SELECT b.paise, (SELECT coalesce(sum(paise),0)::bigint FROM jarvis_expenses WHERE user_id=b.user_id AND recorded_at >= $2 AND recorded_at < $3)
 FROM jarvis_budgets b WHERE b.user_id=$1`, p.owner, start, start.AddDate(0, 1, 0)).Scan(&limit, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		if added > 0 {
			return "", nil
		}
		return "No monthly budget set. Say set my monthly budget to 10000.", nil
	}
	if err != nil {
		return "", err
	}
	if added > 0 {
		before := total - added
		if total > limit && before <= limit {
			return " You are over your monthly budget by " + money(total-limit) + ".", nil
		}
		if total == limit {
			return " You have reached your monthly budget.", nil
		}
		if total*5 >= limit*4 && before*5 < limit*4 {
			return " You've used at least 80 percent of your budget. " + money(limit-total) + " left.", nil
		}
		return "", nil
	}
	result := "Monthly budget " + money(limit) + ". Spent " + money(total) + ". "
	if total > limit {
		return result + money(total-limit) + " over budget.", nil
	}
	return result + money(limit-total) + " left.", nil
}
func (a *authAPI) moneyCommand(ctx context.Context, p principal, s string) (string, error) {
	s = normalizeMoney(s)
	if m := budgetSet.FindStringSubmatch(s); m != nil {
		if amount(m[1]) == 0 {
			return "Choose a positive monthly budget.", nil
		}
		_, err := a.store.Exec(ctx, `INSERT INTO jarvis_budgets(user_id,paise) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET paise=excluded.paise`, p.owner, amount(m[1]))
		if err != nil {
			return "", err
		}
		return a.budget(ctx, p, 0)
	}
	if m := priceWatch.FindStringSubmatch(s); m != nil {
		q := strings.Join(strings.Fields(m[2]), " ")
		if len(q) < 2 {
			return "Please include the model number.", nil
		}
		if strings.HasPrefix(m[1], "stop") {
			result, err := a.store.Exec(ctx, "DELETE FROM jarvis_price_watches WHERE user_id=$1 AND product=$2", p.owner, q)
			if err != nil {
				return "", err
			}
			if result.RowsAffected() == 0 {
				return "No matching price watch.", nil
			}
			return "Stopped tracking " + q + ".", nil
		}
		result, err := a.store.Exec(ctx, `INSERT INTO jarvis_price_watches(user_id,product) SELECT $1::uuid,$2 WHERE (SELECT count(*) FROM jarvis_price_watches WHERE user_id=$1)<10 ON CONFLICT DO NOTHING`, p.owner, q)
		if err != nil {
			return "", err
		}
		if result.RowsAffected() == 0 {
			return "Already tracked or at the ten item limit. Say list price watches.", nil
		}
		return "Tracking " + q + ". I'll check Amazon and Flipkart in the background.", nil
	}
	switch s {
	case "remove my budget":
		_, err := a.store.Exec(ctx, "DELETE FROM jarvis_budgets WHERE user_id=$1", p.owner)
		return "Monthly budget removed. Your expenses are unchanged.", err
	case "list price watches", "show my price alerts", "list my price alerts":
		var summary string
		err := a.store.QueryRow(ctx, `SELECT coalesce(string_agg(product || CASE WHEN greatest(amazon_price,flipkart_price)=0 THEN ' awaiting a match' ELSE ' from ' || coalesce(least(nullif(amazon_price,0),nullif(flipkart_price,0)),0)::text || ' rupees' END, ', ' ORDER BY product),'No price watches') FROM jarvis_price_watches WHERE user_id=$1`, p.owner).Scan(&summary)
		return summary + ".", err
	case "show spending by category", "show my spending by category", "show my spending categories":
		now := time.Now().In(indiaTime)
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, indiaTime)
		rows, err := a.store.Query(ctx, `SELECT category,sum(paise)::bigint AS spent FROM jarvis_expenses WHERE user_id=$1 AND recorded_at >= $2 AND recorded_at < $3 GROUP BY category ORDER BY spent DESC,category`, p.owner, start, start.AddDate(0, 1, 0))
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var parts []string
		for rows.Next() {
			var cat string
			var n int64
			if err = rows.Scan(&cat, &n); err != nil {
				return "", err
			}
			parts = append(parts, cat+" "+money(n))
		}
		if rows.Err() != nil {
			return "", rows.Err()
		}
		if len(parts) == 0 {
			return "No spending recorded this month.", nil
		}
		return "This month: " + strings.Join(parts, ", ") + ".", nil
	}
	return a.budget(ctx, p, 0)
}

type watchState struct {
	id, product string
	previous    [2]listing
}

func (w *watchState) update(rows [2][]listing) string {
	best := bestPrices(w.product, rows)
	var notes []string
	for i, store := range []string{"Amazon", "Flipkart"} {
		old := w.previous[i]
		next := best[i]
		if old.Price > 0 {
			// Keep comparing the same title even if another variant becomes cheaper.
			next = listing{}
			for _, r := range rows[i] {
				if r.Price > 0 && r.Price <= 99999999 && r.Title == old.Title && (next.Price == 0 || r.Price < next.Price) {
					next = r
				}
			}
		}
		if next.Price == 0 {
			continue
		}
		if next.Price < old.Price {
			notes = append(notes, fmt.Sprintf("%s on %s dropped from %d to %d rupees.", w.product, store, old.Price, next.Price))
		}
		w.previous[i] = next
	}
	return strings.Join(notes, " ")
}

var watchSlot = make(chan struct{}, 1)

func (a *authAPI) pollPrices(ctx context.Context, p principal) string {
	return a.pollWith(ctx, p, lookupPrices)
}
func (a *authAPI) pollWith(ctx context.Context, p principal, lookup func(context.Context, string) ([2][]listing, bool)) string {
	var notice string
	_ = a.store.QueryRow(ctx, `WITH pick AS (SELECT id,notice FROM jarvis_price_watches WHERE user_id=$1 AND notice<>'' ORDER BY next_check LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE jarvis_price_watches w SET notice='' FROM pick WHERE w.id=pick.id RETURNING pick.notice`, p.owner).Scan(&notice)
	select {
	case watchSlot <- struct{}{}:
	default:
		return notice
	}
	var w watchState
	err := a.store.QueryRow(ctx, `UPDATE jarvis_price_watches SET next_check=now()+interval '6 hours' WHERE id=(SELECT id FROM jarvis_price_watches WHERE user_id=$1 AND next_check<=now() AND notice='' ORDER BY next_check LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING id::text,product,amazon,amazon_price,flipkart,flipkart_price`, p.owner).Scan(&w.id, &w.product, &w.previous[0].Title, &w.previous[0].Price, &w.previous[1].Title, &w.previous[1].Price)
	if err != nil {
		<-watchSlot
		return notice
	}
	go func() {
		defer func() { <-watchSlot }()
		bounded, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		rows, ok := lookup(bounded, w.product)
		if !ok {
			return
		}
		msg := w.update(rows)
		_, _ = a.store.Exec(bounded, `UPDATE jarvis_price_watches SET amazon=$2,amazon_price=$3,flipkart=$4,flipkart_price=$5,notice=$6 WHERE id=$1::text::uuid AND user_id=$7`, w.id, w.previous[0].Title, w.previous[0].Price, w.previous[1].Title, w.previous[1].Price, msg, p.owner)
	}()
	return notice
}
