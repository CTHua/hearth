package remote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/rpc"
)

const (
	helloTimeout  = 30 * time.Second
	cancelTimeout = 10 * time.Second
	exitTimeout   = 5 * time.Second
	stderrLimit   = 8 << 10
)

func sshArgs(host Host, nonce string) []string {
	return []string{
		"-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
		"-o", "UpdateHostKeys=no", "-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
		"-o", "ClearAllForwardings=yes", "--", host.Target, command(host.Path, nonce),
	}
}

func quote(word string) string {
	return "'" + strings.ReplaceAll(word, "'", "'\\''") + "'"
}

// SSH passes one command string to the user's shell. Keep all expansion in
// /bin/sh and the override in a positional argument, never in the script.
func command(path, nonce string) string {
	if path != "" {
		return `/bin/sh -c 'exec "$1" gui-server --nonce "$2"' sh ` + quote(path) + " " + nonce
	}
	script := fmt.Sprintf(`bin=$("$SHELL" -lc 'command -v %[1]s' | tail -n 1)
case "$bin" in
  /*) ;;
  *) bin= ;;
esac
for candidate in "$bin" "$HOME/.local/bin/%[1]s" /opt/homebrew/bin/%[1]s /usr/local/bin/%[1]s; do
  if [ -f "$candidate" ] && [ -x "$candidate" ]; then
    exec "$candidate" gui-server --nonce "$1"
  fi
done
echo '%[1]s not found' >&2
exit 127`, brand.Name)
	return "/bin/sh -c " + quote(script) + " sh " + nonce
}

// Keep draining stderr even after hello. Only the tail is read, after Wait.
type stderrTail []byte

func (tail *stderrTail) Write(p []byte) (int, error) {
	n := len(p)
	if n >= stderrLimit {
		p = p[n-stderrLimit:]
	}
	*tail = append(*tail, p...)
	*tail = (*tail)[max(0, len(*tail)-stderrLimit):]
	return n, nil
}

func connectError(err error, tail stderrTail) error {
	lines := strings.Split(strings.TrimSpace(string(tail)), "\n")
	detail := strings.Join(lines[max(0, len(lines)-4):], " | ")
	msg := strings.ToLower(string(tail))
	category := apperr.Category("ssh")
	var hint string
	var problem *apperr.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		hint = "Timed out waiting for server hello. Check the remote login shell and CLI path."
	case errors.As(err, &problem) && problem.Category == apperr.Version:
		category = apperr.Version
		hint = problem.Message + ". Update the remote CLI or GUI."
	case strings.Contains(msg, "host key verification failed"), strings.Contains(msg, "host identification has changed"), strings.Contains(msg, "no matching host key"), strings.Contains(msg, "strict checking"):
		hint = "Verify the host key in a terminal before connecting."
	case strings.Contains(msg, "permission denied"), strings.Contains(msg, "authentication failed"):
		hint = "Set up passwordless SSH and unlock your key in ssh-agent."
	case strings.Contains(msg, "unknown command") && strings.Contains(msg, "gui-server"), strings.Contains(msg, "unknown subcommand"):
		hint = "Update the remote CLI to a version with gui-server."
	case strings.Contains(msg, "not found"), strings.Contains(msg, "no such file"):
		hint = fmt.Sprintf("Install %s on the remote host or set its absolute path.", brand.Name)
	case strings.Contains(msg, "timed out"), strings.Contains(msg, "timeout"):
		hint = "SSH timed out. Check the network and SSH port."
	default:
		hint = fmt.Sprintf("Check SSH access and the remote CLI in a terminal (%v).", err)
	}
	if detail != "" {
		hint += " " + detail
	}
	return apperr.New(category, "%s", hint)
}

type connection struct {
	once   sync.Once
	client *rpc.Client
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *os.File
	exited chan struct{}
}

func (c *connection) connect(ctx context.Context, host Host, emit func(string, any)) error {
	var token [16]byte
	rand.Read(token[:])
	nonce := hex.EncodeToString(token[:])
	cmd := exec.Command("ssh", sshArgs(host, nonce)...)
	var tail stderrTail
	cmd.Stderr = &tail
	// An ssh helper may inherit stderr. Do not let it hold Wait forever.
	cmd.WaitDelay = time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	// Wait must not close stdout before the RPC reader drains final replies.
	out, writer, err := os.Pipe()
	if err != nil {
		in.Close()
		return err
	}
	cmd.Stdout = writer
	err = cmd.Start()
	writer.Close()
	if err != nil {
		out.Close()
		in.Close()
		return connectError(err, nil)
	}
	c.cmd, c.in, c.out = cmd, in, out
	c.exited = make(chan struct{})
	go func() {
		cmd.Wait()
		// A helper inheriting stdout must not hide SSH's exit. Leave time
		// for the reader to drain any last replies already in the pipe.
		out.SetReadDeadline(time.Now().Add(time.Second))
		close(c.exited)
	}()
	stop := context.AfterFunc(ctx, func() {
		cmd.Process.Kill()
		out.Close()
	})
	c.client, err = rpc.NewClient(out, in, nonce, emit)
	if !stop() {
		err = ctx.Err()
	}
	if err != nil {
		cmd.Process.Kill()
		out.Close()
		<-c.exited
		return connectError(err, tail)
	}
	return nil
}

func (c *connection) close(timeout time.Duration) {
	c.once.Do(func() {
		c.in.Close()
		select {
		case <-c.exited:
		case <-time.After(timeout):
			c.cmd.Process.Kill()
			<-c.exited
		}
		c.out.Close()
	})
}
