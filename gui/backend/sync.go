package backend

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/core"
)

const (
	itemRepo           = "repo"
	itemSkill          = "skill"
	itemMCP            = "mcp"
	itemSubagent       = "subagent"
	syncOK             = "ok"
	syncPartial        = "partial"
	syncFailed         = "failed"
	forceOverwrite     = "overwrite"
	forceDelete        = "delete"
	forceReplace       = "replace"
	diagnosticPrefix   = "error ["
	checkoutPrefix     = "modified checkout "
	checkoutSuffix     = "; use --force to replace it"
	forceBlockedReason = "Some checkouts could not be verified. Resolve the sync errors and try again."
)

// SyncResult keeps completed work even when a later item or the refresh fails.
type SyncResult struct {
	Status      string        `json:"status"`
	Done        []SyncItem    `json:"done"`
	Skipped     []SyncItem    `json:"skipped"`
	Warnings    []string      `json:"warnings"`
	Failures    []SyncFailure `json:"failures"`
	PlanChanged bool          `json:"planChanged"`
	// Forced means the forced pass ran, so confirmed targets may have been
	// changed even when a later step failed or blocked further forcing.
	Forced             bool            `json:"forced"`
	ForceTargets       []ForceTarget   `json:"forceTargets"`
	ForceBlocked       bool            `json:"forceBlocked"`
	ForceBlockedReason string          `json:"forceBlockedReason"`
	Snapshot           *FolderSnapshot `json:"snapshot"`
	SnapshotProblem    *Problem        `json:"snapshotProblem"`
}

type SyncItem struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type SyncFailure struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

type ForceTarget struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

func newSyncResult() SyncResult {
	return SyncResult{
		Status: syncOK, Done: []SyncItem{}, Skipped: []SyncItem{}, Warnings: []string{},
		Failures: []SyncFailure{}, ForceTargets: []ForceTarget{},
	}
}

func (r *SyncResult) finish(path string, err error, refresh Result[FolderSnapshot]) {
	if err != nil && len(r.Failures) == 0 {
		r.fail(path, err)
	}
	if len(r.Failures) > 0 {
		r.Status = syncFailed
		if len(r.Done) > 0 {
			r.Status = syncPartial
		}
	}
	// A failed reread can still carry a partial snapshot (root and upgrade
	// plan only); the UI rereads the folder instead of applying it.
	if refresh.Error == nil {
		r.Snapshot = refresh.Data
	}
	r.SnapshotProblem = refresh.Error
}

func (r *SyncResult) fail(name string, err error) {
	p := problem(err)
	r.Failures = append(r.Failures, SyncFailure{Name: name, Category: p.Category, Message: p.Message})
}

// A nonempty list authorizes a forced pass only for these exact paths and actions.
func reviewedSync(ctx context.Context, confirmed []ForceTarget, run func(bool) (SyncResult, error)) (SyncResult, error) {
	result, err := run(false)
	if len(confirmed) == 0 || result.ForceBlocked || ctx.Err() != nil {
		return result, err
	}
	if !slices.Equal(sortedTargets(confirmed), sortedTargets(result.ForceTargets)) {
		result.PlanChanged = true
		return result, err
	}
	// Core locks each pass separately. External edits between the check and
	// the forced write can still change a target.
	final, err := run(true)
	final.Forced = true
	seen := make(map[SyncItem]bool)
	final.Done = mergeUnique(seen, result.Done, final.Done)
	final.Skipped = mergeUnique(seen, result.Skipped, final.Skipped)
	final.Warnings = mergeUnique(make(map[string]bool), result.Warnings, final.Warnings)
	return final, err
}

func mergeUnique[T comparable](seen map[T]bool, first, second []T) []T {
	merged := make([]T, 0, len(first)+len(second))
	for _, pass := range [][]T{first, second} {
		for _, item := range pass {
			if !seen[item] {
				merged = append(merged, item)
				seen[item] = true
			}
		}
	}
	return merged
}

