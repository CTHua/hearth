package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CTHua/hearth/gui/remote"
	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
)

var binary []byte

func TestMain(m *testing.M) {
	// gittest.Main exits the process. Remove the build directory before
	// handing it control and install the binary only in tests that need it.
	dir, err := os.MkdirTemp("", "gui-test-")
	if err != nil {
		panic(err)
	}
	path := filepath.Join(dir, brand.Name)
	build := exec.Command("go", "build", "-o", path, "github.com/CTHua/hearth/cmd/hearth")
	build.Dir = ".."
	build.Env = append(os.Environ(), "GOPROXY=off")
	out, err := build.CombinedOutput()
	if err == nil {
		binary, err = os.ReadFile(path)
	}
	os.RemoveAll(dir)
	if err != nil {
		panic(fmt.Sprintf("build: %v\n%s", err, out))
	}
	gittest.Main(m)
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func data[T any](t *testing.T, result backend.Result[T]) T {
	t.Helper()
	if result.Error != nil || result.Data == nil {
		t.Fatalf("unexpected response: %+v", result.Error)
	}
	return *result.Data
}

func problem[T any](t *testing.T, result backend.Result[T], category string) string {
	t.Helper()
	if result.Error == nil || result.Error.Category != category {
		t.Fatalf("expected %s, got %+v", category, result.Error)
	}
	return result.Error.Message
}

func write(t *testing.T, path, content string) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(path), 0o700))
	check(t, os.WriteFile(path, []byte(content), 0o700))
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	check(t, err)
	return string(b)
}

type desktop struct {
	*DesktopService
	home     string
	events   chan any
	shutdown func()
}

const sshHeader = `#!/bin/sh
set -eu
printf '%s\0' "$@" > "$HOME/args"
while [ "$1" != "--" ]; do shift; done
target=$2
command=$3
nonce=${command##* }
echo $$ > "$HOME/pid"
`

const hello = `printf '{"type":"hello","protocol":1,"nonce":"%s","version":"1","os":"linux","arch":"arm64","home":"/home"}\n' "$nonce"
`

func setup(t *testing.T, script string) desktop {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv(brand.HomeEnv, filepath.Join(home, "machine"))
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	write(t, filepath.Join(home, "ssh"), sshHeader+script)
	b, err := backend.New(filepath.Join(home, "local.json"))
	check(t, err)
	events := make(chan any, 100)
	service, shutdown := NewDesktopService(b, func(name string, payload any) {
		events <- payload
	})
	t.Cleanup(shutdown)
	data(t, service.SaveHost(remote.Host{Target: "dev"}))
	return desktop{service, home, events, shutdown}
}

func (d desktop) connect(t *testing.T) remote.State {
	t.Helper()
	state := data(t, d.SwitchHost(t.Context(), "dev"))
	if state.Target != "dev" || state.Status != "connected" {
		t.Fatal(state)
	}
	return state
}

func next[T any](t *testing.T, d desktop) T {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-d.events:
			if v, ok := event.(T); ok {
				return v
			}
		case <-deadline:
			t.Fatal("missing event")
		}
	}
}

func TestHostList(t *testing.T) {
	d := setup(t, "exit 1")
	for _, target := range []string{"", "-X", "a b", "a\n", "a\t", "x\x00", "a\u2003b", "a\x7f"} {
		problem(t, d.SaveHost(remote.Host{Target: target}), "usage")
	}
	problem(t, d.SaveHost(remote.Host{Target: "dev", Path: "relative"}), "usage")
	base, err := os.UserConfigDir()
	check(t, err)
	dir := filepath.Join(base, brand.Name)
	info, err := os.Stat(dir)
	check(t, err)
	if info.Mode().Perm() != 0o700 {
		t.Fatal(info.Mode())
	}
	path := filepath.Join(dir, "gui-hosts.json")
	before, err := os.Stat(path)
	check(t, err)
	data(t, d.SaveHost(remote.Host{Target: "user@10.0.0.1"}))
	after, err := os.Stat(path)
	check(t, err)
	if os.SameFile(before, after) || after.Mode().Perm() != 0o600 {
		t.Fatal("expected private atomic replacement")
	}
	want := []remote.Host{{Target: "dev", Path: "/bin/tool"}, {Target: "user@10.0.0.1"}}
	data(t, d.SaveHost(want[0]))
	if got := data(t, d.ListHosts()); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	if got := data(t, d.DeleteHost("dev")); !slices.Equal(got, want[1:]) {
		t.Fatal(got)
	}
}

