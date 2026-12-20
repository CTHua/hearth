package remote

import (
	"context"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/rpc"
)

func writes(method string) bool {
	switch method {
	case "ReadFolder", "ReadMachine", "ListFolders", "PreviewSyncHome", "PreviewSyncProject",
		"PrunePreview", "JobState", "CancelJob", "PickFolder":
		return false
	}
	return true
}

func (m *Manager) begin(method string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.current
	if m.closed || (m.connecting != nil && writes(method)) {
		return nil, locked()
	}
	if s.conn != nil {
		if method == "PickFolder" {
			return nil, apperr.New(apperr.Usage, "enter a remote folder path")
		}
		if s.conn.client.Err() != nil {
			return nil, apperr.New(disconnected, "connection lost. Reconnect before trying again")
		}
	}
	if writes(method) {
		if m.writes == 0 {
			m.idle = make(chan struct{})
		}
		m.writes++
	}
	return s, nil
}

func (m *Manager) end(s *session, method string, args []any, data any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes--
	if m.writes == 0 {
		close(m.idle)
		m.idle = nil
	}
	start, ok := data.(*backend.JobStarted)
	// A very short job may have sent its done event before this reply.
	if !ok || start == nil || start.JobID <= s.completed || start.JobID < s.job.JobID {
		return
	}
	if start.JobID != s.job.JobID {
		s.done = make(chan struct{})
	}
	s.job = backend.JobResult{JobID: start.JobID, Kind: jobKinds[method]}
	if len(args) > 0 {
		s.job.Path, _ = args[0].(string)
	}
}

var jobKinds = map[string]string{
	"StartClone":          "clone",
	"StartFixRemote":      "fix-remote",
	"StartDetectProtocol": "detect-protocol",
	"StartSyncHome":       "sync-home",
	"StartSyncProject":    "sync-project",
	"StartSyncAll":        "sync-all",
	"StartPrune":          "prune",
}

// Call binds one desktop action to its original session. Only JobState and
// CancelJob return bare values in the Phase 1 protocol.
func Call[T any](ctx context.Context, m *Manager, method string, local func() backend.Result[T], args ...any) backend.Result[T] {
	var zero T
	s, err := m.begin(method)
	if err != nil {
		return backend.Reply(zero, err)
	}
	var result backend.Result[T]
	if s.conn == nil {
		result = local()
	} else {
		result = callRemote[T](ctx, s.conn.client, method, args)
	}
	if writes(method) {
		m.end(s, method, args, result.Data)
	}
	return result
}

func callRemote[T any](ctx context.Context, client *rpc.Client, method string, args []any) backend.Result[T] {
	var value T
	var result backend.Result[T]
	var err error
	switch method {
	case "JobState", "CancelJob":
		err = client.Call(ctx, method, &value, args...)
		result = backend.Reply(value, nil)
	default:
		err = client.Call(ctx, method, &result, args...)
	}
	if err == nil {
		return result
	}
	if client.Err() != nil {
		if writes(method) {
			err = apperr.New(unknown, "Connection lost. This change may have been saved. Reconnect and refresh before trying again.")
		} else {
			err = apperr.New(disconnected, "Connection lost. Reconnect or switch to This Mac.")
		}
	}
	return backend.Reply(value, err)
}
