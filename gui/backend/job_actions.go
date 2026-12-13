package backend

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
)

func (b *Backend) StartClone(path string) Result[JobStarted] {
	return b.startHome(jobClone, path, func(ctx context.Context, service *core.Service, out core.Output, job *JobResult) error {
		return repoBatch(path, out, job, func(out core.Output) (core.BatchResult, error) {
			return service.Clone(ctx, nil, out)
		})
	})
}

func (b *Backend) StartFixRemote(path, name string) Result[JobStarted] {
	return b.startHome(jobFixRemote, path, func(ctx context.Context, service *core.Service, out core.Output, job *JobResult) error {
		return repoBatch(path, out, job, func(out core.Output) (core.BatchResult, error) {
			return service.FixRemote(ctx, []string{name}, out)
		})
	})
}

// repoBatch reports each repo of a clone or fix-remote batch in the same
// format as a sync, reading the failure messages from core's diagnostics.
func repoBatch(path string, out core.Output, job *JobResult, run func(core.Output) (core.BatchResult, error)) error {
	var diagnostics syncDiagnostics
	out.Err = io.MultiWriter(out.Err, &diagnostics)
	batch, err := run(out)
	result := newSyncResult()
	repos := core.SyncResult{Clone: batch}
	result.homeItems(repos, "")
	if err != nil {
		result.homeFailures(repos, diagnostics, path)
	}
	result.finish(path, err, Result[FolderSnapshot]{})
	job.Sync = &result
	job.Status = result.Status
	return err
}

func (b *Backend) StartDetectProtocol(path string) Result[JobStarted] {
	return b.startHome(jobDetect, path, func(ctx context.Context, service *core.Service, out core.Output, job *JobResult) error {
		fmt.Fprintln(out.Out, "Detecting protocol")
		protocol, err := service.DetectProtocol(ctx)
		if err != nil {
			fmt.Fprintln(out.Err, err)
			return err
		}
		job.Protocol = protocol
		fmt.Fprintf(out.Out, "Detected protocol: %s\n", protocol)
		return nil
	})
}

func (b *Backend) startHome(kind, path string, run func(context.Context, *core.Service, core.Output, *JobResult) error) Result[JobStarted] {
	return b.start(kind, path, nil, func(ctx context.Context, out core.Output, job *JobResult) error {
		service, err := openHome(path)
		if err != nil {
			return err
		}
		err = run(ctx, service, out, job)
		snapshot := readFolder(ctx, path, true)
		if snapshot.Error == nil {
			job.Folder = snapshot.Data
		} else if err == nil {
			job.Problem = snapshot.Error
		}
		return err
	})
}

func machineService() (*core.MachineService, error) {
	file, err := config.MachineFile()
	if err != nil {
		return nil, err
	}
	return core.NewMachine(file), nil
}

func refreshMachine(ctx context.Context, job *JobResult, actionErr error) {
	machine, err := readMachine(ctx)
	if err == nil {
		job.Machine = &machine
	} else if actionErr == nil {
		p := problem(err)
		job.Problem = &p
	}
}

func (b *Backend) StartSyncAll(confirmed []ForceTarget) Result[JobStarted] {
	confirmed = slices.Clone(confirmed)
	return b.start(jobSyncAll, "", nil, func(ctx context.Context, out core.Output, job *JobResult) error {
		result, err := reviewedSync(ctx, confirmed, func(force bool) (SyncResult, error) {
			return syncAll(ctx, force, out)
		})
		result.finish("", err, Result[FolderSnapshot]{})
		job.Sync = &result
		job.Status = result.Status
		refreshMachine(ctx, job, err)
		return err
	})
}

