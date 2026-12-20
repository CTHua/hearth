package backend

import (
	"context"
	"errors"
	"sync"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/core"
)

const (
	EventJobLine        = "job:line"
	EventJobDone        = "job:done"
	EventCloseRequested = "app:close-requested"

	jobClone       = "clone"
	jobFixRemote   = "fix-remote"
	jobDetect      = "detect-protocol"
	jobSyncHome    = "sync-home"
	jobSyncProject = "sync-project"
	jobSyncAll     = "sync-all"
	jobPrune       = "prune"
	jobInterrupted = "interrupted"
	maxJobLines    = 5000
)

type JobStarted struct {
	JobID       uint64     `json:"jobId"`
	PlanChanged bool       `json:"planChanged"`
	Plan        *PrunePlan `json:"plan"`
}

type JobResult struct {
	JobID    uint64           `json:"jobId"`
	Kind     string           `json:"kind"`
	Path     string           `json:"path"`
	Status   string           `json:"status"`
	Sync     *SyncResult      `json:"sync"`
	Folder   *FolderSnapshot  `json:"folder"`
	Machine  *MachineSnapshot `json:"machine"`
	Protocol string           `json:"protocol"`
	Problem  *Problem         `json:"problem"`
	// Plan is the reviewed prune list. Core streams the actual removals.
	Plan *PrunePlan `json:"plan"`
}

type JobLine struct {
	JobID  uint64 `json:"jobId"`
	Seq    uint64 `json:"seq"`
	Stream string `json:"stream"`
	Text   string `json:"text"`
}

type JobState struct {
	JobID      uint64     `json:"jobId"`
	Kind       string     `json:"kind"`
	Path       string     `json:"path"`
	Running    bool       `json:"running"`
	Cancelling bool       `json:"cancelling"`
	Lines      []JobLine  `json:"lines"`
	Truncated  bool       `json:"truncated"`
	Result     *JobResult `json:"result"`
}

type jobRunner struct {
	// A job owns the gate exclusively, including its prune re-check.
	// Ordinary writes share the gate and are still serialized by Backend.mu.
	gate sync.RWMutex
	mu   sync.Mutex
	life context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup
	emit func(string, any)

	state  JobState
	head   int
	cancel context.CancelFunc
}

func (b *Backend) SetEmitter(emit func(string, any)) {
	b.jobs.mu.Lock()
	defer b.jobs.mu.Unlock()
	b.jobs.emit = emit
}

func busyError() error {
	return apperr.New(apperr.Locked, "another action is running")
}

func (b *Backend) lockWrite() error {
	if !b.jobs.gate.TryRLock() {
		return busyError()
	}
	b.mu.Lock()
	return nil
}

func (b *Backend) unlockWrite() {
	b.mu.Unlock()
	b.jobs.gate.RUnlock()
}

type jobAction func(context.Context, core.Output, *JobResult) error
type jobReview func(context.Context) (*PrunePlan, error)

func (b *Backend) start(kind, path string, review jobReview, run jobAction) Result[JobStarted] {
	j := &b.jobs
	if !j.gate.TryLock() {
		return Reply(JobStarted{}, busyError())
	}
	j.mu.Lock()
	if err := j.life.Err(); err != nil {
		j.mu.Unlock()
		j.gate.Unlock()
		return Reply(JobStarted{}, err)
	}
	ctx, cancel := context.WithCancel(j.life)
	j.wg.Add(1)
	j.mu.Unlock()

	if review != nil {
		changed, err := review(ctx)
		if changed != nil || err != nil {
			cancel()
			j.gate.Unlock()
			j.wg.Done()
			return Reply(JobStarted{PlanChanged: changed != nil, Plan: changed}, err)
		}
	}
	j.mu.Lock()
	id := j.state.JobID + 1
	j.state = JobState{JobID: id, Kind: kind, Path: path, Running: true, Cancelling: ctx.Err() != nil}
	j.cancel = cancel
	j.head = 0
	emit := j.emit
	j.mu.Unlock()

	result := JobResult{JobID: id, Kind: kind, Path: path}
	go j.execute(ctx, cancel, result, run, emit)
	return Reply(JobStarted{JobID: id}, nil)
}

func (j *jobRunner) execute(ctx context.Context, cancel context.CancelFunc, result JobResult, run jobAction, emit func(string, any)) {
	defer j.wg.Done()
	defer cancel()
	stream := newJobOutput(result.JobID, func(line JobLine) {
		j.record(line)
		if emit != nil {
			emit(EventJobLine, line)
		}
	})
	err := ctx.Err()
	if err == nil {
		err = run(ctx, stream.output(), &result)
	}
	stream.flush()

	j.mu.Lock()
	result.finish(ctx, err)
	j.state.Result = &result
	j.state.Running = false
	j.state.Cancelling = false
	j.cancel = nil
	j.gate.Unlock()
	j.mu.Unlock()
	if emit != nil {
		emit(EventJobDone, result)
	}
}

func (r *JobResult) finish(ctx context.Context, err error) {
	if err != nil && r.Problem == nil {
		p := problem(err)
		r.Problem = &p
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		r.Status = jobInterrupted
		switch r.Kind {
		case jobSyncHome, jobSyncProject, jobSyncAll:
			// Cancellation can precede the first call into core.
			if r.Sync == nil {
				empty := newSyncResult()
				r.Sync = &empty
			}
		}
		// Clone and fix-remote keep their per-repo results too; the panel
		// and the result dialog must show the same outcome.
		if r.Sync != nil {
			r.Sync.Status = jobInterrupted
		}
		return
	}
	if r.Status == "" {
		r.Status = syncOK
		if err != nil {
			r.Status = syncFailed
		}
	}
}

func (j *jobRunner) record(line JobLine) {
	j.mu.Lock()
	defer j.mu.Unlock()
	lines := j.state.Lines
	if len(lines) != 0 {
		first := lines[j.head].Seq
		// Progress on the other stream can outlive its retained history.
		if line.Seq < first {
			return
		}
		offset := line.Seq - first
		if offset < uint64(len(lines)) {
			lines[(j.head+int(offset))%len(lines)] = line
			return
		}
	}
	if len(lines) < maxJobLines {
		j.state.Lines = append(lines, line)
		return
	}
	lines[j.head] = line
	j.head = (j.head + 1) % maxJobLines
	j.state.Truncated = true
}

func (b *Backend) JobState() JobState {
	j := &b.jobs
	j.mu.Lock()
	defer j.mu.Unlock()
	state := j.state
	state.Lines = make([]JobLine, 0, len(j.state.Lines))
	state.Lines = append(state.Lines, j.state.Lines[j.head:]...)
	state.Lines = append(state.Lines, j.state.Lines[:j.head]...)
	return state
}

func (b *Backend) CancelJob(id uint64) bool {
	j := &b.jobs
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.state.Running || j.state.JobID != id {
		return false
	}
	j.state.Cancelling = true
	j.cancel()
	return true
}

func (b *Backend) Shutdown() {
	j := &b.jobs
	j.mu.Lock()
	j.stop()
	j.state.Cancelling = j.state.Running
	j.mu.Unlock()
	j.wg.Wait()
}

// WaitJobs lets a disconnected server drain its job without cancelling it.
// The caller must stop accepting requests and finish all Start calls first.
func WaitJobs(b *Backend) {
	b.jobs.wg.Wait()
}
