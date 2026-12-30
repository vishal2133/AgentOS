package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestEngineGuards(t *testing.T) {
	var e desktopEngine
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := e.call(ctx, "media", "pause", "", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := e.call(t.Context(), "screen", "describe", "", "invalid"); err == nil || e.child != nil {
		t.Fatal("invalid stamp")
	}
	if _, err := controlMedia(t.Context(), "volume 120"); err == nil {
		t.Fatal("invalid volume")
	}
}

func TestWindowsEngine(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("TEST_WINDOWS_ENGINE") != "1" {
		t.Skip("interactive Windows session required")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	var e desktopEngine
	defer e.close()
	probe := func() {
		out, err := e.call(ctx, "media", "probe", "", "")
		if err != nil || string(out) != "done" {
			t.Fatal("read-only media probe", err)
		}
	}
	e.mu.Lock()
	short, stop := context.WithTimeout(ctx, 20*time.Millisecond)
	_, err := e.call(short, "media", "probe", "", "")
	stop()
	e.mu.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) || e.child != nil {
		t.Fatal("expired while waiting")
	}
	var cold, warm []time.Duration
	for i := 0; i < 5; i++ {
		start := time.Now()
		cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-File", "../windows/media.ps1", "probe")
		cmd.Env = desktopEnvironment()
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		cold = append(cold, time.Since(start))
	}
	start := time.Now()
	probe()
	t.Log("initial helper and probe", time.Since(start))
	child := e.child
	for i := 0; i < 30; i++ {
		start := time.Now()
		probe()
		warm = append(warm, time.Since(start))
		if child != e.child {
			t.Fatal("lost process reuse")
		}
	}
	slices.Sort(cold)
	slices.Sort(warm)
	t.Log("one-shot median (5)", cold[2], "persistent median (30)", warm[14], "persistent p95", warm[28])
	if _, err := e.call(ctx, "media", "unknown", "", ""); !errors.Is(err, engineRejected) {
		t.Fatal("unexpected rejection", err)
	}
	probe()
	if e.child != child {
		t.Fatal("ordinary failure restarted process")
	}
	child.input.Close()
	select {
	case <-child.exited:
	case <-time.After(5 * time.Second):
		t.Fatal("helper survived pipe closure")
	}
	probe()
	if e.child == child {
		t.Fatal("failed to replace closed helper")
	}
}
