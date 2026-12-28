package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/genfile"
)

const (
	pathSeparator = "/"
	// executableBits is any of the owner, group and other execute bits.
	executableBits = 0o111
)

// State is the status of a server in the personal selection.
type State string

const (
	Off            State = "off"
	Stale          State = "stale"
	OK             State = "ok"
	EnvMissing     State = State(apperr.EnvMissing)
	CommandMissing State = "command-missing"
	NotSynced      State = "not-synced"
	Modified       State = State(apperr.GeneratedModified)
	PathConflict   State = State(apperr.PathConflict)
)

// Row is one MCP server as `mcp list` and doctor show it. Only names are
// kept: the value of a variable is never read into a Row.
type Row struct {
	Name      string
	Transport string
	Enabled   bool
	State     State
	Detail    string
	// NotSyncedDetail lets doctor warn about outdated entries separately
	// from environment warnings and failures shared by a whole file.
	NotSyncedDetail string
	// Stale is a chosen name no server in the team file has any more; it is
	// treated as not chosen.
	Stale bool
	// MissingEnv are the variables the server needs that are unset or empty
	// in this process's environment.
	MissingEnv []string
	// MissingCommand is the stdio command when it is not found in PATH.
	MissingCommand string
}

// Warnings explains MissingEnv and MissingCommand, by name only.
func (r Row) Warnings() []string {
	var warnings []string
	for _, name := range r.MissingEnv {
		warnings = append(warnings, fmt.Sprintf("environment variable %s is not set; the server will not get it", name))
	}
	if r.MissingCommand != "" {
		warnings = append(warnings, fmt.Sprintf("command %s not found in PATH", r.MissingCommand))
	}
	return warnings
}

// selection is what the personal file asks for: the chosen servers in
// team-file order, and chosen names no server has.
type selection struct {
	enabled map[string]bool
	servers []config.MCP
	stale   []string
}

func choose(home *config.Home) selection {
	sel := selection{enabled: make(map[string]bool)}
	for _, name := range home.Personal.MCP {
		sel.enabled[strings.ToLower(name)] = true
		if _, found := home.Team.FindMCP(name); !found {
			sel.stale = append(sel.stale, name)
		}
	}
	for _, server := range home.Team.MCP {
		if sel.enabled[strings.ToLower(server.Name)] {
			sel.servers = append(sel.servers, server)
		}
	}
	return sel
}

// Inspect reports every server of the team file, then every stale choice.
// It checks only the chosen agents' files and never starts a server.
func Inspect(home *config.Home) ([]Row, error) {
	rows, _, err := inspect(home, planOptions{chosenOnly: true})
	return rows, err
}

// InspectForDoctor also reports each file sync would refuse to write or
// remove, even if no server is enabled.
func InspectForDoctor(home *config.Home) ([]Row, apperr.List, error) {
	return inspect(home, planOptions{})
}

func inspect(home *config.Home, opts planOptions) ([]Row, apperr.List, error) {
	sel := choose(home)
	plan, err := planFiles(home, sel, opts)
	if err != nil {
		return nil, nil, err
	}
	files, err := inspectFiles(home, sel, plan)
	if err != nil {
		return nil, nil, err
	}
	var rows []Row
	for _, server := range home.Team.MCP {
		row := environment(home.Root, server)
		row.Enabled = sel.enabled[strings.ToLower(server.Name)]
		row.describe(files, len(home.Personal.Agents) > 0)
		rows = append(rows, row)
	}
	for _, name := range sel.stale {
		rows = append(rows, Row{Name: name, Enabled: true, Stale: true, State: Stale, Detail: StaleDetail(name)})
	}
	return rows, files.problems, nil
}

// File failures affect every enabled server of a chosen agent. An outdated
// entry affects just that server. Doctor also needs failures on removal.
type fileReport struct {
	problems  apperr.List
	conflicts []string
	modified  []string
	outdated  map[string][]string
}

