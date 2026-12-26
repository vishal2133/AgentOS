package connected

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var ErrConnect = errors.New("account connection unavailable")

const Redirect = "http://127.0.0.1:18763/callback"

type provider struct{ auth, token, scope string }

var services = map[string]provider{
	"calendarwrite": {"https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://www.googleapis.com/auth/calendar.events.owned"},
	"calendar":      {"https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://www.googleapis.com/auth/calendar.events.readonly"},
	"youtube":       {"https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://www.googleapis.com/auth/youtube.readonly"},
	"spotify":       {"https://accounts.spotify.com/authorize", "https://accounts.spotify.com/api/token", "playlist-read-private playlist-read-collaborative user-modify-playback-state user-read-playback-state"},
}

type credential struct{ ID, Secret, Refresh string }
type flow struct {
	service         string
	c               credential
	verifier, state string
}

func random() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func Begin(service, id, secret string) (*flow, string, error) {
	p, ok := services[service]
	if !ok || id == "" {
		return nil, "", ErrConnect
	}
	f := &flow{service, credential{ID: id, Secret: secret}, random(), random()}
	sum := sha256.Sum256([]byte(f.verifier))
	q := url.Values{"client_id": {id}, "response_type": {"code"}, "scope": {p.scope}, "redirect_uri": {Redirect}, "state": {f.state}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}
	if service != "spotify" {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	return f, p.auth + "?" + q.Encode(), nil
}
func (f *flow) Valid(state string) bool { return state == f.state }
func (f *flow) Finish(ctx context.Context, code string) error {
	_, err := exchange(ctx, f.service, f.c, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {Redirect}, "code_verifier": {f.verifier}})
	return err
}
func path(service string) (string, error) {
	dir := os.Getenv("LOCALAPPDATA")
	if _, ok := services[service]; !ok || !filepath.IsAbs(dir) {
		return "", ErrConnect
	}
	return filepath.Join(dir, "AgentOS", "Jarvis", service+".dpapi"), nil
}
func Disconnect(service string) error {
	file, e := path(service)
	if e != nil {
		return e
	}
	return os.Remove(file)
}
func save(service string, c credential) error {
	file, e := path(service)
	if e != nil {
		return e
	}
	data, _ := json.Marshal(c)
	blob, e := protect(data, true)
	if e != nil {
		return e
	}
	dir := filepath.Dir(file)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(dir, "oauth-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(blob)
	closed := tmp.Close()
	if e != nil || closed != nil {
		return ErrConnect
	}
	return os.Rename(tmp.Name(), file)
}

var client = &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func exchange(ctx context.Context, service string, c credential, form url.Values) (string, error) {
	form.Set("client_id", c.ID)
	if c.Secret != "" {
		form.Set("client_secret", c.Secret)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", services[service].token, strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrConnect
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return "", ErrConnect
	}
	defer res.Body.Close()
	var reply struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&reply) != nil || reply.Access == "" {
		return "", ErrConnect
	}
	if reply.Refresh != "" && reply.Refresh != c.Refresh {
		c.Refresh = reply.Refresh
		if save(service, c) != nil {
			return "", ErrConnect
		}
	}
	if c.Refresh == "" {
		return "", ErrConnect
	}
	return reply.Access, nil
}

var refresh sync.Mutex

func Token(ctx context.Context, service string) (string, error) {
	refresh.Lock()
	defer refresh.Unlock()
	file, e := path(service)
	if e != nil {
		return "", e
	}
	blob, e := os.ReadFile(file)
	if e != nil {
		return "", e
	}
	data, e := protect(blob, false)
	if e != nil {
		return "", ErrConnect
	}
	var c credential
	if json.Unmarshal(data, &c) != nil || c.Refresh == "" {
		return "", ErrConnect
	}
	return exchange(ctx, service, c, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Refresh}})
}
