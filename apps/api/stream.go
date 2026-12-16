package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

// Connections rotate before the API's five-second request deadline, so every
// subscription periodically rechecks credentials. Never hold a DB lease while idle.
func (a *authAPI) stream(workspace bool) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		var id pgtype.UUID
		if !workspace {
			var ok bool
			if id, ok = a.historyRun(w, r, p); !ok {
				return
			}
		}
		raw := r.Header.Get("Last-Event-ID")
		if raw == "" {
			raw = r.URL.Query().Get("after")
		}
		if raw == "" {
			raw = "0"
		}
		bits := 31
		if workspace {
			bits = 63
		}
		cursor, err := strconv.ParseUint(raw, 10, bits)
		if err != nil || len(r.URL.Query()["after"]) > 1 {
			reject(w, 400)
			return
		}
		ctx := r.Context()
		started := false
		flush := http.NewResponseController(w)
		tick := time.NewTicker(450 * time.Millisecond)
		defer tick.Stop()
		end := time.NewTimer(4 * time.Second)
		defer end.Stop()
		for {
			var frames []byte
			terminal, more := false, false
			if workspace {
				// Count committed events, since concurrent transactions can commit out of ID order.
				var n uint64
				err = a.store.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE user_id=$1 AND run_id IS NOT NULL", p.owner).Scan(&n)
				if err == nil && n != cursor {
					cursor = n
					frames = fmt.Appendf(frames, "id: %d\nevent: changed\ndata: {}\n\n", n)
				}
			} else {
				var rows []db.ReadEventsRow
				rows, err = a.q.ReadEvents(ctx, db.ReadEventsParams{UserID: p.owner, RunID: id, CursorSeq: int32(cursor)})
				for _, row := range rows {
					data, _ := json.Marshal(row)
					cursor = uint64(row.Sequence)
					frames = fmt.Appendf(frames, "id: %d\nevent: execution\ndata: %s\n\n", cursor, data)
					terminal = row.Kind == "completed" || row.Kind == "failed" || row.Kind == "cancelled"
				}
				more = len(rows) == 50
			}
			if err != nil {
				if !started {
					reject(w, 503)
				}
				return
			}
			if !started {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Cache-Control", "no-store, no-transform")
				w.Header().Set("X-Accel-Buffering", "no")
				if _, err = w.Write([]byte(": subscribed\n\n")); err != nil {
					return
				}
			}
			if !started || len(frames) > 0 {
				started = true
				if len(frames) > 0 {
					if _, err = w.Write(frames); err != nil {
						return
					}
				}
				if flush.Flush() != nil || terminal {
					return
				}
			}
			if more {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-end.C:
				return
			case <-tick.C:
			}
		}
	}
}
