package main

import (
	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"net/http"
	"os"
)

const dashboardCookie = "agentos_dashboard"

// The cookie alone never authorizes a request. The local UI sends a marker
// through the existing Authorization header, including on streaming requests.
func dashboardRequest(r *http.Request) bool {
	if os.Getenv("AGENTOS_RESTRICTED") == "1" || r.Host != "127.0.0.1:5173" || r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		return false
	}
	origin := r.Header.Get("Origin")
	return origin == "http://127.0.0.1:5173" || (origin == "" && r.Method == http.MethodGet)
}

func setDashboardCookie(w http.ResponseWriter, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: dashboardCookie, Value: value, Path: "/v1/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: seconds})
}

func (a *authAPI) rememberDashboard(w http.ResponseWriter, r *http.Request, owner pgtype.UUID) {
	ctx := r.Context()
	token := secret("aos_b_")
	p := principal{owner: owner, sessionHash: digest(token)}
	var expires pgtype.Timestamptz
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := db.New(tx)
		if old, e := r.Cookie(dashboardCookie); e == nil {
			if _, err := tx.Exec(ctx, "DELETE FROM operator_sessions WHERE token_hash=$1 AND user_id=$2", digest(old.Value), owner); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, "INSERT INTO operator_sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '720 hours') RETURNING expires_at", p.sessionHash, owner).Scan(&expires); err != nil {
			return err
		}
		return auditSecurity(ctx, q, p, "login.succeeded", map[string]any{"remembered": true})
	})
	if err != nil {
		reject(w, 503)
		return
	}
	setDashboardCookie(w, token, 30*24*3600)
	respond(w, 200, map[string]any{"token": "dashboard", "expires_at": expires})
}
