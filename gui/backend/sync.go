package backend

import (
	"bytes"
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
	itemRepo       = "repo"
	itemSkill      = "skill"
	itemMCP        = "mcp"
	itemSubagent   = "subagent"
	syncOK         = "ok"
	syncPartial    = "partial"
	syncFailed     = "failed"
	forceOverwrite = "overwrite"
	forceDelete    = "delete"
	forceReplace   = "replace"
)

// SyncResult keeps completed work even when a later item or the refresh fails.
type SyncResult struct {
	Status          string          `json:"status"`
	Done            []SyncItem      `json:"done"`
	Skipped         []SyncItem      `json:"skipped"`
	Warnings        []string        `json:"warnings"`
	Failures        []SyncFailure   `json:"failures"`
	ForceTargets    []ForceTarget   `json:"forceTargets"`
	Snapshot        *FolderSnapshot `json:"snapshot"`
	SnapshotProblem *Problem        `json:"snapshotProblem"`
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

func (b *Backend) SyncHome(ctx context.Context, path string, force bool) SyncResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	result := newSyncResult()
	s, err := openHome(path)
	if err == nil {
		var out strings.Builder
		var diagnostics syncDiagnostics
		var synced core.SyncResult
		synced, err = s.Sync(ctx, force, core.Output{Out: &out, Err: &diagnostics})
		result.homeItems(synced, out.String())
		if err != nil {
			result.homeFailures(synced, diagnostics, path)
		}
	}
	result.finish(path, err, readFolder(ctx, path, true))
	return result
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
	const prefix = "error ["
	if body, ok := bytes.CutPrefix(p, []byte(prefix)); ok {
		messages := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n"+prefix)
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

func (b *Backend) SyncProject(ctx context.Context, path string, force bool) SyncResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	result := newSyncResult()
	s, err := openProject(ctx, path)
	var synced core.ProjectSyncResult
	if err == nil {
		synced, err = s.SyncWithForce(ctx, force, core.Output{Out: io.Discard, Err: io.Discard})
	}
	refresh := readFolder(ctx, path, true)
	for _, name := range slices.Sorted(maps.Keys(synced.SkillErrors)) {
		issue := synced.SkillErrors[name]
		result.fail(name, issue)
		if dir := modifiedCheckout(issue); dir != "" {
			target := ForceTarget{Path: dir, Action: forceReplace}
			if !slices.Contains(result.ForceTargets, target) {
				result.ForceTargets = append(result.ForceTargets, target)
			}
		}
	}
	for _, issue := range synced.GeneralErrors {
		result.fail(path, issue)
	}
	// Core reports only failures. With no general error it visited every
	// selected skill, including on a partial success.
	if synced.SkillErrors != nil && len(synced.GeneralErrors) == 0 && refresh.Data != nil && refresh.Data.Project != nil {
		project := refresh.Data.Project
		for _, row := range project.Skills {
			if !row.Enabled || synced.SkillErrors[row.Name] != nil {
				continue
			}
			if len(project.Agents) == 0 {
				result.Skipped = append(result.Skipped, SyncItem{Kind: itemSkill, Name: row.Name})
			} else {
				result.Done = append(result.Done, SyncItem{Kind: itemSkill, Name: row.Name})
			}
		}
	}
	result.finish(path, err, refresh)
	return result
}

// Core wraps the store error with the member name and joins it with link
// errors. Match the store diagnostic itself, preserving spaces in the path.
func modifiedCheckout(err error) string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			if dir := modifiedCheckout(child); dir != "" {
				return dir
			}
		}
		return ""
	}
	if child := errors.Unwrap(err); child != nil {
		return modifiedCheckout(child)
	}
	path, ok := strings.CutPrefix(err.Error(), "modified checkout ")
	if !ok {
		return ""
	}
	path, ok = strings.CutSuffix(path, "; use --force to replace it")
	if !ok {
		return ""
	}
	return path
}
