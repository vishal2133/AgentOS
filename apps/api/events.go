package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

// A zero step records the current job status. All writers hold the job lock.
func recordEvent(ctx context.Context, q *db.Queries, run pgtype.UUID, step int32, actor string) error {
	n, err := q.RecordEvent(ctx, db.RecordEventParams{RunID: run, StepNumber: step, Actor: actor})
	if err == nil && n != 1 {
		return errors.New("missing execution event")
	}
	return err
}

func (a *authAPI) events(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := a.historyRun(w, r, p)
	if !ok {
		return
	}
	var after int64
	if values, exists := r.URL.Query()["after"]; exists {
		n, err := strconv.ParseUint(values[0], 10, 31)
		if err != nil || len(values) != 1 {
			reject(w, 400)
			return
		}
		after = int64(n)
	}
	rows, err := a.q.ReadEvents(r.Context(), db.ReadEventsParams{RunID: id, UserID: p.owner, CursorSeq: int32(after)})
	if err != nil {
		reject(w, 503)
		return
	}
	if len(rows) > 0 {
		after = int64(rows[len(rows)-1].Sequence)
	}
	respond(w, 200, map[string]any{"events": rows, "next_after": after})
}
