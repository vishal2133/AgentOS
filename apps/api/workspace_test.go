package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspacePlan(t *testing.T) {
	home := t.TempDir()
	var calls []string
	g := desktopGate{home: home, launch: func(a desktopAction) error { calls = append(calls, a.App); return nil }}
	audit := func(ctx context.Context, kind string, index int) error { return nil }
	run := func(s string) []stepReport {
		t.Helper()
		steps, ok := parsePlan(s)
		if !ok {
			t.Fatalf("invalid plan %q", s)
		}
		return g.execute(t.Context(), steps, audit)
	}
	result := run("Create folder Study then create note Study/Plan saying Review Go then copy file Study/Plan to Backup.md then read file Backup.md then open Calculator")
	if len(result) != 5 || result[3].Output != "Review Go" || len(calls) != 1 || calls[0] != "Calculator" {
		t.Fatalf("wrong results %#v", result)
	}
	result = run("List files in Study\ncreate note Backup.md saying Changed then open Notepad")
	if len(result) != 2 || result[0].Output != "Plan.txt" || result[1].Status != "failed" || len(calls) != 1 {
		t.Fatalf("expected stop at collision %#v", result)
	}
	if got := run("read note Backup.md")[0].Output; got != "Review Go" {
		t.Fatal("overwrite")
	}
	if got := run("copy file Backup.md to Study/Plan.txt")[0].Status; got != "failed" {
		t.Fatal("overwrote copy")
	}
	if got := run("read file Missing then open Chrome"); len(got) != 1 || got[0].Status != "failed" {
		t.Fatal("missing file")
	}
	if err := os.WriteFile(filepath.Join(home, workspaceName, "Big.txt"), make([]byte, maxNote+1), 0600); err != nil {
		t.Fatal(err)
	}
	if run("read file Big.txt")[0].Status != "failed" {
		t.Fatal("large read")
	}
	got := run("Hey Jarvis, create a note called Goals in Study saying Finish tests. Then read note Goals in Study.")
	if len(got) != 2 || got[1].Output != "Finish tests." {
		t.Fatal(got)
	}
	if err := os.Link(filepath.Join(home, workspaceName, "Backup.md"), filepath.Join(home, "Outside.md")); err != nil {
		t.Fatal(err)
	}
	if run("read file Backup.md")[0].Status != "failed" {
		t.Fatal("hard link read")
	}
}
func TestWorkspaceReject(t *testing.T) {
	for _, input := range []string{"create folder ..", "read file ../private.txt", "read note /secret.txt", "copy file a to C:/x", "create note a.exe", "read file a.txt:stream", "create folder a/b", "create file a/b/c", "open Chrome then delete file a", "list files\n\nopen Calculator", strings.Repeat("list files then ", 5) + "list files", "create note X saying " + strings.Repeat("X", 241)} {
		if steps, ok := parsePlan(input); ok || steps != nil {
			t.Errorf("accepted %q", input)
		}
	}
}
func TestWorkspaceAuditStop(t *testing.T) {
	home := t.TempDir()
	g := desktopGate{home: home}
	steps, _ := parsePlan("create file One then create file Two")
	for _, failure := range []string{"desktop.approved", "desktop.completed"} {
		reports := g.execute(t.Context(), steps, func(ctx context.Context, kind string, index int) error {
			if kind == failure {
				return os.ErrPermission
			}
			return nil
		})
		if len(reports) != 1 || reports[0].Status == "completed" {
			t.Fatal(reports)
		}
		if _, err := os.Stat(filepath.Join(home, workspaceName, "Two.txt")); !os.IsNotExist(err) {
			t.Fatal("executed after audit failure")
		}
		if failure == "desktop.approved" {
			if _, err := os.Stat(filepath.Join(home, workspaceName)); !os.IsNotExist(err) {
				t.Fatal("created before approval")
			}
		}
	}
}
func TestWorkspaceLinks(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(home, workspaceName)); err != nil {
		t.Skip("symlinks unavailable", err)
	}
	step, _ := parseStep("create file Escape")
	if _, err := fileStep(home, step); err == nil {
		t.Fatal("followed workspace link")
	}
	if _, err := os.Stat(filepath.Join(outside, "Escape.txt")); !os.IsNotExist(err) {
		t.Fatal("escaped")
	}
}
