package remote

import (
	"context"
	"slices"
	"sync"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/backend"
)

const (
	EventHostState = "host:state"
	disconnected   = "disconnected"
	unknown        = "outcome-unknown"
)

type State struct {
	Target       string           `json:"target"`
	Sequence     uint64           `json:"sequence"`
	Status       string           `json:"status"`
	ConnectingTo string           `json:"connectingTo"`
	Home         string           `json:"home"`
	Version      string           `json:"version"`
	OS           string           `json:"os"`
	Arch         string           `json:"arch"`
	Problem      *backend.Problem `json:"problem"`
}

// Tag events before they enter the webview's own asynchronous queue.
type JobLine struct {
	backend.JobLine
	Host     string `json:"host"`
	Sequence uint64 `json:"sequence"`
}

type JobDone struct {
	backend.JobResult
	Host     string `json:"host"`
	Sequence uint64 `json:"sequence"`
}

type session struct {
	conn      *connection
	completed uint64
	job       backend.JobResult
	done      chan struct{}
}

// mu orders host changes, write admission and event delivery. Never wait on
// the RPC reader, a backend call or an SSH process with this lock held.
type Manager struct {
	mu         sync.Mutex
	local      *backend.Backend
	emit       func(string, any)
	current    *session
	state      State
	connecting context.CancelFunc
	connected  chan struct{}
	closed     bool
	writes     int
	idle       chan struct{}
}

func New(local *backend.Backend, emit func(string, any)) *Manager {
	m := &Manager{local: local, emit: emit, current: &session{}, state: State{Status: "local"}}
	local.SetEmitter(m.events(m.current))
	return m
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func locked() error {
	return apperr.New(apperr.Locked, "another action is running")
}

func (m *Manager) busy() bool {
	return m.closed || m.connecting != nil || m.writes != 0 || m.current.done != nil
}

func (m *Manager) Save(host Host) ([]Host, error) {
	if err := host.validate(); err != nil {
		return nil, err
	}
	return m.edit(host, false)
}

func (m *Manager) Delete(target string) ([]Host, error) {
	if target == "" {
		return nil, apperr.New(apperr.Usage, "cannot delete the local host")
	}
	return m.edit(Host{Target: target}, true)
}

func (m *Manager) edit(host Host, remove bool) ([]Host, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := host.Target == m.state.Target
	if m.closed || m.connecting != nil || (active && m.busy()) {
		return nil, locked()
	}
	hosts, err := ListHosts()
	if err != nil {
		return nil, err
	}
	i := lookup(hosts, host.Target)
	switch {
	case remove && i < 0:
		return hosts, nil
	case remove:
		hosts = slices.Delete(hosts, i, i+1)
	case i < 0:
		hosts = append(hosts, host)
	default:
		hosts[i] = host
	}
	if err := saveHosts(hosts); err != nil {
		return nil, err
	}
	if remove && active {
		m.activate(&session{}, "")
	}
	return hosts, nil
}

func (m *Manager) Switch(ctx context.Context, target string) (State, error) {
	return m.change(ctx, target, false)
}

func (m *Manager) Reconnect(ctx context.Context) (State, error) {
	return m.change(ctx, "", true)
}

func (m *Manager) change(ctx context.Context, target string, reconnect bool) (State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy() {
		return State{}, locked()
	}
	if reconnect {
		target = m.state.Target
		if target == "" {
			return State{}, apperr.New(apperr.Usage, "select a remote host first")
		}
	}
	if target == "" {
		m.activate(&session{}, "")
		return m.state, nil
	}
	hosts, err := ListHosts()
	if err != nil {
		return State{}, err
	}
	i := lookup(hosts, target)
	if i < 0 {
		return State{}, apperr.New(apperr.Usage, "save the host before connecting")
	}
	ctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()
	m.connecting = cancel
	m.connected = make(chan struct{})
	defer close(m.connected)
	m.state.ConnectingTo = target
	m.emit(EventHostState, m.state)
	m.mu.Unlock()

	next := &session{conn: &connection{}}
	err = next.conn.connect(ctx, hosts[i], m.events(next))

	m.mu.Lock()
	m.connecting = nil
	m.state.ConnectingTo = ""
	if m.closed && err == nil {
		m.mu.Unlock()
		next.conn.close(exitTimeout)
		m.mu.Lock()
		err = context.Canceled
	}
	if err != nil {
		m.emit(EventHostState, m.state)
		return State{}, err
	}
	m.activate(next, target)
	return m.state, nil
}

func (m *Manager) activate(next *session, target string) {
	old := m.current
	m.current = next
	m.state = State{Target: target, Sequence: m.state.Sequence + 1, Status: "local"}
	if next.conn == nil {
		m.local.SetEmitter(m.events(next))
	} else {
		h := next.conn.client.Hello
		m.state.Status = "connected"
		m.state.Home, m.state.Version = h.Home, h.Version
		m.state.OS, m.state.Arch = h.OS, h.Arch
		go m.watch(next)
	}
	m.emit(EventHostState, m.state)
	if old.conn != nil {
		go old.conn.close(exitTimeout)
	}
}

func (m *Manager) events(s *session) func(string, any) {
	return func(name string, payload any) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if s != m.current || m.state.Status == disconnected {
			return
		}
		switch v := payload.(type) {
		case backend.JobLine:
			// A line can arrive even if the Start reply is subsequently lost.
			if v.JobID > s.job.JobID && v.JobID > s.completed {
				s.job = backend.JobResult{JobID: v.JobID}
				s.done = make(chan struct{})
			}
			m.emit(name, JobLine{v, m.state.Target, m.state.Sequence})
		case backend.JobResult:
			m.finish(s, v)
		}
	}
}