func sortedTargets(targets []ForceTarget) []ForceTarget {
	return slices.SortedFunc(slices.Values(targets), func(a, b ForceTarget) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Action, b.Action))
	})
}

func (b *Backend) StartSyncHome(path string, confirmed []ForceTarget) Result[JobStarted] {
	confirmed = slices.Clone(confirmed)
	return b.start(jobSyncHome, path, nil, func(ctx context.Context, out core.Output, job *JobResult) error {
		result, err := reviewedSync(ctx, confirmed, func(force bool) (SyncResult, error) {
			result := newSyncResult()
			service, err := openHome(path)
			if err != nil {
				return result, err
			}
			var transcript strings.Builder
			var diagnostics syncDiagnostics
			output := core.Output{Out: io.MultiWriter(out.Out, &transcript), Err: io.MultiWriter(out.Err, &diagnostics)}
			synced, err := service.Sync(ctx, force, output)
			result.homeItems(synced, transcript.String())
			if err != nil {
				result.homeFailures(synced, diagnostics, path)
			}
			return result, err
		})
		result.finish(path, err, readFolder(ctx, path, true))
		job.Sync = &result
		job.Status = result.Status
		return err
	})
}

func (r *SyncResult) homeItems(s core.SyncResult, out string) {
	for _, name := range s.Clone.Done {
		r.Done = append(r.Done, SyncItem{Kind: itemRepo, Name: name})
	}
	for _, name := range s.Skills.Done {
		r.Done = append(r.Done, SyncItem{Kind: itemSkill, Name: name})
	}
	for _, name := range s.Clone.Skipped {
		r.Skipped = append(r.Skipped, SyncItem{Kind: itemRepo, Name: name})
	}
	// SyncSkills uses BatchResult.Skipped for its "warned" group.
	r.Warnings = append(r.Warnings, s.Skills.Skipped...)
	r.Warnings = append(r.Warnings, s.MCP.Warned...)
	r.Warnings = append(r.Warnings, s.Subagents.Warned...)
	// Generated-file results only carry failures. Their successful writes,
	// removals and up-to-date paths are reported to core.Output.Out.
	for line := range strings.SplitSeq(out, "\n") {
		kind, item, _ := strings.Cut(line, " ")
		if kind != itemMCP && kind != itemSubagent {
			continue
		}
		name, action, ok := strings.Cut(item, ": ")
		if !ok {
			continue
		}
		if action == "up to date" {
			r.Skipped = append(r.Skipped, SyncItem{Kind: kind, Name: name})
		} else {
			r.Done = append(r.Done, SyncItem{Kind: kind, Name: name})
		}
	}
}

// apperr prints each diagnostic with a single write. Keep these messages
// (including multiline details), without buffering git's progress transcript.
type syncDiagnostics []string

func (d *syncDiagnostics) Write(p []byte) (int, error) {
	if body, ok := bytes.CutPrefix(p, []byte(diagnosticPrefix)); ok {
		messages := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n"+diagnosticPrefix)
		*d = append(*d, messages...)
	}
	return len(p), nil
}

func (r *SyncResult) homeFailures(s core.SyncResult, diagnostics syncDiagnostics, path string) {
	// The core result identifies each failed item; stderr supplies the actual
	// message, and also any stage-level errors omitted from the result.
	labels := slices.Concat(s.Clone.Failed, s.Skills.Failed, s.MCP.Failed, s.Subagents.Failed)
	generated := slices.Concat(s.MCP.Failed, s.Subagents.Failed)
	for _, line := range diagnostics {
		category, message, ok := strings.Cut(line, "] ")
		if !ok {
			continue
		}
		name, detail, _ := strings.Cut(message, ": ")
		label := name + " (" + category + ")"
		if !slices.Contains(labels, label) {
			name, detail = path, message
		}
		r.Failures = append(r.Failures, SyncFailure{Name: name, Category: category, Message: detail})
		if category == string(apperr.GeneratedModified) && slices.Contains(generated, label) {
			switch {
			case strings.Contains(detail, "; not removed."):
				r.ForceTargets = append(r.ForceTargets, ForceTarget{Path: name, Action: forceDelete})
			case strings.Contains(detail, "; not overwritten."):
				r.ForceTargets = append(r.ForceTargets, ForceTarget{Path: name, Action: forceOverwrite})
			}
		}
	}
}