func syncAll(ctx context.Context, force bool, out core.Output) (SyncResult, error) {
	result := newSyncResult()
	service, err := machineService()
	if err != nil {
		result.blockForce()
		return result, err
	}
	var transcript strings.Builder
	out.Out = io.MultiWriter(out.Out, &transcript)
	out.Err = io.MultiWriter(out.Err, projectDiagnostics{result: &result, seen: make(map[string]bool)})
	err = service.SyncAllProjects(ctx, force, out)
	if err != nil && len(result.Failures) == 0 {
		result.blockForce()
	}
	for line := range strings.SplitSeq(transcript.String(), "\n") {
		if path, ok := strings.CutPrefix(line, "synced "); ok {
			result.Done = append(result.Done, SyncItem{Kind: "project", Name: path})
		}
	}
	return result, err
}

type projectDiagnostics struct {
	result *SyncResult
	seen   map[string]bool
}

// Core writes once per registration. Joined failures share a worktree
// prefix until VisitWorktrees prints the next worktree in the same write.
func (d projectDiagnostics) Write(p []byte) (int, error) {
	var root string
	var last *SyncFailure
	for line := range strings.SplitSeq(strings.TrimSuffix(string(p), "\n"), "\n") {
		// Core writes skip warnings separately. A joined skill failure can start with "warning: ".
		if last == nil && strings.HasPrefix(line, "warning: skipping ") {
			d.result.Warnings = append(d.result.Warnings, line)
			continue
		}
		// Unmarked joined errors have no category. Only indented detail
		// continues the preceding message.
		if last != nil && (line == "" || line[0] == ' ' || line[0] == '\t') {
			last.Message += "\n" + line
			d.result.blockForce()
			continue
		}
		scope, report := splitProjectReport(line)
		name := scope
		if filepath.IsAbs(scope) {
			root, name = scope, ""
			if i := strings.LastIndex(scope, ": "); i >= 0 && config.NameProblem(scope[i+2:]) == "" {
				root, name = scope[:i], scope[i+2:]
			}
		}
		failure := projectFailure(name, report)
		if dir := checkoutPath(report); dir != "" && root != "" && config.NameProblem(name) == "" {
			d.result.addReplacement(dir, d.seen)
		} else {
			// The transcript also includes worktree errors that can hide unvisited skills.
			d.result.blockForce()
		}
		if root != "" {
			if failure.Name == "" {
				failure.Name = root
			} else {
				failure.Name = root + ": " + failure.Name
			}
		}
		d.result.Failures = append(d.result.Failures, failure)
		last = &d.result.Failures[len(d.result.Failures)-1]
	}
	return len(p), nil
}

func projectFailure(name, report string) SyncFailure {
	failure := SyncFailure{Name: name, Category: internalCategory, Message: report}
	body, ok := strings.CutPrefix(report, diagnosticPrefix)
	category, detail, separated := strings.Cut(body, "] ")
	if !ok || !separated || category == "" {
		return failure
	}
	failure.Category = category
	failure.Message = detail
	if item, message, ok := strings.Cut(detail, ": "); ok && (item == name || name == "" && config.NameProblem(item) == "") {
		failure.Name, failure.Message = item, message
	}
	return failure
}

// Separate the worktree and skill wrappers from a known core diagnostic.
func splitProjectReport(line string) (scope, report string) {
	for rest := line; ; {
		if strings.HasPrefix(rest, diagnosticPrefix) || strings.HasPrefix(rest, checkoutPrefix) || strings.HasPrefix(rest, "git ") {
			return strings.TrimSuffix(strings.TrimSuffix(line, rest), ": "), rest
		}
		_, next, ok := strings.Cut(rest, ": ")
		if !ok {
			break
		}
		rest = next
	}
	scope, report, ok := strings.Cut(line, ": ")
	if ok && filepath.IsAbs(scope) {
		if skill, detail, ok := strings.Cut(report, ": "); ok && config.NameProblem(skill) == "" {
			return scope + ": " + skill, detail
		}
	}
	if ok && (filepath.IsAbs(scope) || config.NameProblem(scope) == "") {
		return scope, report
	}
	return "", line
}