func TestSuggestions(t *testing.T) {
	d := setup(t, "exit 1")
	dir := filepath.Join(d.home, ".ssh")
	write(t, filepath.Join(dir, "config"), `Host dev *.invalid !skip q? foo!bar # comment
Include = conf.d/* "~/with spaces"
HOST=last
`)
	write(t, filepath.Join(dir, "conf.d", "a"), "host dev first\nInclude config\n")
	write(t, filepath.Join(dir, "conf.d", "b"), "Host second\n")
	write(t, filepath.Join(d.home, "with spaces"), "Host third\n")
	got := data(t, d.SuggestHosts())
	if !slices.Equal(got, []string{"dev", "first", "second", "third", "last"}) {
		t.Fatal(got)
	}
}

func TestRemoteCommand(t *testing.T) {
	for _, mode := range []string{"login", "fallback", "relative", "override"} {
		t.Run(mode, func(t *testing.T) {
			d := setup(t, `exec /bin/sh -c "exec $command"`)
			login := filepath.Join(d.home, "login")
			t.Setenv("SHELL", login)
			t.Setenv("MODE", mode)
			t.Setenv("NAME", brand.Name)
			write(t, login, `#!/bin/sh
echo invoked > "$HOME/login-ran"
[ "$1" = -lc ] && [ "$2" = "command -v $NAME" ] || exit 1
case "$MODE" in
login) echo noise; echo "$HOME/from shell" ;;
relative) echo relative ;;
esac
`)
			override := filepath.Join(d.home, "it's a $tool")
			if mode == "override" {
				data(t, d.SaveHost(remote.Host{Target: "dev", Path: override}))
			}
			local := filepath.Join(d.home, ".local", "bin", brand.Name)
			loginBin := filepath.Join(d.home, "from shell")
			for _, path := range []string{local, loginBin, override} {
				write(t, path, "#!/bin/sh\n"+`echo "$$:$0:$1:$2" > "$HOME/ran"
nonce=$3
`+hello+"cat >/dev/null\n")
			}
			d.connect(t)
			args := strings.Split(strings.TrimSuffix(read(t, filepath.Join(d.home, "args")), "\x00"), "\x00")
			want := strings.Fields("-T -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ConnectTimeout=10 -o ServerAliveInterval=15 -o ServerAliveCountMax=3 -o ClearAllForwardings=yes -- dev")
			cmd := args[len(args)-1]
			if !slices.Equal(args[:len(args)-1], want) || !strings.HasPrefix(cmd, "/bin/sh -c ") {
				t.Fatal(args)
			}
			expected := local
			switch mode {
			case "override":
				expected = override
				if _, err := os.Stat(filepath.Join(d.home, "login-ran")); !os.IsNotExist(err) {
					t.Fatal("override invoked login shell")
				}
			case "login":
				expected = loginBin
			default:
				if !strings.Contains(cmd, "$HOME/.local/bin/"+brand.Name+`" /opt/homebrew/bin/`+brand.Name+" /usr/local/bin/"+brand.Name) {
					t.Fatal(cmd)
				}
			}
			pid := strings.TrimSpace(read(t, filepath.Join(d.home, "pid")))
			if got := read(t, filepath.Join(d.home, "ran")); got != pid+":"+expected+":gui-server:--nonce\n" {
				t.Fatal(got)
			}
		})
	}
}

