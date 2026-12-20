package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/version"
)

const (
	// Allow a burst of a full job history plus replies. A slower peer
	// loses the connection instead of holding the job's directory lock.
	queueSize    = 8192
	drainTimeout = time.Second
)

type server struct {
	backend    *backend.Backend
	queue      chan message[any]
	connection context.Context
	disconnect context.CancelFunc

	mu      sync.Mutex
	pending map[uint64]context.CancelFunc
	calls   sync.WaitGroup
}

// Serve owns b for one session. Only cancellation of ctx stops jobs. The
// caller owns both streams and must close them on return to release blocked I/O.
func Serve(ctx context.Context, b *backend.Backend, in io.Reader, out io.Writer, nonce string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	hello := Hello{
		Type: "hello", Protocol: Protocol, Version: version.Current(),
		OS: runtime.GOOS, Arch: runtime.GOARCH, Home: home, Nonce: nonce,
	}
	connection, disconnect := context.WithCancel(ctx)
	defer disconnect()
	s := &server{
		backend: b, queue: make(chan message[any], queueSize),
		connection: connection, disconnect: disconnect,
		pending: make(map[uint64]context.CancelFunc),
	}
	b.SetEmitter(func(name string, value any) {
		s.send(message[any]{Event: name, Data: value})
	})
	defer b.SetEmitter(nil)
	written := make(chan struct{})
	go func() {
		defer close(written)
		s.write(out, hello)
	}()
	// A signal can arrive after stdin EOF, while the last job is draining.
	stop := context.AfterFunc(ctx, b.Shutdown)
	defer stop()
	lines := receiveLines(connection, in)
read:
	for {
		select {
		case line, ok := <-lines:
			if !ok || connection.Err() != nil {
				break read
			}
			s.dispatch(ctx, line)
		case <-connection.Done():
			break read
		}
	}
	s.calls.Wait()
	backend.WaitJobs(b)
	close(s.queue)
	select {
	case <-written:
	case <-connection.Done():
	case <-time.After(drainTimeout):
		// A peer can leave stdout open without reading after closing stdin.
	}
	return ctx.Err()
}

func receiveLines(ctx context.Context, in io.Reader) <-chan []byte {
	lines := make(chan []byte)
	go func() {
		defer close(lines)
		r := bufio.NewReader(in)
		for {
			line, err := readLine(r, maxMessage)
			if err != nil {
				return
			}
			select {
			case lines <- line:
			case <-ctx.Done():
				return
			}
		}
	}()
	return lines
}

func (s *server) send(m message[any]) {
	if s.connection.Err() != nil {
		return
	}
	select {
	case s.queue <- m:
	default:
		s.disconnect()
	}
}

func (s *server) write(out io.Writer, hello Hello) {
	data, err := encode(hello)
	if err != nil || writeLine(out, data) != nil {
		s.disconnect()
		return
	}
	for m := range s.queue {
		if s.connection.Err() != nil {
			return
		}
		data, err := encode(m)
		if err == errTooLarge && m.ID != 0 {
			data, err = encode(message[any]{ID: m.ID, Error: "response too large (32 MiB limit)"})
		}
		if err != nil || writeLine(out, data) != nil {
			s.disconnect()
			return
		}
	}
}

func (s *server) dispatch(ctx context.Context, line []byte) {
	var req request
	if err := json.Unmarshal(line, &req); err != nil || (req.ID == 0 && req.Cancel == 0) {
		s.send(message[any]{ID: req.ID, Error: "invalid request"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.Cancel != 0 {
		if cancel := s.pending[req.Cancel]; cancel != nil {
			cancel()
		}
		return
	}
	if _, exists := s.pending[req.ID]; exists {
		s.send(message[any]{ID: req.ID, Error: "duplicate request id"})
		return
	}
	call, cancel := context.WithCancel(ctx)
	s.pending[req.ID] = cancel
	s.calls.Go(func() {
		defer cancel()
		result, err := invoke(call, s.backend, req)
		reply := message[any]{ID: req.ID, Result: result}
		if err != nil {
			reply.Error = err.Error()
		}
		s.mu.Lock()
		delete(s.pending, req.ID)
		s.send(reply)
		s.mu.Unlock()
	})
}
