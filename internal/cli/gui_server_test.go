package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/rpc"
	"github.com/CTHua/hearth/internal/version"
)

const serverNonce = "aB1234"

func TestGUIServer(t *testing.T) {
	for _, r := range []result{run(t, "help"), run(t)} {
		r.expect(t, exitOK, "")
		if strings.Contains(r.stdout+r.stderr, "gui-server") {
			t.Fatal("hidden command in usage")
		}
	}
	for _, args := range [][]string{
		{}, {"--nonce"}, {"--nonce", ""}, {"--nonce", "not-hex"},
		{"--nonce=aa", "--nonce=bb"}, {"--nonce", serverNonce, "extra"}, {"--nonce", serverNonce, "--nonce", "abc"},
	} {
		run(t, append([]string{"gui-server"}, args...)...).expect(t, exitBad, brand.GUIServerUsage)
	}
	r := run(t, "gui-server", "--nonce", serverNonce)
	r.expect(t, exitOK, "")
	var hello rpc.Hello
	check(t, json.Unmarshal([]byte(r.stdout), &hello))
	want := rpc.Hello{
		Type: "hello", Protocol: rpc.Protocol, Nonce: serverNonce, Version: version.Current(),
		OS: runtime.GOOS, Arch: runtime.GOARCH, Home: os.Getenv("HOME"),
	}
	if hello != want || strings.Count(r.stdout, "\n") != 1 || r.stderr != "" {
		t.Fatalf("hello: %+v, stderr: %s", hello, r.stderr)
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestGUIServerProcess(t *testing.T) {
	binary := filepath.Join(t.TempDir(), brand.Name)
	build := exec.Command("go", "build", "-o", binary, "github.com/CTHua/hearth/cmd/hearth")
	build.Env = append(os.Environ(), "GOPROXY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, tc := range []struct {
		name    string
		signal  syscall.Signal
		stalled bool
		cancel  bool
	}{
		{name: "closed"},
		{name: "hangup", signal: syscall.SIGHUP},
		{name: "stalled", stalled: true},
		{name: "interrupt", signal: syscall.SIGINT, cancel: true},
		{name: "terminate", signal: syscall.SIGTERM, cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := homeWith(t, simple(t, "tools")...)
			template := t.TempDir()
			hook := filepath.Join(template, "hooks", "post-checkout")
			check(t, os.Mkdir(filepath.Dir(hook), 0o700))
			write(t, hook, `#!/bin/sh
printf 'waiting\n'
while [ ! -f "$GIT_TEMPLATE_DIR/release" ]; do
  kill -0 "$PPID" 2>/dev/null || exit 1
  sleep 0.05
done
awk 'BEGIN { for (i=0; i<12000; i++) printf "%0256d\n", i }'
`)
			check(t, os.Chmod(hook, 0o700))
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "gui-server", "--nonce", serverNonce)
			cmd.Env = append(os.Environ(), "GIT_TEMPLATE_DIR="+template, "HOME="+t.TempDir())
			in, err := cmd.StdinPipe()
			check(t, err)
			out, err := cmd.StdoutPipe()
			check(t, err)
			stderr, err := cmd.StderrPipe()
			check(t, err)
			check(t, cmd.Start())
			defer func() {
				if cmd.ProcessState == nil {
					cancel()
					cmd.Wait()
				}
			}()
			decoder := json.NewDecoder(out)
			var hello rpc.Hello
			check(t, decoder.Decode(&hello))
			if hello.Type != "hello" || hello.Nonce != serverNonce {
				t.Fatal(hello)
			}
			check(t, json.NewEncoder(in).Encode(map[string]any{"id": 1, "method": "StartClone", "params": []string{home}}))
			for {
				var msg struct {
					Event string          `json:"event"`
					Data  backend.JobLine `json:"data"`
				}
				check(t, decoder.Decode(&msg))
				if msg.Event == backend.EventJobDone {
					t.Fatal("clone exited before the hook")
				}
				if msg.Event == backend.EventJobLine && msg.Data.Text == "waiting" {
					break
				}
			}
			if dirlock.Busy(home) == nil {
				t.Fatal("clone has no directory lock")
			}
			check(t, stderr.Close())
			if tc.signal != 0 {
				check(t, cmd.Process.Signal(tc.signal))
			}
			if !tc.cancel {
				// The stalled peer keeps both pipes open without reading.
				if !tc.stalled {
					check(t, out.Close())
					check(t, in.Close())
				}
				write(t, filepath.Join(template, "release"), "")
			}
			err = cmd.Wait()
			check(t, ctx.Err())
			check(t, dirlock.Busy(home))
			entries, listErr := os.ReadDir(filepath.Join(home, "products"))
			check(t, listErr)
			if tc.cancel {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != apperr.ExitInterrupted || len(entries) != 0 {
					t.Fatalf("interrupted: %v, products: %v", err, entries)
				}
				return
			}
			check(t, err)
			if len(entries) != 1 || headRef(t, product(home, "tools")) != "refs/heads/main" {
				t.Fatalf("unfinished clone: %v", entries)
			}
		})
	}
}