func (m *Manager) finish(s *session, result backend.JobResult) {
	s.completed = max(s.completed, result.JobID)
	if s.done != nil && s.job.JobID == result.JobID {
		close(s.done)
		s.done = nil
	}
	m.emit(backend.EventJobDone, JobDone{result, m.state.Target, m.state.Sequence})
}

func (m *Manager) watch(s *session) {
	<-s.conn.client.Done()
	m.mu.Lock()
	// Account for a Start reply already read but not yet recorded.
	if m.current == s && m.writes > 0 {
		idle := m.idle
		m.mu.Unlock()
		<-idle
		m.mu.Lock()
	}
	defer m.mu.Unlock()
	if m.current != s || m.closed {
		return
	}
	if s.done != nil {
		result := s.job
		result.Status = disconnected
		result.Problem = &backend.Problem{Category: unknown, Message: "Connection lost. The remote job continues running. Its outcome is unknown."}
		m.finish(s, result)
	}
	m.state.Status = disconnected
	m.state.Problem = &backend.Problem{Category: disconnected, Message: "Connection lost. Reconnect or switch to This Mac."}
	m.emit(EventHostState, m.state)
	go s.conn.close(exitTimeout)
}

func (m *Manager) Shutdown() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	if m.connecting != nil {
		m.connecting()
	}
	s, idle, connected := m.current, m.idle, m.connected
	m.mu.Unlock()
	if connected != nil {
		<-connected
	}
	if s.conn != nil {
		m.cancelJob(s, idle)
		s.conn.close(exitTimeout)
	}
	m.local.Shutdown()
}

func (m *Manager) cancelJob(s *session, idle <-chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), cancelTimeout)
	defer cancel()
	m.mu.Lock()
	if idle != nil && s.done == nil {
		m.mu.Unlock()
		select {
		case <-idle:
		case <-ctx.Done():
			return
		}
		m.mu.Lock()
	}
	id, done := s.job.JobID, s.done
	m.mu.Unlock()
	if done == nil {
		return
	}
	client := s.conn.client
	go client.Call(ctx, "CancelJob", new(bool), id)
	select {
	case <-done:
	case <-client.Done():
	case <-ctx.Done():
	}
}
