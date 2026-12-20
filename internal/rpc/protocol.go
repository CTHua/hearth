// Package rpc carries the desktop backend over a pair of JSON line streams.
package rpc

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"

	"github.com/CTHua/hearth/internal/apperr"
)

const (
	Protocol                       = 1
	HandshakeError apperr.Category = "handshake"
	ProtocolError  apperr.Category = "protocol"

	maxHello   = 64 << 10
	maxMessage = 32 << 20
)

type Hello struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Home     string `json:"home"`
	Nonce    string `json:"nonce"`
}

// Params are positional, omitting the context. A cancellation carries only
// the original request id in Cancel and has no reply of its own.
type request struct {
	ID     uint64          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Cancel uint64          `json:"cancel,omitempty"`
}

// Backend errors stay inside Result. Error is reserved for protocol failures.
type message[T any] struct {
	ID     uint64 `json:"id,omitempty"`
	Result T      `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
	Event  string `json:"event,omitempty"`
	Data   T      `json:"data,omitempty"`
}

var errTooLarge = errors.New("message too large")

// ReadSlice keeps allocations small for progress lines. Limit applies to
// the whole line, including the delimiter, even when the peer never sends it.
func readLine(r *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		if len(line)+len(part) > limit || (len(line)+len(part) == limit && err == bufio.ErrBufferFull) {
			return nil, errTooLarge
		}
		line = append(line, part...)
		if err != bufio.ErrBufferFull {
			return line, err
		}
	}
}

func encode(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(data) >= maxMessage {
		return nil, errTooLarge
	}
	return append(data, '\n'), nil
}

func writeLine(out io.Writer, data []byte) error {
	n, err := out.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}
