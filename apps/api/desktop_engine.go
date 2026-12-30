package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// One child per native API, with anonymous pipes only. No action queue:
// the desktop gate serializes confirmed plans before they reach this transport.
type desktopEngine struct {
	mu    sync.Mutex
	child *desktopChild
}
type desktopChild struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Reader
	exited chan struct{}
	seq    uint64
}

var nativeControls desktopEngine
var engineProtocol = errors.New("desktop helper protocol failure")
var engineRejected = errors.New("desktop helper declined control")

func startControls() (*desktopChild, error) {
	script, err := filepath.Abs("../windows/desktop-engine.ps1")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-File", script)
	cmd.Env = desktopEnvironment()
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	c := &desktopChild{cmd: cmd, input: in, output: bufio.NewReaderSize(out, 16384), exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(c.exited) }()
	return c, nil
}
func (e *desktopEngine) discard() {
	c := e.child
	e.child = nil
	if c != nil {
		_ = c.input.Close()
		_ = c.cmd.Process.Kill()
	}
}
func (e *desktopEngine) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.discard()
}
func (c *desktopChild) line(ctx context.Context) (string, error) {
	type reply struct {
		data string
		err  error
	}
	done := make(chan reply, 1)
	go func() {
		line, err := c.output.ReadSlice('\n')
		if err != nil {
			done <- reply{"", err}
			return
		}
		line = line[:len(line)-1]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		done <- reply{string(line), nil}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-done:
		return r.data, r.err
	}
}

// Only an acknowledged startup may be followed by dispatch. Never retry a
// command when the helper disappears: it may already have changed the desktop.
func (e *desktopEngine) call(ctx context.Context, kind, action, text, stamp string) ([]byte, error) {
	if len(text) > 1024 || len(action) > 64 || (stamp != "" && !pageStamp.MatchString(stamp)) {
		return nil, engineProtocol
	}
	if !e.mu.TryLock() {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for !e.mu.TryLock() {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-tick.C:
			}
		}
	}
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if e.child != nil {
		select {
		case <-e.child.exited:
			e.discard()
		default:
		}
	}
	if e.child == nil {
		c, err := startControls()
		if err != nil {
			return nil, err
		}
		e.child = c
		ready, err := c.line(ctx)
		if err != nil || ready != "READY 1" {
			e.discard()
			if err != nil {
				return nil, err
			}
			return nil, engineProtocol
		}
	}
	if kind == "warm" {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c := e.child
	c.seq++
	prefix := fmt.Sprintf("%d|", c.seq)
	encode := base64.StdEncoding.EncodeToString
	if kind != "screen" && kind != "media" {
		return nil, engineProtocol
	}
	packet := prefix + kind + "|" + encode([]byte(action)) + "|" + encode([]byte(text)) + "|" + stamp + "\n"
	if _, err := io.WriteString(c.input, packet); err != nil {
		e.discard()
		return nil, err
	}
	line, err := c.line(ctx)
	if err != nil {
		e.discard()
		return nil, err
	}
	if line == prefix+"ERR" {
		return nil, engineRejected
	}
	header := prefix + "OK|"
	if len(line) < len(header) || line[:len(header)] != header {
		e.discard()
		return nil, engineProtocol
	}
	data, err := base64.StdEncoding.DecodeString(line[len(header):])
	if err != nil || len(data) > 8192 {
		e.discard()
		return nil, engineProtocol
	}
	return data, nil
}
func (e *desktopEngine) warm() {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if _, err := e.call(ctx, "warm", "", "", ""); err != nil {
		log.Printf("Desktop helper startup failed: %v", err)
	} else {
		log.Print("Desktop controls ready")
	}
}
