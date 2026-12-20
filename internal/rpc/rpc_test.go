package rpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/rpc"
	"github.com/CTHua/hearth/internal/store"
)

const (
	nonce   = "00cafe"
	timeout = 30 * time.Second
	url     = "https://git.example.invalid/acme/tools.git"
)

func TestMain(m *testing.M) {
	gittest.Main(m)
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(timeout):
		t.Fatal("timed out waiting for RPC")
		var zero T
		return zero
	}
}

func setup(t *testing.T) *backend.Backend {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv(brand.HomeEnv, t.TempDir())
	t.Chdir(t.TempDir())
	b, err := backend.New(filepath.Join(t.TempDir(), "recent.json"))
	check(t, err)
	return b
}

func pipes(t *testing.T, b *backend.Backend) (*io.PipeReader, *io.PipeWriter) {
	t.Helper()
	in, send := io.Pipe()
	read, out := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- rpc.Serve(t.Context(), b, in, out, nonce)
		out.Close()
		in.Close()
	}()
	t.Cleanup(func() {
		send.Close()
		read.Close()
		if err := receive(t, done); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})
	return read, send
}

func connect(t *testing.T, b *backend.Backend, emit func(string, any)) *rpc.Client {
	t.Helper()
	read, send := pipes(t, b)
	client, err := rpc.NewClient(read, send, nonce, emit)
	check(t, err)
	return client
}

func call(t *testing.T, c *rpc.Client, method string, result any, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	check(t, c.Call(ctx, method, result, args...))
}

func compare(t *testing.T, c *rpc.Client, method string, local any, args ...any) {
	t.Helper()
	want, err := json.Marshal(local)
	check(t, err)
	var got json.RawMessage
	call(t, c, method, &got, args...)
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: remote %s, local %s", method, got, want)
	}
}

func TestBackendMethods(t *testing.T) {
	local := setup(t)
	remote, err := backend.New(filepath.Join(t.TempDir(), "recent.json"))
	check(t, err)
	c := connect(t, remote, nil)
	typ := reflect.TypeOf(local)
	var names []string
	for i := range typ.NumMethod() {
		name := typ.Method(i).Name
		if name != "SetEmitter" && name != "Shutdown" {
			names = append(names, name)
		}
	}
	if !slices.Equal(names, rpc.Methods()) {
		t.Fatalf("backend %v, registered %v", names, rpc.Methods())
	}
	root := t.TempDir()
	check(t, config.WriteTeam(root, config.NewTeam()))
	for _, name := range names {
		fn := reflect.ValueOf(local).MethodByName(name)
		var args []reflect.Value
		var params []any
		for i := range fn.Type().NumIn() {
			kind := fn.Type().In(i)
			if kind == reflect.TypeFor[context.Context]() {
				args = append(args, reflect.ValueOf(t.Context()))
				continue
			}
			value := reflect.Zero(kind)
			if len(params) == 0 && kind.Kind() == reflect.String {
				value = reflect.ValueOf(root)
			}
			args = append(args, value)
			params = append(params, value.Interface())
		}
		result := fn.Call(args)[0].Interface()
		backend.WaitJobs(local)
		compare(t, c, name, result, params...)
		backend.WaitJobs(remote)
	}
}

func TestSavedAndLocked(t *testing.T) {
	b := setup(t)
	c := connect(t, b, nil)
	root := t.TempDir()
	check(t, config.WriteTeam(root, config.NewTeam()))
	_, err := dirlock.With(root, func() (bool, error) {
		result := b.SetProtocol(t.Context(), root, "ssh")
		if result.Error == nil || result.Error.Category != "locked" {
			t.Fatal(result)
		}
		compare(t, c, "SetProtocol", result, root, "ssh")
		return true, nil
	})
	check(t, err)

	// The catalog save succeeds but refreshing the symlinked store fails.
	file, err := config.MachineFile()
	check(t, err)
	check(t, os.Symlink(t.TempDir(), filepath.Join(filepath.Dir(file), store.Dir)))
	m := config.Machine{Version: 1, Skills: []config.Skill{{Name: "tools", URL: url, Subdir: "tools", Commit: strings.Repeat("a", 40)}}}
	check(t, m.Save(file))
	result := b.RemoveCatalogSkill(t.Context(), "tools")
	if !result.Saved || result.Error == nil {
		t.Fatal(result)
	}
	check(t, m.Save(file))
	compare(t, c, "RemoveCatalogSkill", result, "tools")
}

