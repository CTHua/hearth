package backend

import (
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
)

// The desktop and terminal forms accept the same fields and show the same diagnostics.
const (
	msgURLRequired = "the URL is required"
	msgNoRepoNames = "no repo names given"
	msgMCPBoth     = "fill command for a stdio server or URL for an http one, not both"
	msgMCPNeither  = "fill command for a stdio server or URL for an http one"
	msgMCPEnvOnURL = "env vars are for stdio servers; give an http server's token with `%s mcp add --url`"
)

type RepoForm struct {
	URL         string `json:"url"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	Path        string `json:"path"`
	Branch      string `json:"branch"`
	Description string `json:"description"`
}

type SkillForm struct {
	URL    string `json:"url"`
	Name   string `json:"name"`
	Subdir string `json:"subdir"`
	Commit string `json:"commit"`
}

type MCPForm struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	URL     string `json:"url"`
	Env     string `json:"env"`
}

func optional(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func (f RepoForm) params() (core.AddRepoParams, error) {
	url := strings.TrimSpace(f.URL)
	if url == "" {
		return core.AddRepoParams{}, apperr.New(apperr.Usage, msgURLRequired)
	}
	return core.AddRepoParams{
		URL: url, Name: optional(f.Name), Group: optional(f.Group), Path: optional(f.Path),
		Branch: optional(f.Branch), Description: optional(f.Description),
	}, nil
}

func (f SkillForm) params() (core.AddSkillParams, error) {
	url := strings.TrimSpace(f.URL)
	if url == "" {
		return core.AddSkillParams{}, apperr.New(apperr.Usage, msgURLRequired)
	}
	p := core.AddSkillParams{URL: url, Name: optional(f.Name), Commit: optional(f.Commit)}
	if subdir := optional(f.Subdir); subdir != nil {
		p.Subdirs = []string{*subdir}
	}
	return p, nil
}

func (f MCPForm) server() (config.MCP, error) {
	command, err := core.SplitMCPCommand(f.Command)
	if err != nil {
		return config.MCP{}, err
	}
	url := strings.TrimSpace(f.URL)
	var env []string
	for name := range strings.SplitSeq(f.Env, ",") {
		if name = strings.TrimSpace(name); name != "" {
			env = append(env, name)
		}
	}
	switch {
	case len(command) > 0 && url != "":
		return config.MCP{}, apperr.New(apperr.Usage, msgMCPBoth)
	case len(command) == 0 && url == "":
		return config.MCP{}, apperr.New(apperr.Usage, msgMCPNeither)
	case url != "" && len(env) > 0:
		return config.MCP{}, apperr.New(apperr.Usage, msgMCPEnvOnURL, brand.Name)
	}
	name := strings.TrimSpace(f.Name)
	if url != "" {
		return config.MCP{Name: name, Transport: config.TransportHTTP, URL: url}, nil
	}
	return config.MCP{Name: name, Transport: config.TransportStdio, Command: command[0], Args: command[1:], EnvVars: env}, nil
}