func (b *Backend) StartSyncProject(path string, confirmed []ForceTarget) Result[JobStarted] {
	confirmed = slices.Clone(confirmed)
	return b.start(jobSyncProject, path, nil, func(ctx context.Context, out core.Output, job *JobResult) error {
		var refresh Result[FolderSnapshot]
		result, err := reviewedSync(ctx, confirmed, func(force bool) (SyncResult, error) {
			result := newSyncResult()
			service, err := openProject(ctx, path)
			var synced core.ProjectSyncResult
			if err == nil {
				synced, err = service.SyncWithForce(ctx, force, out)
				result.projectFailures(path, synced)
			} else {
				result.blockForce()
			}
			refresh = readFolder(ctx, path, true)
			result.projectItems(synced, refresh)
			return result, err
		})
		result.finish(path, err, refresh)
		job.Sync = &result
		job.Status = result.Status
		return err
	})
}

func (r *SyncResult) projectFailures(path string, synced core.ProjectSyncResult) {
	seen := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(synced.SkillErrors)) {
		issue := synced.SkillErrors[name]
		r.fail(name, issue)
		r.projectForceError(issue, seen)
	}
	for _, issue := range synced.GeneralErrors {
		r.fail(path, issue)
		// A worktree-level failure can stop core before it checks every skill.
		r.blockForce()
	}
}

func (r *SyncResult) blockForce() {
	r.ForceBlocked = true
	r.ForceBlockedReason = forceBlockedReason
}

func (r *SyncResult) addReplacement(dir string, seen map[string]bool) {
	if !seen[dir] {
		seen[dir] = true
		r.ForceTargets = append(r.ForceTargets, ForceTarget{Path: dir, Action: forceReplace})
	}
}

func (r *SyncResult) projectItems(synced core.ProjectSyncResult, refresh Result[FolderSnapshot]) {
	// Core reports only failures. With no general error it visited every
	// selected skill, including on a partial success. The built-in skill is
	// not a selection, so only its failure is reported: linking it alone
	// must not turn a failed sync into a partial one.
	if synced.SkillErrors != nil && len(synced.GeneralErrors) == 0 && refresh.Data != nil && refresh.Data.Project != nil {
		project := refresh.Data.Project
		for _, row := range project.Skills {
			if row.Builtin || !row.Enabled || synced.SkillErrors[row.Name] != nil {
				continue
			}
			if len(project.Agents) == 0 {
				r.Skipped = append(r.Skipped, SyncItem{Kind: itemSkill, Name: row.Name})
			} else {
				r.Done = append(r.Done, SyncItem{Kind: itemSkill, Name: row.Name})
			}
		}
	}
}

// Core wraps the store error with the member name and joins it with link
// errors. Match the store diagnostic itself, preserving spaces in the path.
func (r *SyncResult) projectForceError(err error, seen map[string]bool) {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			r.projectForceError(child, seen)
		}
		return
	}
	if child := errors.Unwrap(err); child != nil {
		r.projectForceError(child, seen)
		return
	}
	if dir := checkoutPath(err.Error()); dir != "" {
		r.addReplacement(dir, seen)
	} else {
		r.blockForce()
	}
}

func checkoutPath(message string) string {
	path, ok := strings.CutPrefix(message, checkoutPrefix)
	if !ok {
		return ""
	}
	path, ok = strings.CutSuffix(path, checkoutSuffix)
	if !ok {
		return ""
	}
	return path
}
