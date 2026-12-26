package main

import (
	"agentos.local/api/internal/connected"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"time"
)

func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "Connection failed. Check the app settings, consent, network and callback port. No credentials were printed.")
		os.Exit(1)
	}
}
func run() error {
	service := os.Getenv("JARVIS_SERVICE")
	if os.Getenv("JARVIS_DISCONNECT") == "1" {
		return connected.Disconnect(service)
	}
	id := os.Getenv("JARVIS_CLIENT_ID")
	secret := ""
	if service != "spotify" {
		var g struct {
			Installed struct {
				ID     string `json:"client_id"`
				Secret string `json:"client_secret"`
			}
		}
		raw, e := os.ReadFile(os.Getenv("JARVIS_CLIENT_FILE"))
		if e != nil || json.Unmarshal(raw, &g) != nil || g.Installed.Secret == "" {
			return connected.ErrConnect
		}
		id, secret = g.Installed.ID, g.Installed.Secret
	}
	f, auth, e := connected.Begin(service, id, secret)
	if e != nil {
		return e
	}
	listener, e := net.Listen("tcp", "127.0.0.1:18763")
	if e != nil {
		return e
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	codes := make(chan string, 1)
	srv := http.Server{ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8192, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || r.Host != "127.0.0.1:18763" || r.URL.Path != "/callback" || !f.Valid(q.Get("state")) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		fmt.Fprint(w, "Return to Jarvis setup in PowerShell to check connection status. You can close this tab.")
		select {
		case codes <- q.Get("code"):
		default:
		}
	})}
	go srv.Serve(listener)
	defer srv.Close()
	cmd := exec.Command(`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`, auth)
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "USERPROFILE=" + os.Getenv("USERPROFILE"), "LOCALAPPDATA=" + os.Getenv("LOCALAPPDATA"), "TEMP=" + os.TempDir()}
	if e = cmd.Start(); e != nil {
		return e
	}
	cmd.Process.Release()
	fmt.Println("Approve access in Brave within three minutes.")
	select {
	case code := <-codes:
		if code == "" {
			return connected.ErrConnect
		}
		if e = f.Finish(ctx, code); e != nil {
			return e
		}
		fmt.Println("Connected", service)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