func inspectFiles(home *config.Home, sel selection, plan filePlan) (fileReport, error) {
	report := fileReport{outdated: make(map[string][]string)}
	for _, file := range plan.Files {
		expected, wanted := plan.wanted[file.Path]
		switch file.Status {
		case genfile.HandEdited:
			problem := apperr.ForRepo(apperr.GeneratedModified, file.Path,
				"changed since `%s sync` last wrote it, or not written by it", brand.Name)
			report.problems = append(report.problems, problem)
			if wanted {
				report.modified = append(report.modified, file.Path+": "+problem.Message)
			}
		case genfile.Conflict, genfile.SymlinkBlocked:
			report.problems = append(report.problems, file.Problem)
			if wanted || plan.Blocked() && len(home.Personal.Agents) > 0 {
				report.conflicts = append(report.conflicts, file.Path+": "+file.Problem.Message)
			}
		case genfile.Create:
			for _, server := range sel.servers {
				report.outdated[server.Name] = append(report.outdated[server.Name], file.Path)
			}
		case genfile.Update:
			if err := report.compare(home.Root, file.Path, expected); err != nil {
				return fileReport{}, err
			}
		}
	}
	return report, nil
}

// Only a managed, unedited file due for an update needs a per-server
// comparison. Decode both sides so unrelated entries and order do not count.
func (r *fileReport) compare(root, path string, expected []byte) error {
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return apperr.ForRepo(apperr.PathConflict, path, "cannot read: %v", err)
	}
	current, err := entries(path, data)
	if err != nil {
		return err
	}
	desired, err := entries(path, expected)
	if err != nil {
		return err
	}
	for name, entry := range desired {
		if !reflect.DeepEqual(current[name], entry) {
			r.outdated[name] = append(r.outdated[name], path)
		}
	}
	return nil
}

func entries(path string, data []byte) (map[string]any, error) {
	var doc map[string]map[string]any
	if path == ClaudeFile {
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, apperr.ForRepo(apperr.Config, path, "cannot decode: %v", err)
		}
		return doc[keyServers], nil
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		return nil, apperr.ForRepo(apperr.Config, path, "cannot decode: %v", err)
	}
	return doc[strings.TrimSuffix(codexTablePrefix, ".")], nil
}

func (r *Row) describe(files fileReport, hasAgent bool) {
	if !r.Enabled {
		r.State = Off
		r.Detail = strings.Join(r.Warnings(), "; ")
		return
	}
	var details []string
	details = append(details, files.conflicts...)
	details = append(details, files.modified...)
	if paths := files.outdated[r.Name]; len(paths) > 0 {
		r.NotSyncedDetail = fmt.Sprintf("missing or outdated in %s; run `%s sync`", strings.Join(paths, ", "), brand.Name)
		details = append(details, r.NotSyncedDetail)
	}
	if !hasAgent {
		details = append(details, fmt.Sprintf("no agent is chosen, so nothing is generated; choose one with `%s config agents`", brand.Name))
	}
	details = append(details, r.Warnings()...)
	r.Detail = strings.Join(details, "; ")
	switch {
	case len(files.conflicts) > 0:
		r.State = PathConflict
	case len(files.modified) > 0:
		r.State = Modified
	case r.NotSyncedDetail != "":
		r.State = NotSynced
	case r.MissingCommand != "":
		r.State = CommandMissing
	case len(r.MissingEnv) > 0:
		r.State = EnvMissing
	default:
		r.State = OK
	}
}

func environment(root string, server config.MCP) Row {
	row := Row{Name: server.Name, Transport: server.Transport, MissingEnv: missingEnv(server)}
	if server.Transport == config.TransportStdio && !commandFound(root, server.Command) {
		row.MissingCommand = server.Command
	}
	return row
}

// commandFound looks a bare name up in PATH. A relative path such as
// ./bin/serve is resolved against root, where the agents start the
// server, not against the directory this command runs in.
func commandFound(root string, command string) bool {
	if !strings.Contains(command, pathSeparator) {
		_, err := exec.LookPath(command)
		return err == nil
	}
	path := command
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(command))
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&executableBits != 0
}

func missingEnv(server config.MCP) []string {
	var missing []string
	for _, name := range server.EnvNames() {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

// StaleDetail explains a chosen name that no MCP server has.
func StaleDetail(name string) string {
	return fmt.Sprintf("enabled in %s, but no MCP server is called %q any more; treated as disabled. Remove it with `%s mcp disable %s`",
		brand.LocalFile, name, brand.Name, name)
}
