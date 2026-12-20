package rpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/rpc"
)

func cloneFixture(t *testing.T, hook string) string {
	t.Helper()
	root := t.TempDir()
	gittest.Git(t, root, "init")
	team := config.NewTeam()
	team.Repos = []config.Repo{{Name: "tools", URL: url, Branch: "main", Path: "products/tools"}}
	check(t, config.WriteTeam(root, team))
	check(t, config.WritePersonal(root, config.Personal{SchemaVersion: config.PersonalSchemaVersion, Protocol: "https"}))
	gittest.Redirect(t, url, gittest.BareRemote(t, "main"))
	template := t.TempDir()
	check(t, os.Mkdir(filepath.Join(template, "hooks"), 0o700))
	check(t, os.WriteFile(filepath.Join(template, "hooks", "post-checkout"), []byte("#!/bin/sh\n"+hook), 0o700))
	t.Setenv("GIT_TEMPLATE_DIR", template)
	return root
}

func startClone(t *testing.T, c *rpc.Client, root string) uint64 {
	t.Helper()
	var start backend.Result[backend.JobStarted]
	call(t, c, "StartClone", &start, root)
	if start.Error != nil || start.Data == nil {
		t.Fatalf("start: %+v", start.Error)
	}
	return start.Data.JobID
}

func TestConcurrentJobCalls(t *testing.T) {
	b := setup(t)
	root := cloneFixture(t, `printf 'waiting\n'
while kill -0 "$PPID" 2>/dev/null && [ -d "$PWD" ]; do sleep 0.05; done
`)
	waiting := make(chan struct{})
	done := make(chan backend.JobResult, 1)
	read, send := pipes(t, b)
	c, err := rpc.NewClient(read, send, nonce, func(name string, data any) {
		switch name {
		case backend.EventJobLine:
			if data.(backend.JobLine).Text == "waiting" {
				close(waiting)
			}
		case backend.EventJobDone:
			done <- data.(backend.JobResult)
		}
	})
	check(t, err)
	id := startClone(t, c, root)
	receive(t, waiting)
	// The first request has already replied. Cancelling its id must
	// leave the job running until an explicit CancelJob call.
	_, err = io.WriteString(send, "{\"cancel\":1}\n")
	check(t, err)
	var folder backend.Result[backend.FolderSnapshot]
	call(t, c, "ReadFolder", &folder, root)
	if folder.Data == nil || folder.Data.Mode != backend.ModeHome {
		t.Fatal(folder.Error)
	}
	call(t, c, "SetProtocol", &folder, root, "ssh")
	if folder.Error == nil || folder.Error.Category != "locked" {
		t.Fatal(folder)
	}
	var state backend.JobState
	call(t, c, "JobState", &state)
	if !state.Running || state.Cancelling || state.JobID != id {
		t.Fatal(state)
	}
	var cancelled bool
	call(t, c, "CancelJob", &cancelled, id)
	if !cancelled || receive(t, done).Status != "interrupted" {
		t.Fatal("job was not interrupted")
	}
}