func category(t *testing.T, err error, want apperr.Category) {
	t.Helper()
	var problem *apperr.Error
	if !errors.As(err, &problem) || problem.Category != want {
		t.Fatalf("got %v, want %s", err, want)
	}
}

func TestHandshake(t *testing.T) {
	h := rpc.Hello{Type: "hello", Nonce: nonce, Protocol: rpc.Protocol, Version: "3.2.1", OS: "linux", Arch: "amd64", Home: "/home/user"}
	line, err := json.Marshal(h)
	check(t, err)
	good := string(line) + "\n"
	noise := "welcome\n" + strings.Replace(good, nonce, "deadbeef", 1)
	c, err := rpc.NewClient(strings.NewReader(noise+good), io.Discard, nonce, nil)
	check(t, err)
	if c.Hello != h {
		t.Fatal(c.Hello)
	}
	for _, input := range []string{noise, strings.Repeat("x", 64<<10), strings.Repeat("a\n", 32<<10) + good} {
		_, err := rpc.NewClient(strings.NewReader(input), io.Discard, nonce, nil)
		category(t, err, rpc.HandshakeError)
	}
	// An open peer that stops just short of the limit without a newline.
	read, write := io.Pipe()
	defer write.Close()
	go func() { _, _ = io.WriteString(write, "x\n"+strings.Repeat("a", 64<<10-2)) }()
	failed := make(chan error, 1)
	go func() {
		_, err := rpc.NewClient(read, io.Discard, nonce, nil)
		failed <- err
	}()
	select {
	case err := <-failed:
		category(t, err, rpc.HandshakeError)
	case <-time.After(timeout):
		t.Fatal("handshake kept waiting past 64 KiB")
	}
	h.Protocol = 999
	line, err = json.Marshal(h)
	check(t, err)
	_, err = rpc.NewClient(bytes.NewReader(append(line, '\n')), io.Discard, nonce, nil)
	category(t, err, apperr.Version)
	if !strings.Contains(err.Error(), "local 1 (dev)") || !strings.Contains(err.Error(), "remote 999 (3.2.1)") {
		t.Fatal(err)
	}
}

func TestProtocolErrorsKeepConnection(t *testing.T) {
	c := connect(t, setup(t), nil)
	for _, tc := range []struct {
		method string
		args   []any
	}{
		{"Shutdown", nil}, {"Unknown", nil}, {"CancelJob", []any{"id"}},
		{"ReadFolder", nil}, {"RemoveRecent", []any{nil}}, {"JobState", []any{false}},
	} {
		var result json.RawMessage
		err := c.Call(t.Context(), tc.method, &result, tc.args...)
		category(t, err, rpc.ProtocolError)
	}
	var state backend.JobState
	call(t, c, "JobState", &state)
}

func TestClientConcurrentCallsAndCancellation(t *testing.T) {
	b := setup(t)
	read, send := pipes(t, b)
	// Observe the actual client requests without changing their order.
	tap, copyTo := io.Pipe()
	defer tap.Close()
	defer copyTo.Close()
	c, err := rpc.NewClient(read, io.MultiWriter(copyTo, send), nonce, nil)
	check(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	first := make(chan error, 1)
	go func() {
		var state backend.JobState
		first <- c.Call(ctx, "JobState", &state)
	}()
	// Read just one byte. The call has reached the writer, but the
	// request cannot get to the server until we unblock the pipe.
	var prefix [1]byte
	_, err = io.ReadFull(tap, prefix[:])
	check(t, err)
	cancel()
	if err := receive(t, first); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(io.MultiReader(bytes.NewReader(prefix[:]), tap))
	var request struct {
		ID uint64
	}
	var cancellation struct {
		Cancel uint64
	}
	check(t, decoder.Decode(&request))
	check(t, decoder.Decode(&cancellation))
	if cancellation.Cancel == 0 || cancellation.Cancel != request.ID {
		t.Fatalf("cancelled %d, want %d", cancellation.Cancel, request.ID)
	}
	go io.Copy(io.Discard, tap)

	results := make(chan error, 2)
	go func() {
		var folders backend.Result[backend.FolderList]
		results <- c.Call(t.Context(), "ListFolders", &folders)
	}()
	go func() {
		var cancelled bool
		results <- c.Call(t.Context(), "CancelJob", &cancelled, uint64(1))
	}()
	check(t, receive(t, results))
	check(t, receive(t, results))
}
