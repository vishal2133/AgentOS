package main

import (
	"agentos.local/api/internal/db"

	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"
)

type scheduleInput struct {
	Action, ID, Agent, Kind, Topic, Zone, Time string
	Weekday                                    int
}

// Calculate the next wall-clock occurrence rather than adding 24 hours across DST.
func nextOccurrence(now time.Time, zone, clock string, weekday int) (time.Time, error) {
	loc, err := time.LoadLocation(zone)
	hm, parseErr := time.Parse("15:04", clock)
	if err != nil || zone == "" || zone == "Local" || len(zone) > 80 || parseErr != nil || hm.Format("15:04") != clock || weekday < -1 || weekday > 6 {
		return time.Time{}, errors.New("invalid recurrence")
	}
	local := now.In(loc)
	for i := 0; i <= 14; i++ {
		day := local.AddDate(0, 0, i)
		if weekday >= 0 && int(day.Weekday()) != weekday {
			continue
		}
		due := time.Date(day.Year(), day.Month(), day.Day(), hm.Hour(), hm.Minute(), 0, 0, loc)
		if due.After(now) && due.Format("15:04") == clock {
			return due, nil
		}
	}
	return time.Time{}, errors.New("invalid time")
}

func (a *authAPI) schedules(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	if r.Method == "GET" {
		var result json.RawMessage
		err := a.store.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object(
 'id',s.id,'agent',a.name,'kind',s.kind,'topic',s.topic,'zone',s.zone,'time',s.clock_time,'weekday',s.weekday,
 'paused',s.paused,'next',s.next_at,'pending',s.requested OR coalesce(s.lease_until>now(),false),'issue',s.last_issue,'attempt',s.last_attempt,
 'archived',a.archived_at IS NOT NULL,
 'reports',(SELECT coalesce(jsonb_agg(x),'[]') FROM
 (SELECT r.id,r.status,r.created_at AS created,r.result->>'answer' AS answer,r.result->>'error' AS error,r.input->'context'->'web' AS web
 FROM schedule_reports h JOIN agent_runs r ON r.id=h.run_id WHERE h.schedule_id=s.id AND r.user_id=$1 ORDER BY h.created_at DESC LIMIT 5) x)
 ) ORDER BY s.created_at DESC),'[]') FROM agent_schedules s JOIN agents a ON a.id=s.agent_id WHERE a.user_id=$1 AND NOT s.removed`, p.owner).Scan(&result)
		if err != nil {
			reject(w, 503)
			return
		}
		respond(w, 200, map[string]any{"items": result})
		return
	}
	var in scheduleInput
	if !decodeBounded(w, r, &in, 2048) {
		return
	}
	a.changeSchedule(w, r, p, in, false)
}
func (a *authAPI) changeSchedule(w http.ResponseWriter, r *http.Request, p principal, in scheduleInput, voice bool) {
	ctx := r.Context()
	in.Topic = strings.TrimSpace(in.Topic)
	var due time.Time
	var err error
	if in.Action == "create" {
		if len(in.Zone) > 80 {
			reject(w, 400)
			return
		}
		due, err = nextOccurrence(time.Now(), in.Zone, in.Time, in.Weekday)
		if err != nil || !validWorkflowID(in.Agent) || in.ID != "" || len(in.Topic) < 2 || len(in.Topic) > 160 || strings.IndexFunc(in.Topic, unicode.IsControl) >= 0 ||
			(in.Kind != "news" && in.Kind != "jobs" && in.Kind != "interview" && in.Kind != "learning") || (in.Kind == "learning" && in.Weekday < 0) {
			reject(w, 400)
			return
		}
	} else if !validWorkflowID(in.ID) || (in.Action != "pause" && in.Action != "resume" && in.Action != "run" && in.Action != "delete") {
		reject(w, 400)
		return
	}
	err = pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		if in.Action == "create" {
			var locked pgtype.UUID
			if err := tx.QueryRow(ctx, "SELECT id FROM agents WHERE user_id=$1 AND id=$2 AND archived_at IS NULL FOR UPDATE", p.owner, in.Agent).Scan(&locked); err != nil {
				return err
			}
			err := tx.QueryRow(ctx, `INSERT INTO agent_schedules(agent_id,kind,topic,zone,clock_time,weekday,next_at)
 SELECT $1,$2,$3,$4,$5,$6,$7 WHERE (SELECT count(*) FROM agent_schedules WHERE agent_id=$1 AND NOT removed)<10 RETURNING id::text`, in.Agent, in.Kind, in.Topic, in.Zone, in.Time, in.Weekday, due).Scan(&in.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return errKeyConflict
			}
			if err != nil {
				return err
			}
		} else {
			var archived, paused, pending bool
			var zone, clock string
			var day int
			if err := tx.QueryRow(ctx, `SELECT a.archived_at IS NOT NULL,s.paused,s.requested OR coalesce(s.lease_until>now(),false) OR coalesce(s.last_attempt>now()-interval '1 minute',false),s.zone,s.clock_time,s.weekday FROM agent_schedules s JOIN agents a ON a.id=s.agent_id WHERE s.id=$1 AND a.user_id=$2 AND NOT s.removed FOR UPDATE OF s`, in.ID, p.owner).Scan(&archived, &paused, &pending, &zone, &clock, &day); err != nil {
				return err
			}
			if archived && in.Action != "delete" {
				return errKeyConflict
			}
			switch in.Action {
			case "delete", "pause":
				_, err = tx.Exec(ctx, "UPDATE agent_schedules SET paused=true,removed=$2,requested=false,lease=NULL,lease_until=NULL WHERE id=$1", in.ID, in.Action == "delete")
			case "resume":
				if !paused {
					return errKeyConflict
				}
				due, err = nextOccurrence(time.Now(), zone, clock, day)
				if err != nil {
					return err
				}
				_, err = tx.Exec(ctx, "UPDATE agent_schedules SET paused=false,dispatch_attempts=0,last_issue=NULL,next_at=$2 WHERE id=$1", in.ID, due)
			case "run":
				if paused || pending {
					return errKeyConflict
				}
				_, err = tx.Exec(ctx, "UPDATE agent_schedules SET requested=true WHERE id=$1", in.ID)
			}
			if err != nil {
				return err
			}
		}
		return auditSecurity(ctx, db.New(tx), p, "schedule."+in.Action, map[string]any{"schedule_id": in.ID})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		reject(w, 404)
	case errors.Is(err, errKeyConflict):
		reject(w, 409)
	case err != nil:
		reject(w, 503)
	default:
		if voice {
			voiceAnswer(w, "Schedule saved. You can manage it in AgentOS Schedules.")
			return
		}
		respond(w, 200, map[string]string{"id": in.ID})
	}
}
