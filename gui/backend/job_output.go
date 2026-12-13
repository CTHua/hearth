package backend

import (
	"bytes"
	"sync"

	"github.com/CTHua/hearth/internal/core"
)

const (
	stdout = "stdout"
	stderr = "stderr"
)

// Both streams serialize delivery, but the emitter never holds the job state lock.
type jobOutput struct {
	mu       sync.Mutex
	id, seq  uint64
	line     func(JobLine)
	out, err lineWriter
	// The two streams may both have unfinished lines when the job exits.
	lastPartial *lineWriter
}

type lineWriter struct {
	job     *jobOutput
	stream  string
	text    bytes.Buffer
	seq     uint64
	afterCR bool
}

func newJobOutput(id uint64, line func(JobLine)) *jobOutput {
	o := &jobOutput{id: id, line: line}
	o.out = lineWriter{job: o, stream: stdout}
	o.err = lineWriter{job: o, stream: stderr}
	return o
}

func (o *jobOutput) output() core.Output {
	return core.Output{Out: &o.out, Err: &o.err}
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.job.mu.Lock()
	defer w.job.mu.Unlock()
	size := len(p)
	for len(p) > 0 {
		i := bytes.IndexAny(p, "\r\n")
		if i < 0 {
			if w.text.Len() == 0 {
				w.job.lastPartial = w
			}
			w.text.Write(p)
			w.afterCR = false
			break
		}
		w.text.Write(p[:i])
		crlf := w.afterCR && i == 0 && p[i] == '\n'
		if !crlf {
			w.publish()
		}
		w.afterCR = p[i] == '\r'
		if !w.afterCR {
			w.seq = 0
		}
		p = p[i+1:]
	}
	return size, nil
}

func (w *lineWriter) publish() {
	if w.seq == 0 {
		w.job.seq++
		w.seq = w.job.seq
	}
	w.job.line(JobLine{JobID: w.job.id, Seq: w.seq, Stream: w.stream, Text: w.text.String()})
	w.text.Reset()
}

func (o *jobOutput) flush() {
	o.mu.Lock()
	defer o.mu.Unlock()
	first, second := &o.out, &o.err
	if o.lastPartial == first {
		first, second = second, first
	}
	for _, w := range []*lineWriter{first, second} {
		if w.text.Len() != 0 {
			w.publish()
		}
	}
}