func TestRemoteSync(t *testing.T) {
	d := setup(t, `exec "$CLI" gui-server --nonce "$nonce"`)
	path := filepath.Join(d.home, brand.Name)
	check(t, os.WriteFile(path, binary, 0o700))
	t.Setenv("CLI", path)
	root := filepath.Join(d.home, "repo")
	check(t, os.Mkdir(root, 0o700))
	gittest.Git(t, root, "init")
	check(t, config.WriteTeam(root, config.NewTeam()))
	check(t, config.WritePersonal(root, config.Personal{
		SchemaVersion: config.PersonalSchemaVersion, Protocol: "https", Agents: []string{config.AgentClaude},
	}))
	if data(t, d.HostState()).Status != "local" || data(t, d.JobState()).Running {
		t.Fatal("unexpected initial state")
	}
	state := d.connect(t)
	problem(t, d.PickFolder(), "usage")
	if state.Home != d.home {
		t.Fatal(state)
	}
	snap := data(t, d.OpenFolder(t.Context(), "~/repo"))
	if snap.Home == nil {
		t.Fatal(snap)
	}
	start := data(t, d.StartSyncHome(snap.Root, nil))
	done := next[remote.JobDone](t, d)
	if done.JobID != start.JobID || done.Status != "ok" || done.Sequence != state.Sequence || done.Host != "dev" {
		t.Fatalf("%+v", done)
	}
	if data(t, d.JobState()).Running || data(t, d.CancelJob(start.JobID)) {
		t.Fatal("job still running")
	}
	data(t, d.SwitchHost(t.Context(), ""))
	if data(t, d.JobState()).JobID != 0 || len(data(t, d.ListFolders(t.Context())).Folders) != 0 {
		t.Fatal("remote history leaked into local session")
	}
}

func TestConnectionFailures(t *testing.T) {
	d := setup(t, `if [ "$target" = dev ]; then
`+hello+`cat >/dev/null
exit 0
fi
echo prefix >&2
echo "$DETAIL" >&2
if [ "$target" = silent ]; then exec sleep 60; fi
exit 1`)
	state := d.connect(t)
	for _, tc := range []struct{ target, detail, hint string }{
		{"key", "Host key verification failed.", "Verify the host key"},
		{"auth", "Permission denied (publickey,password).", "passwordless SSH"},
		{"missing", brand.Name + " not found", "absolute path"},
		{"old", "unknown command gui-server", "Update the remote CLI"},
		{"timeout", "Connection timed out", "network"},
		{"silent", "starting shell", "login shell"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			t.Setenv("DETAIL", tc.detail)
			data(t, d.SaveHost(remote.Host{Target: tc.target}))
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			msg := problem(t, d.SwitchHost(ctx, tc.target), "ssh")
			if !strings.Contains(msg, "prefix | "+tc.detail) || !strings.Contains(msg, tc.hint) || data(t, d.HostState()) != state {
				t.Fatal(msg, data(t, d.HostState()))
			}
		})
	}
}

func (d desktop) waitFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(d.home, name)
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return string(b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("missing " + path)
	return ""
}

func (d desktop) kill(t *testing.T) {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(read(t, filepath.Join(d.home, "pid"))))
	check(t, err)
	process, err := os.FindProcess(pid)
	check(t, err)
	check(t, process.Kill())
}

func (d desktop) assertLocked(t *testing.T) {
	t.Helper()
	problem(t, d.SwitchHost(t.Context(), ""), "locked")
	problem(t, d.DeleteHost("dev"), "locked")
	problem(t, d.SaveHost(remote.Host{Target: "dev", Path: "/new"}), "locked")
	problem(t, d.Reconnect(t.Context()), "locked")
	if data(t, d.HostState()).Status != "connected" {
		t.Fatal("dropped connection")
	}
}

func TestLostWrite(t *testing.T) {
	d := setup(t, hello+`while IFS= read -r req; do echo "$req" >> "$HOME/writes"; done`)
	d.connect(t)
	result := make(chan backend.Result[backend.FolderSnapshot], 1)
	go func() {
		result <- d.SetAgent(t.Context(), "/repo", "claude", true)
	}()
	d.waitFile(t, "writes")
	d.assertLocked(t)
	d.kill(t)
	msg := problem(t, <-result, "outcome-unknown")
	if !strings.Contains(msg, "may have been saved") {
		t.Fatal(msg)
	}
	data(t, d.Reconnect(t.Context()))
	var req struct {
		Method string
		Params []any
	}
	check(t, json.Unmarshal([]byte(read(t, filepath.Join(d.home, "writes"))), &req))
	if req.Method != "SetAgent" || req.Params[0] != "/repo" {
		t.Fatal(req)
	}
}

const startJob = `IFS= read -r start
echo '{"id":1,"result":{"data":{"jobId":1}}}'
`

