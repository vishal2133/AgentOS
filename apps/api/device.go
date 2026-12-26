package main

import (
	"agentos.local/api/internal/db"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
)

// One remembered Windows companion per local operator. These credentials
// never authorize dashboard administration, API keys or worker requests.
func (a *authAPI) deviceSession(w http.ResponseWriter, r *http.Request, p principal, renew bool) {
	access, refresh := secret("aos_d_"), secret("aos_r_")
	p.sessionHash = digest(access)
	kind := "desktop.enrolled"
	if renew {
		kind = "desktop.renewed"
	}
	err := pgx.BeginFunc(r.Context(), a.store, func(tx pgx.Tx) error {
		ctx := r.Context()
		if renew {
			old, ok := deviceCredential(r)
			if !ok {
				return pgx.ErrNoRows
			}
			err := tx.QueryRow(ctx, `UPDATE jarvis_devices SET access_hash=$1,refresh_hash=$2,
 access_until=now()+interval '8 hours',refresh_until=now()+interval '30 days'
 WHERE refresh_hash=$3 AND refresh_until>now() RETURNING user_id`, p.sessionHash, digest(refresh), digest(old)).Scan(&p.owner)
			if err != nil {
				return err
			}
		} else {
			_, err := tx.Exec(ctx, `INSERT INTO jarvis_devices(user_id,access_hash,refresh_hash,access_until,refresh_until)
 VALUES($1,$2,$3,now()+interval '8 hours',now()+interval '30 days')
 ON CONFLICT(user_id) DO UPDATE SET access_hash=excluded.access_hash,refresh_hash=excluded.refresh_hash,
 access_until=excluded.access_until,refresh_until=excluded.refresh_until`, p.owner, p.sessionHash, digest(refresh))
			if err != nil {
				return err
			}
		}
		return auditSecurity(ctx, db.New(tx), p, kind, map[string]any{})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		reject(w, 401)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"token": access, "refresh": refresh})
}

func deviceCredential(r *http.Request) (string, bool) {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 {
		return "", false
	}
	value, ok := strings.CutPrefix(headers[0], "Bearer ")
	return value, ok && len(value) == 49 && strings.HasPrefix(value, "aos_r_")
}

func (a *authAPI) renewDevice(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !decode(w, r, &in) {
		return
	}
	a.deviceSession(w, r, principal{}, true)
}

func (a *authAPI) forgetDevice(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !decode(w, r, &in) {
		return
	}
	old, ok := deviceCredential(r)
	if !ok {
		reject(w, 401)
		return
	}
	err := pgx.BeginFunc(r.Context(), a.store, func(tx pgx.Tx) error {
		p := principal{sessionHash: digest(old)}
		if err := tx.QueryRow(r.Context(), "DELETE FROM jarvis_devices WHERE refresh_hash=$1 RETURNING user_id", p.sessionHash).Scan(&p.owner); err != nil {
			return err
		}
		return auditSecurity(r.Context(), db.New(tx), p, "desktop.forgotten", map[string]any{})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		reject(w, 401)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
