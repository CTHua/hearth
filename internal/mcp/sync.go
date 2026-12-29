package mcp

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/genfile"
)

// rootDir is what filepath.Dir returns for a file at the top of the root.
const rootDir = "."

// target is one generated file and the agent that reads it.
type target struct {
	rel    string
	agent  string
	render func([]config.MCP) ([]byte, error)
}

var targets = []target{
	{rel: ClaudeFile, agent: config.AgentClaude, render: renderClaude},
	{rel: CodexFile, agent: config.AgentCodex, render: func(servers []config.MCP) ([]byte, error) { return renderCodex(servers), nil }},
}

// Result is what a sync did: warnings that do not change the exit code,
// and failures as "<file> (<category>)".
type Result struct {
	Warned []string
	Failed []string
}

// tally prints problems as they are found and records them.
type tally struct {
	result Result
	errw   io.Writer
}

func (t *tally) fail(e *apperr.Error) {
	apperr.Print(t.errw, e)
	t.result.Failed = append(t.result.Failed, fmt.Sprintf("%s (%s)", e.Name, e.Category))
}

func (t *tally) warn(e *apperr.Error) {
	apperr.Warn(t.errw, e)
	t.result.Warned = append(t.result.Warned, fmt.Sprintf("%s (%s)", e.Name, e.Category))
}

// Plan makes the same per-agent decisions as Sync, without probing PATH or
// the environment, writing files or changing the state.
func Plan(home *config.Home, force bool) (genfile.Plan, error) {
	plan, err := planFiles(home, choose(home), planOptions{force: force})
	return plan.Plan, err
}

type planOptions struct {
	force      bool
	chosenOnly bool
}

// filePlan keeps the rendered bytes for inspection as well as the decisions
// sync applies. Only the chosen agents have entries in wanted.
type filePlan struct {
	genfile.Plan
	wanted map[string][]byte
}

func planFiles(home *config.Home, sel selection, opts planOptions) (filePlan, error) {
	base, err := genfile.Begin(home.Root, "MCP")
	plan := filePlan{Plan: base, wanted: make(map[string][]byte)}
	if err != nil || plan.Blocked() {
		return plan, err
	}
	for _, tg := range targets {
		wanted := slices.Contains(home.Personal.Agents, tg.agent)
		if !wanted && opts.chosenOnly {
			continue
		}
		var content []byte
		if wanted {
			content, err = tg.render(sel.servers)
			plan.wanted[tg.rel] = content
			if err != nil {
				e := apperr.ForRepo(apperr.Env, tg.rel, "%v", err)
				plan.Files = append(plan.Files, genfile.File{Path: tg.rel, Status: genfile.Conflict, Problem: e})
				continue
			}
		}
		f := genfile.Decide(home.Root, tg.rel, wanted, content, plan.State, opts.force)
		if f.Path != "" {
			plan.Files = append(plan.Files, f)
		}
	}
	return plan, nil
}

// Sync writes the file of each chosen agent from the chosen servers and
// removes the files of agents no longer chosen. Each file is decided on
// its own: a file is written only when it is missing or still exactly what
// sync last wrote, and removed only when it is still what sync last wrote;
// otherwise it is left alone and reported as generated-modified. force
// overwrites and removes those anyway. A file sync never wrote, for an
// agent that is not chosen, is not touched. A symlink or a file of the
// wrong type on any path is refused even with force. Progress lines go to
// out, problems to errw. The error is set only for a state file that
// cannot be parsed.
func Sync(home *config.Home, force bool, out io.Writer, errw io.Writer) (Result, error) {
	t := &tally{errw: errw}
	sel := choose(home)
	for _, name := range sel.stale {
		t.warn(apperr.ForRepo(apperr.Unknown, name, "%s", StaleDetail(name)))
	}
	for _, server := range sel.servers {
		row := environment(home.Root, server)
		for _, warning := range row.Warnings() {
			t.warn(apperr.ForRepo(apperr.EnvMissing, row.Name, "%s", warning))
		}
	}
	if len(sel.servers) > 0 && len(home.Personal.Agents) == 0 {
		fmt.Fprintf(out, "mcp: servers are enabled but no agent is chosen; choose one with `%s config agents`\n", brand.Name)
	}
	plan, err := planFiles(home, sel, planOptions{force: force})
	if err != nil {
		return Result{}, err
	}
	changed := false
	for _, planned := range plan.Files {
		f, fileChanged, e := planned.Apply(home.Root, plan.State, force, brand.TeamFile)
		changed = changed || fileChanged
		if e != nil {
			t.fail(e)
			continue
		}
		switch f.Status {
		case genfile.DropRecord:
			continue
		case genfile.Delete:
			// .codex/ goes too once it is empty; the root itself never does.
			if dir := filepath.Dir(f.Path); dir != rootDir {
				if err := genfile.RemoveIfEmpty(filepath.Join(home.Root, dir)); err != nil {
					t.fail(apperr.ForRepo(apperr.PathConflict, f.Path, "removed, but cannot remove its empty directory: %v", err))
					continue
				}
			}
			for _, tg := range targets {
				if tg.rel == f.Path {
					fmt.Fprintf(out, "mcp %s: removed (%s is not chosen)\n", f.Path, tg.agent)
				}
			}
		case genfile.Unchanged:
			fmt.Fprintf(out, "mcp %s: up to date\n", f.Path)
		default:
			fmt.Fprintf(out, "mcp %s: wrote %d server(s)\n", f.Path, len(sel.servers))
		}
	}
	if changed {
		if err := genfile.Save(home.Root, plan.State); err != nil {
			t.fail(apperr.ForRepo(apperr.PathConflict, brand.StateFile, "cannot write: %v; the next sync reports the files it wrote as generated-modified", err))
		}
	}
	return t.result, nil
}