func TestJobDisconnect(t *testing.T) {
	d := setup(t, hello+startJob+`IFS= read -r req
echo "$req" > "$HOME/read"
exec sleep 60`)
	state := d.connect(t)
	data(t, d.StartSyncHome("/repo", nil))
	d.assertLocked(t)
	pending := make(chan backend.Result[backend.JobState], 1)
	go func() { pending <- d.JobState() }()
	d.waitFile(t, "read")
	d.kill(t)
	problem(t, <-pending, "disconnected")
	done := next[remote.JobDone](t, d)
	if done.JobID != 1 || done.Status != "disconnected" || done.Kind != "sync-home" || done.Path != "/repo" || done.Problem == nil || done.Problem.Category != "outcome-unknown" {
		t.Fatal(done)
	}
	lost := next[remote.State](t, d)
	if lost.Status != "disconnected" || lost.Sequence != state.Sequence {
		t.Fatal(lost)
	}
	problem(t, d.CancelJob(1), "disconnected")
	again := data(t, d.Reconnect(t.Context()))
	if again.Sequence <= lost.Sequence || again.Status != "connected" {
		t.Fatal(again)
	}
	if starting := next[remote.State](t, d); starting.ConnectingTo != "dev" || starting.Sequence != lost.Sequence {
		t.Fatal(starting)
	}
	if local := data(t, d.SwitchHost(t.Context(), "")); local.Status != "local" {
		t.Fatal(local)
	}
	for len(d.events) > 0 {
		if event := <-d.events; event.(remote.State).Status == "disconnected" {
			t.Fatal(event)
		}
	}
}

func TestEarlyDoneAndLateEvents(t *testing.T) {
	d := setup(t, hello+`IFS= read -r start
echo '{"event":"job:done","data":{"jobId":1,"status":"ok"}}'
echo '{"id":1,"result":{"data":{"jobId":1}}}'
cat >/dev/null
echo '{"event":"job:done","data":{"jobId":2,"status":"ok"}}'
echo late >> "$HOME/late"
`)
	d.connect(t)
	data(t, d.StartClone("/repo"))
	next[remote.JobDone](t, d)
	data(t, d.Reconnect(t.Context()))
	d.waitFile(t, "late")
	data(t, d.SwitchHost(t.Context(), ""))
	for len(d.events) > 0 {
		if _, ok := (<-d.events).(remote.State); !ok {
			t.Fatal("old job was delivered")
		}
	}
}

func TestShutdown(t *testing.T) {
	for _, mode := range []string{"done", "stalled"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("MODE", mode)
			d := setup(t, hello+startJob+`IFS= read -r cancel
echo "$cancel" > "$HOME/cancel"
echo '{"id":2,"result":true}'
if [ "$MODE" = done ]; then
  sleep 0.1
  echo '{"event":"job:done","data":{"jobId":1,"status":"interrupted"}}'
fi
cat >/dev/null
echo eof > "$HOME/eof"
if [ "$MODE" = stalled ]; then exec sleep 60; fi
`)
			d.connect(t)
			data(t, d.StartClone("/repo"))
			started := time.Now()
			stopped := make(chan struct{})
			go func() {
				d.shutdown()
				close(stopped)
			}()
			select {
			case <-stopped:
			case <-time.After(20 * time.Second):
				d.kill(t)
				t.Fatal("shutdown blocked")
			}
			elapsed := time.Since(started)
			var req struct {
				Method string
				Params []uint64
			}
			check(t, json.Unmarshal([]byte(read(t, filepath.Join(d.home, "cancel"))), &req))
			if req.Method != "CancelJob" || !slices.Equal(req.Params, []uint64{1}) || d.waitFile(t, "eof") != "eof\n" {
				t.Fatal(req)
			}
			if mode == "done" {
				if next[remote.JobDone](t, d).Status != "interrupted" || elapsed > 3*time.Second {
					t.Fatal(elapsed)
				}
			} else if elapsed < 15*time.Second {
				t.Fatal(elapsed)
			}
		})
	}
}

func TestShutdownDuringHandshake(t *testing.T) {
	d := setup(t, "exec sleep 60")
	result := make(chan backend.Result[remote.State], 1)
	go func() {
		result <- d.SwitchHost(t.Context(), "dev")
	}()
	d.waitFile(t, "pid")
	d.shutdown()
	select {
	case reply := <-result:
		if reply.Error == nil {
			t.Fatal("connected after shutdown")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handshake still waiting")
	}
}

func TestInheritedOutput(t *testing.T) {
	// An SSH helper keeps stdout open after ssh has already exited.
	d := setup(t, hello+`IFS= read -r req
sleep 4 2>/dev/null &
exit 1`)
	d.connect(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	problem(t, d.ReadMachine(ctx), "disconnected")
}
