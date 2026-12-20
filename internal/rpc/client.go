package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/version"
)

type reply = message[json.RawMessage]

type Client struct {
	Hello Hello
	emit  func(string, any)
	out   chan []byte
	done  chan struct{}

	mu      sync.Mutex
	err     error
	next    uint64
	pending map[uint64]chan reply
}

// NewClient waits for the matching hello, then delivers typed backend events
// in wire order. The emitter runs on the reader and must not wait on Call.
// The caller closes the transport to interrupt a handshake or end a session.
func NewClient(in io.Reader, out io.Writer, nonce string, emit func(string, any)) (*Client, error) {
	limited := &handshakeReader{r: in, left: maxHello}
	r := bufio.NewReader(limited)
	hello, err := handshake(r, nonce)
	if err != nil {
		return nil, err
	}
	// Only the reader goroutine started below reads from here on.
	limited.lifted = true
	c := &Client{
		Hello: hello, emit: emit, out: make(chan []byte), done: make(chan struct{}),
		pending: make(map[uint64]chan reply),
	}
	go c.read(r)
	go c.write(out)
	return c, nil
}

// handshakeReader ends the stream after maxHello bytes until the hello is
// accepted. bufio blocks on a partial line, so a peer that stays open without
// a newline would otherwise hold the handshake past the limit.
type handshakeReader struct {
	r      io.Reader
	left   int
	lifted bool
}

func (h *handshakeReader) Read(p []byte) (int, error) {
	if h.lifted {
		return h.r.Read(p)
	}
	if h.left <= 0 {
		return 0, io.EOF
	}
	if len(p) > h.left {
		p = p[:h.left]
	}
	n, err := h.r.Read(p)
	h.left -= n
	return n, err
}

func handshake(r *bufio.Reader, nonce string) (Hello, error) {
	for remaining := maxHello; remaining > 0; {
		line, err := readLine(r, remaining)
		if err != nil {
			break
		}
		remaining -= len(line)
		var h Hello
		if json.Unmarshal(line, &h) != nil || h.Type != "hello" || h.Nonce != nonce || nonce == "" {
			continue
		}
		if h.Protocol != Protocol {
			return Hello{}, apperr.New(apperr.Version,
				"incompatible protocols: local %d (%s), remote %d (%s)", Protocol, version.Current(), h.Protocol, h.Version)
		}
		if h.Version == "" || h.OS == "" || h.Arch == "" || h.Home == "" {
			return Hello{}, apperr.New(HandshakeError, "incomplete server hello")
		}
		return h, nil
	}
	return Hello{}, apperr.New(HandshakeError, "no matching server hello within 64 KiB")
}

func (c *Client) Done() <-chan struct{} {
	return c.done
}

func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Client) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = err
		close(c.done)
		for id, ch := range c.pending {
			delete(c.pending, id)
			close(ch)
		}
	}
}

func (c *Client) write(out io.Writer) {
	for {
		select {
		case <-c.done:
			return
		case data := <-c.out:
			if err := writeLine(out, data); err != nil {
				c.fail(err)
				return
			}
		}
	}
}

func (c *Client) read(r *bufio.Reader) {
	for {
		line, err := readLine(r, maxMessage)
		if err != nil {
			c.fail(err)
			return
		}
		var m reply
		if err := json.Unmarshal(line, &m); err != nil {
			c.fail(apperr.New(ProtocolError, "invalid response: %v", err))
			return
		}
		if m.Event != "" {
			if err := c.event(m); err != nil {
				c.fail(apperr.New(ProtocolError, "invalid event: %v", err))
				return
			}
			continue
		}
		if m.ID == 0 || (m.Error == "" && m.Result == nil) {
			c.fail(apperr.New(ProtocolError, "invalid response"))
			return
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		delete(c.pending, m.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- m
		}
	}
}

func (c *Client) event(m reply) error {
	if c.emit == nil {
		return nil
	}
	switch m.Event {
	case backend.EventJobLine:
		var line backend.JobLine
		if err := json.Unmarshal(m.Data, &line); err != nil {
			return err
		}
		c.emit(m.Event, line)
	case backend.EventJobDone:
		var result backend.JobResult
		if err := json.Unmarshal(m.Data, &result); err != nil {
			return err
		}
		c.emit(m.Event, result)
	default:
		return fmt.Errorf("unknown event %q", m.Event)
	}
	return nil
}

// Call decodes the backend's return value into result. Cancelling ctx
// abandons this reply only; a started job has its own CancelJob method.
func (c *Client) Call(ctx context.Context, method string, result any, args ...any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var params json.RawMessage
	if len(args) != 0 {
		data, err := json.Marshal(args)
		if err != nil {
			return err
		}
		params = data
	}
	ch := make(chan reply, 1)
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return c.err
	}
	c.next++
	id := c.next
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()
	data, err := encode(request{ID: id, Method: method, Params: params})
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return c.Err()
	case c.out <- data:
	}
	select {
	case <-ctx.Done():
		go c.cancel(id)
		return ctx.Err()
	case m, ok := <-ch:
		if !ok {
			return c.Err()
		}
		if m.Error != "" {
			return apperr.New(ProtocolError, "%s", m.Error)
		}
		return json.Unmarshal(m.Result, result)
	}
}

func (c *Client) cancel(id uint64) {
	data, _ := encode(request{Cancel: id})
	select {
	case c.out <- data:
	case <-c.done:
	}
}
