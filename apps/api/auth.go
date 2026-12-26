package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"agentos.local/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"
)

const operator = "operator@localhost"

func secret(prefix string) string {
	var b [32]byte
	rand.Read(b[:])
	return prefix + base64.RawURLEncoding.EncodeToString(b[:])
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func bootstrap(ctx context.Context, q *db.Queries) (string, error) {
	password := secret("")
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", err
	}
	n, err := q.Bootstrap(ctx, db.BootstrapParams{Column1: operator, Column2: string(hash)})
	if err != nil {
		return "", errors.New("operator setup failed; check database and migrations")
	}
	if n != 1 {
		return "", errors.New("operator already exists")
	}
	return password, nil
}

type authAPI struct {
	voicePlan *voiceSchedulePlan
	desktop   *desktopGate
	store     database
	q         *db.Queries
	mu        sync.Mutex
	attempts  []time.Time
}

func (a *authAPI) routes(r chi.Router) {
	r.Use(middleware.NoCache)
	r.Use(measure)
	r.Use(func(next http.Handler) http.Handler {
		researchTimeout := middleware.Timeout(8 * time.Second)(next)
		normal := middleware.Timeout(5 * time.Second)(next)
		planning := middleware.Timeout(60 * time.Second)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/research") {
				researchTimeout.ServeHTTP(w, r)
				return
			}
			if a.desktop != nil && (r.URL.Path == "/v1/desktop/plan" || r.URL.Path == "/v1/desktop/chat" || r.URL.Path == "/v1/desktop/proactive" || r.URL.Path == "/v1/desktop/preview" || r.URL.Path == "/v1/desktop/confirm") && r.Method == http.MethodPost {
				planning.ServeHTTP(w, r)
				return
			}
			normal.ServeHTTP(w, r)
		})
	})
	if os.Getenv("AGENTOS_RESTRICTED") == "1" {
		a.restrictedRoutes(r)
		return
	}
	r.Get("/metrics", a.protect("", a.metrics))
	if a.desktop != nil {
		r.Post("/desktop/enroll", a.login)
		r.Post("/desktop/renew", a.renewDevice)
		r.Post("/desktop/forget", a.forgetDevice)
		r.Post("/desktop/plan", a.protect("", a.desktopPlan))
		r.Post("/desktop/agents", a.protect("", a.desktopAgents))
		r.Post("/desktop/chat", a.protect("", a.desktopChat))
		r.Post("/desktop/proactive", a.protect("", a.proactive))
		r.Post("/desktop/reminders", a.protect("", a.reminders))
		r.Get("/desktop/memory", a.protect("", a.desktopMemory))
		r.Delete("/desktop/memory", a.protect("", a.desktopMemory))
		r.Post("/desktop/preview", a.protect("", a.desktopPreview))
		r.Post("/desktop/confirm", a.protect("", a.desktopConfirm))
	}
	r.Get("/dashboard/stream", a.protect("", a.stream(true)))
	r.Get("/runs/{id}/stream", a.protect("runs:read", a.stream(false)))
	r.Post("/auth/login", a.login)
	r.Get("/dashboard", a.protect("", a.dashboard))
	r.Get("/tools", a.protect("tools:read", a.catalog))
	r.Get("/approvals", a.protect("", a.approvals))
	r.Get("/audit", a.protect("", a.audit))
	r.Post("/approvals/{id}/approve", a.protect("", a.decide("approved")))
	r.Post("/approvals/{id}/deny", a.protect("", a.decide("denied")))
	r.Patch("/tools/{name}", a.protect("", a.toggleTool))
	r.Put("/agents/{id}/policies", a.protect("", a.setPolicy))
	r.Post("/auth/logout", a.protect("", a.logout))
	r.Get("/auth/me", a.protect("identity:read", a.me))
	r.Get("/api-keys", a.protect("keys:read", a.list))
	r.Post("/api-keys", a.protect("", a.issue))
	r.Delete("/api-keys/{id}", a.protect("", a.revoke))
	r.Get("/agents", a.protect("agents:read", a.listAgents))
	r.Get("/agents/{id}", a.protect("agents:read", a.getAgent))
	r.Post("/agents", a.protect("agents:write", a.createAgent))
	r.Patch("/agents/{id}", a.protect("agents:write", a.updateAgent))
	r.Delete("/agents/{id}", a.protect("agents:write", a.archiveAgent))
	r.Post("/agents/{id}/runs", a.protect("runs:submit", a.submitRun))
	r.Get("/schedules", a.protect("", a.schedules))
	r.Post("/schedules", a.protect("", a.schedules))
	r.Post("/agents/{id}/research", a.protect("", a.research))
	r.Get("/agents/{id}/workflows", a.protect("", a.reviewWorkflows))
	r.Post("/agents/{id}/workflows", a.protect("", a.reviewWorkflows))
	r.Get("/agents/{id}/knowledge", a.protect("", a.knowledge))
	r.Post("/agents/{id}/knowledge", a.protect("", a.knowledge))
	r.Get("/agents/{id}/chats", a.protect("", a.chats))
	r.Post("/agents/{id}/chats", a.protect("", a.sendChat))
	r.Get("/runs/{id}/chat", a.protect("", a.chatStream))
	r.Get("/runs/{id}", a.protect("runs:read", a.runStatus))
	r.Get("/runs/{id}/result", a.protect("runs:result", a.runResult))
	r.Get("/runs/{id}/steps", a.protect("runs:read", a.steps))
	r.Get("/runs/{id}/events", a.protect("runs:read", a.events))
	r.Post("/runs/{id}/resume", a.protect("", a.resume))
}

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func reject(w http.ResponseWriter, status int) {
	if status == 401 {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	respond(w, status, map[string]string{"error": http.StatusText(status)})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeBounded(w, r, dst, 4096)
}

func decodeBounded(w http.ResponseWriter, r *http.Request, dst any, size int64) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, size))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		reject(w, 400)
		return false
	}
	return true
}