func TestCancelPendingRequest(t *testing.T) {
	b := setup(t)
	// Pause the first machine config read. A second request can finish
	// while this one is still inside the backend.
	file, err := config.MachineFile()
	check(t, err)
	check(t, syscall.Mkfifo(file, 0o600))
	read, send := pipes(t, b)
	decoder := json.NewDecoder(read)
	var hello rpc.Hello
	check(t, decoder.Decode(&hello))
	_, err = io.WriteString(send, `{"id":10,"method":"ReadMachine"}
`)
	check(t, err)
	deadline := time.Now().Add(timeout)
	var writer *os.File
	for {
		writer, err = os.OpenFile(file, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if !errors.Is(err, syscall.ENXIO) || time.Now().After(deadline) {
			check(t, err)
			break
		}
		time.Sleep(time.Millisecond)
	}
	defer writer.Close()
	check(t, os.Remove(file))
	_, err = io.WriteString(send, `{"cancel":10}
{"id":11,"method":"JobState"}
`)
	check(t, err)
	var response struct {
		ID     int                                     `json:"id"`
		Result backend.Result[backend.MachineSnapshot] `json:"result"`
	}
	check(t, decoder.Decode(&response))
	if response.ID != 11 {
		t.Fatal(response)
	}
	_, err = io.WriteString(writer, "schema_version = 1\n")
	check(t, err)
	check(t, writer.Close())
	check(t, decoder.Decode(&response))
	if response.ID != 10 || response.Result.Error == nil || !strings.Contains(response.Result.Error.Message, context.Canceled.Error()) {
		t.Fatalf("request context: %+v", response.Result.Error)
	}
}

func TestJobEventsMatchLocal(t *testing.T) {
	local := setup(t)
	root := cloneFixture(t, `printf 'one\rtwo\rthree\r\npartial'`)
	type event struct {
		name  string
		value any
	}
	// Git announces a fresh random staging directory on every clone.
	temp := regexp.MustCompile(regexp.QuoteMeta(brand.CloneTempPrefix) + `tools\.[0-9]+`)
	record := func(events *[]event) func(string, any) {
		return func(name string, value any) {
			if line, ok := value.(backend.JobLine); ok {
				line.Text = temp.ReplaceAllString(line.Text, "staging")
				value = line
			}
			*events = append(*events, event{name, value})
		}
	}
	var want, got []event
	local.SetEmitter(record(&want))
	if start := local.StartClone(root); start.Error != nil {
		t.Fatal(start.Error)
	}
	backend.WaitJobs(local)
	check(t, os.RemoveAll(filepath.Join(root, "products", "tools")))

	remote, err := backend.New(filepath.Join(t.TempDir(), "recent.json"))
	check(t, err)
	done := make(chan struct{})
	emit := record(&got)
	c := connect(t, remote, func(name string, value any) {
		emit(name, value)
		if name == backend.EventJobDone {
			close(done)
		}
	})
	startClone(t, c, root)
	receive(t, done)
	var state backend.JobState
	call(t, c, "JobState", &state)
	if !reflect.DeepEqual(got, want) || got[len(got)-1].name != backend.EventJobDone || state.Result.Status != "ok" {
		t.Fatalf("remote %+v, local %+v", got, want)
	}
	lines := got[:len(got)-1]
	idx := slices.IndexFunc(lines, func(e event) bool { return e.value.(backend.JobLine).Text == "one" })
	if idx < 0 || idx+9 != len(lines) {
		t.Fatal(lines)
	}
	first := lines[idx].value.(backend.JobLine)
	for i, text := range []string{"one", "two", "three"} {
		line := lines[idx+i].value.(backend.JobLine)
		if line.Text != text || line.Stream != "stderr" || line.Seq != first.Seq {
			t.Fatal(line)
		}
	}
	// The clone result and its four summary lines precede the flush.
	for _, e := range lines[idx+3 : idx+8] {
		if e.value.(backend.JobLine).Stream != "stdout" {
			t.Fatal(e)
		}
	}
	last := lines[idx+8].value.(backend.JobLine)
	if last.Stream != "stderr" || last.Text != "partial" {
		t.Fatal(last)
	}
}

func TestJobStateSize(t *testing.T) {
	for _, count := range []int{200, 5000} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			b := setup(t)
			root := cloneFixture(t, fmt.Sprintf(`awk 'BEGIN { s=sprintf("%%8192s","x"); for(i=0;i<%d;i++) print s }'`, count))
			done := make(chan backend.JobResult, 1)
			c := connect(t, b, func(name string, data any) {
				if name == backend.EventJobDone {
					done <- data.(backend.JobResult)
				}
			})
			id := startClone(t, c, root)
			if result := receive(t, done); result.Status != "ok" {
				t.Fatal(result)
			}
			state := b.JobState()
			size := 0
			for _, line := range state.Lines {
				size += len(line.Text)
			}
			if count == 200 {
				if size <= 1<<20 {
					t.Fatalf("fixture only %d bytes", size)
				}
				compare(t, c, "JobState", state)
				return
			}
			if size <= 32<<20 {
				t.Fatalf("fixture only %d bytes", size)
			}
			err := c.Call(t.Context(), "JobState", &state)
			category(t, err, rpc.ProtocolError)
			if !strings.Contains(err.Error(), "response too large") {
				t.Fatal(err)
			}
			compare(t, c, "CancelJob", false, id)
		})
	}
}
