package backend

import (
	"context"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/mcp"
)

const (
	repoToClone    = "cloned by the next sync"
	repoKept       = "not chosen; the checkout is kept"
	mcpStale       = "stale"
	mcpOff         = "off"
	commandMissing = "command-missing"
	mcpOK          = "ok"
)

func readHome(ctx context.Context, actions core.Actions) HomeSnapshot {
	home := actions.Home()
	mine := Mine{
		Protocol: home.Personal.Protocol, Agents: stringsList(home.Personal.Agents),
		AvailableAgents: config.Agents(), Warnings: stringsList(home.Warnings),
	}
	snap := HomeSnapshot{Problems: []Problem{}}
	// Like the TUI, keep the other tables visible if one inspection fails.
	repos, err := actions.ListRepos(ctx)
	snap.addProblem(err)
	mine.Repos = make([]MineRepo, 0, len(repos))
	snap.Team.Repos = make([]TeamRepo, 0, len(repos))
	for _, row := range core.RepoDisplayOrder(repos) {
		detail := row.Status.Detail
		switch {
		case row.Chosen && row.Status.State == checkout.Missing:
			detail = repoToClone
		case !row.Chosen && row.Status.State != checkout.Missing:
			detail = repoKept
		}
		status := row.StatusLabel()
		mine.Repos = append(mine.Repos, MineRepo{
			Name: row.Repo.Name, Group: row.Group, Path: row.Repo.Path,
			Selected: row.Chosen, Status: status, Detail: detail,
		})
		snap.Team.Repos = append(snap.Team.Repos, TeamRepo{
			Name: row.Repo.Name, Group: row.Group, Branch: row.Repo.Branch,
			Description: row.Repo.Description, Status: status, Detail: row.Status.Detail,
		})
	}

	skills, err := actions.ListSkills(ctx)
	snap.addProblem(err)
	mine.Skills = make([]MineSkill, 0, len(skills))
	for _, row := range skills {
		mine.Skills = append(mine.Skills, MineSkill{
			Name: row.Name, Group: row.Group, Source: string(row.Source), Selected: row.Enabled,
			Status: string(row.State), Detail: row.Detail, Invalid: row.Invalid,
		})
	}
	servers, err := actions.ListMCP()
	snap.addProblem(err)
	mine.MCP = make([]MineMCP, 0, len(servers))
	for _, row := range servers {
		mine.MCP = append(mine.MCP, mineMCP(row))
	}
	subagents, err := actions.ListSubagents()
	snap.addProblem(err)
	mine.Subagents = make([]MineSubagent, 0, len(subagents))
	for _, row := range subagents {
		mine.Subagents = append(mine.Subagents, MineSubagent{
			Name: row.Name, Selected: row.Enabled, Stale: row.Stale,
			Status: string(row.State), Detail: row.FullDetail(), Invalid: row.Invalid,
		})
	}
	snap.Mine = mine

	snap.Team.Skills = make([]TeamSkill, 0, len(home.Team.Skills))
	for _, entry := range home.Team.Skills {
		snap.Team.Skills = append(snap.Team.Skills, TeamSkill{
			Name: entry.Name, Commit: entry.Commit, Subdir: entry.Subdir,
			MemberCount: len(entry.Subdirs), URL: entry.URL,
		})
	}
	snap.Team.MCP = make([]TeamMCP, 0, len(home.Team.MCP))
	for _, server := range home.Team.MCP {
		snap.Team.MCP = append(snap.Team.MCP, TeamMCP{
			Name: server.Name, Transport: server.Transport, Command: server.Command,
			Args: stringsList(server.Args), URL: server.URL, EnvNames: stringsList(server.EnvNames()),
		})
	}
	changes, err := actions.TeamChanges(ctx)
	snap.addProblem(err)
	snap.Changes = make([]TeamChange, 0, len(changes))
	for _, change := range changes {
		snap.Changes = append(snap.Changes, TeamChange{
			Table: string(change.Table), Name: change.Name, Kind: string(change.Kind),
		})
	}
	return snap
}

func (s *HomeSnapshot) addProblem(err error) {
	if err != nil {
		p := problem(err)
		if !slices.Contains(s.Problems, p) {
			s.Problems = append(s.Problems, p)
		}
	}
}

func mineMCP(row mcp.Row) MineMCP {
	warnings := stringsList(row.Warnings())
	result := MineMCP{
		Name: row.Name, Transport: row.Transport, Selected: row.Enabled, Stale: row.Stale,
		Warnings: warnings, Detail: strings.Join(warnings, "; "), Status: mcpOK,
	}
	switch {
	case row.Stale:
		result.Status = mcpStale
		result.Detail = mcp.StaleDetail(row.Name)
	case !row.Enabled:
		result.Status = mcpOff
	case row.MissingCommand != "":
		result.Status = commandMissing
	case len(row.MissingEnv) > 0:
		result.Status = string(apperr.EnvMissing)
	}
	return result
}