// One operator per process. Bound the number of expensive password checks.
func (a *authAPI) allowLogin() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for len(a.attempts) > 0 && now.Sub(a.attempts[0]) >= time.Minute {
		a.attempts = a.attempts[1:]
	}
	if len(a.attempts) >= 10 {
		return false
	}
	a.attempts = append(a.attempts, now)
	return true
}

func (a *authAPI) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string
		Remember bool
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Remember && (r.URL.Path != "/v1/auth/login" || !dashboardRequest(r)) {
		reject(w, 403)
		return
	}
	if !a.allowLogin() {
		reject(w, 429)
		return
	}
	ctx := r.Context()
	user, err := a.q.Operator(ctx, operator)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		reject(w, 503)
		return
	}
	if err != nil || len(in.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)) != nil {
		if user.ID.Valid && a.q.AuditSecurity(ctx, db.AuditSecurityParams{UserID: user.ID, Actor: "system", EventType: "login.failed", Metadata: []byte("{}")}) != nil {
			reject(w, 503)
			return
		}
		reject(w, 401)
		return
	}
	if a.desktop != nil && r.URL.Path == "/v1/desktop/enroll" {
		a.deviceSession(w, r, principal{owner: user.ID}, false)
		return
	}
	if a.q.PurgeExpired(ctx) != nil {
		reject(w, 503)
		return
	}
	if in.Remember {
		a.rememberDashboard(w, r, user.ID)
		return
	}
	token := secret("aos_s_")
	var expires pgtype.Timestamptz
	p := principal{owner: user.ID, sessionHash: digest(token)}
	err = a.change(ctx, p, "login.succeeded", func(q *db.Queries) (map[string]any, error) {
		var err error
		expires, err = q.StartSession(ctx, db.StartSessionParams{TokenHash: p.sessionHash, UserID: user.ID})
		return map[string]any{}, err
	})
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"token": token, "expires_at": expires})
}

type principal struct {
	owner       pgtype.UUID
	sessionHash []byte
}
type protectedHandler func(http.ResponseWriter, *http.Request, principal)

// An empty scope reserves the endpoint for operator sessions.
func (a *authAPI) protect(scope string, next protectedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		headers := r.Header.Values("Authorization")
		if len(headers) != 1 {
			reject(w, 401)
			return
		}
		scheme, token, _ := strings.Cut(headers[0], " ")
		browser := token == "dashboard" && dashboardRequest(r)
		if browser {
			cookie, e := r.Cookie(dashboardCookie)
			if e != nil || !strings.HasPrefix(cookie.Value, "aos_b_") {
				reject(w, 401)
				return
			}
			token = cookie.Value
		}
		if !strings.EqualFold(scheme, "Bearer") || len(token) != 49 {
			reject(w, 401)
			return
		}
		var p principal
		var err error
		switch {
		case strings.HasPrefix(token, "aos_d_"):
			if a.desktop == nil || !strings.HasPrefix(r.URL.Path, "/v1/desktop/") {
				reject(w, 403)
				return
			}
			p.sessionHash = digest(token)
			err = a.store.QueryRow(r.Context(), "SELECT user_id FROM jarvis_devices WHERE access_hash=$1 AND access_until>now()", p.sessionHash).Scan(&p.owner)
		case browser, strings.HasPrefix(token, "aos_s_"):
			p.sessionHash = digest(token)
			p.owner, err = a.q.SessionOwner(r.Context(), p.sessionHash)
		case strings.HasPrefix(token, "aos_k_"):
			var key db.ActiveKeyRow
			key, err = a.q.ActiveKey(r.Context(), digest(token))
			if err == nil && (scope == "" || !slices.Contains(key.Scopes, scope)) {
				reject(w, 403)
				return
			}
			p.owner = key.UserID
		default:
			reject(w, 401)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			reject(w, 401)
			return
		}
		if err != nil {
			reject(w, 503)
			return
		}
		next(w, r, p)
	}
}

func (a *authAPI) logout(w http.ResponseWriter, r *http.Request, p principal) {
	if a.change(r.Context(), p, "session.ended", func(q *db.Queries) (map[string]any, error) {
		return map[string]any{}, q.EndSession(r.Context(), p.sessionHash)
	}) != nil {
		reject(w, 503)
		return
	}
	if dashboardRequest(r) {
		setDashboardCookie(w, "", -1)
	}
	w.WriteHeader(204)
}

func (a *authAPI) me(w http.ResponseWriter, r *http.Request, p principal) {
	respond(w, 200, map[string]any{"user_id": p.owner})
}
