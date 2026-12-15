package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/genfile"
	"github.com/CTHua/hearth/internal/mcp"
)

const (
	flagEnvVar         = "env-var"
	flagURL            = "url"
	flagBearerTokenEnv = "bearer-token-env"
	flagHeaderEnv      = "header-env"
	flagForce          = "force"
	flagVerbose        = "verbose"
	headerEnvSep       = "="
	mcpGroup           = "mcp"
	noValue            = "-"
)

func runMCP(ctx context.Context, s streams, g globals, args []string) error {
	subcommands := map[string]command{
		"add":     runMCPAdd,
		"remove":  runMCPRemove,
		"enable":  runMCPEnable,
		"disable": runMCPDisable,
		"sync":    runMCPSync,
		"list":    runMCPList,
	}
	const choices = "add, remove, enable, disable, sync or list"
	if len(args) == 0 {
		return apperr.New(apperr.Usage, "mcp needs a subcommand: %s", choices)
	}
	run, found := subcommands[args[0]]
	if !found {
		return apperr.New(apperr.Usage, "unknown mcp subcommand %q; choose %s", args[0], choices)
	}
	return run(ctx, s, g, args[1:])
}

func runMCPAdd(_ context.Context, s streams, g globals, args []string) error {
	fs := newFlagSet("mcp add")
	var envVars listFlag
	var headerEnvs listFlag
	fs.Var(&envVars, flagEnvVar, "")
	rawURL := fs.String(flagURL, "", "")
	bearer := fs.String(flagBearerTokenEnv, "", "")
	fs.Var(&headerEnvs, flagHeaderEnv, "")
	positional, help, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s mcp add <name> [--%s VAR]... -- <command> [args...]\n", brand.Name, flagEnvVar)
		fmt.Fprintf(s.out, "       %s mcp add <name> --%s <url> [--%s VAR] [--%s 'Header=VAR']...\n", brand.Name, flagURL, flagBearerTokenEnv, flagHeaderEnv)
		return nil
	}
	if len(positional) == 0 {
		return apperr.New(apperr.Usage, "mcp add takes a name, then `-- <command> [args...]` or --%s <url>", flagURL)
	}
	headers, err := parseHeaderEnvs(headerEnvs)
	if err != nil {
		return err
	}
	server := config.MCP{Name: positional[0], EnvVars: envVars, BearerTokenEnv: *bearer, HeaderEnvs: headers}
	if len(positional) > 1 {
		server.Command = positional[1]
		server.Args = positional[2:]
	}
	// A flag of the other transport is refused when given at all, even
	// empty: config only sees values and would let '' through.
	given := setFlags(fs)
	server.Transport = config.TransportStdio
	if given[flagURL] {
		server.Transport = config.TransportHTTP
		server.URL = *rawURL
	}
	if err := mixedFlags(server, given, len(positional) > 1); err != nil {
		return err
	}
	if server.Transport == config.TransportStdio && server.Command == "" {
		return apperr.New(apperr.Usage, "mcp add %s: give `-- <command> [args...]` for a stdio server, or --%s <url> for an http one", server.Name, flagURL)
	}
	home, err := loadHome(s, g)
	if err != nil {
		return err
	}
	if err := core.New(home).AddMCP(server); err != nil {
		return err
	}
	fmt.Fprintf(s.out, "added MCP server %s (%s)\n", server.Name, server.Transport)
	fmt.Fprintf(s.out, "to use it: `%s mcp enable %s`, then `%s sync`\n", brand.Name, server.Name, brand.Name)
	fmt.Fprintln(s.out, brand.TeamFileChangedHint)
	return nil
}

// mixedFlags rejects what the other transport takes: for stdio the http
// flags, for http --env-var and a command after the name.
func mixedFlags(server config.MCP, given map[string]bool, hasCommand bool) error {
	var mixed []string
	if server.Transport == config.TransportHTTP {
		if given[flagEnvVar] {
			mixed = append(mixed, "--"+flagEnvVar)
		}
		if hasCommand {
			mixed = append(mixed, "a command")
		}
	} else {
		for _, flag := range []string{flagBearerTokenEnv, flagHeaderEnv} {
			if given[flag] {
				mixed = append(mixed, "--"+flag)
			}
		}
	}
	if len(mixed) == 0 {
		return nil
	}
	return apperr.New(apperr.Usage, "cannot add MCP server %s: %s cannot be used with transport %q; %s is unchanged",
		server.Name, strings.Join(mixed, listSep), server.Transport, brand.TeamFile)
}

// parseHeaderEnvs splits each 'Header=VAR' at the first '='.
func parseHeaderEnvs(values []string) ([]config.HeaderEnv, error) {
	var headers []config.HeaderEnv
	for _, value := range values {
		header, variable, found := strings.Cut(value, headerEnvSep)
		if !found {
			return nil, apperr.New(apperr.Usage, "--%s %q must be 'Header=VAR'", flagHeaderEnv, value)
		}
		headers = append(headers, config.HeaderEnv{Header: header, Var: variable})
	}
	return headers, nil
}

func runMCPRemove(_ context.Context, s streams, g globals, args []string) error {
	fs := newFlagSet("mcp remove")
	positional, help, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s mcp remove <name>\n", brand.Name)
		return nil
	}
	if len(positional) != 1 {
		return apperr.New(apperr.Usage, "mcp remove takes exactly one name")
	}
	home, err := loadHome(s, g)
	if err != nil {
		return err
	}
	server, err := core.New(home).RemoveMCP(positional[0])
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "removed MCP server %s from %s; the next `%s sync` drops it from the generated files\n", server.Name, brand.TeamFile, brand.Name)
	fmt.Fprintln(s.out, brand.TeamFileChangedHint)
	return nil
}

func runMCPEnable(_ context.Context, s streams, g globals, args []string) error {
	names, home, err := personalNameArgs(s, g, args, mcpGroup, "enable")
	if err != nil || home == nil {
		return err
	}
	added, err := core.New(home).EnableMCP(names)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "enabled: %s (saved to %s); run `%s sync`\n", core.LabelList(added), brand.LocalFile, brand.Name)
	return nil
}

func runMCPDisable(_ context.Context, s streams, g globals, args []string) error {
	names, home, err := personalNameArgs(s, g, args, mcpGroup, "disable")
	if err != nil || home == nil {
		return err
	}
	removed, err := core.New(home).DisableMCP(names)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "disabled: %s (saved to %s); run `%s sync`\n", strings.Join(removed, listSep), brand.LocalFile, brand.Name)
	return nil
}

// runMCPList only reads: it starts no process, connects to nothing and
// writes no file. Variables are listed by name, never by value.
func runMCPList(_ context.Context, s streams, g globals, args []string) error {
	fs := newFlagSet("mcp list")
	positional, help, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s mcp list\n", brand.Name)
		return nil
	}
	if len(positional) > 0 {
		return apperr.New(apperr.Usage, "mcp list takes no arguments")
	}
	home, err := loadHomeToRead(s, g)
	if err != nil {
		return err
	}
	rows, err := core.New(home).ListMCP()
	if err != nil {
		return err
	}
	table := tabwriter.NewWriter(s.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tTRANSPORT\tENABLED\tMISSING")
	for _, row := range rows {
		transport := row.Transport
		enabled := noLabel
		if row.Enabled {
			enabled = yesLabel
		}
		// A stale choice is treated as disabled, so it is neither yes nor no.
		if row.Stale {
			transport = noValue
			enabled = noValue
		}
		missing := strings.Join(row.MissingEnv, listSep)
		if missing == "" {
			missing = noValue
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", row.Name, transport, enabled, missing)
	}
	if err := table.Flush(); err != nil {
		return err
	}
	for _, row := range rows {
		if row.Stale {
			apperr.Warn(s.err, apperr.ForRepo(apperr.Unknown, row.Name, "%s", mcp.StaleDetail(row.Name)))
		}
	}
	return nil
}

func runMCPSync(_ context.Context, s streams, g globals, args []string) error {
	force, help, err := syncArgs(s, args, "mcp sync")
	if err != nil || help {
		return err
	}
	home, err := loadHome(s, g)
	if err != nil {
		return err
	}
	_, err = core.New(home).SyncMCP(force, s.output())
	return err
}

// syncArgs parses `[--force]` and nothing else.
func syncArgs(s streams, args []string, name string) (bool, bool, error) {
	fs := newFlagSet(name)
	force := fs.Bool(flagForce, false, "")
	positional, help, err := parseArgs(fs, args)
	if err != nil {
		return false, false, err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s %s [--%s]\n", brand.Name, name, flagForce)
		return false, true, nil
	}
	if len(positional) > 0 {
		return false, false, apperr.New(apperr.Usage, "%s takes no arguments", name)
	}
	return *force, false, nil
}

const checkAllError = "sync --check does not support --all"

const syncCheckHelp = "--check previews sync offline without writing or locking.\n" +
	"In personal projects it covers only the current worktree and does not support --all.\n" +
	"Paths outside the worktree are absolute, including the store and shared Git exclude file.\n" +
	"Add --verbose to include unchanged paths, or --force to preview forced changes.\n" +
	"Checkouts yet to be cloned or replaced are assumed to contain each selected SKILL.md.\n" +
	"Clones and pin updates may fail. If a new pin lacks SKILL.md, sync skips its planned link.\n" +
	"Exit 0 if up to date, 1 for changes or problems, 2 for config, usage or environment errors.\n"

func runSync(ctx context.Context, s streams, g globals, args []string) error {
	fs := newFlagSet("sync")
	force := fs.Bool(flagForce, false, "")
	check := fs.Bool(flagCheck, false, "")
	verbose := fs.Bool(flagVerbose, false, "")
	positional, help, err := parseArgs(fs, args)
	if err != nil {
		// Diagnose the unsupported combination in either order. Leave
		// ordinary Home Repo flag errors (including --all) as parsed.
		all := fs.Bool("all", false, "")
		if _, _, retryErr := parseArgs(fs, args); retryErr == nil && *check && *all {
			return apperr.New(apperr.Usage, checkAllError)
		}
		return err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s sync [--force] [--check [--verbose]]\n", brand.Name)
		fmt.Fprint(s.out, syncCheckHelp)
		return nil
	}
	if len(positional) > 0 {
		return apperr.New(apperr.Usage, "sync takes no arguments")
	}
	if *check {
		home, err := loadHomeToRead(s, g)
		if err != nil {
			return err
		}
		items, err := core.New(home).CheckSync(ctx, *force)
		if err != nil {
			return err
		}
		return printSyncCheck(s, items, *verbose)
	}
	if *verbose {
		return apperr.New(apperr.Usage, "sync --verbose requires --check")
	}
	home, err := loadHome(s, g)
	if err != nil {
		return err
	}
	_, err = core.New(home).Sync(ctx, *force, s.output())
	return err
}

// shownPath keeps one item per line and the path a single field: a path
// with a space, a quote or a character that is not printable, such as a
// stray link someone named by hand, is printed Go-quoted with each space
// as \x20, which strconv.Unquote reverses.
func shownPath(path string) string {
	plain := strings.IndexFunc(path, func(r rune) bool {
		return r == ' ' || r == '"' || !unicode.IsPrint(r)
	}) < 0
	if plain {
		return path
	}
	return strings.ReplaceAll(strconv.Quote(path), " ", `\x20`)
}

func printSyncCheck(s streams, items []core.SyncItem, verbose bool) error {
	changed := false
	printed := false
	for _, item := range items {
		if item.Status == genfile.Unchanged && !verbose {
			continue
		}
		line := fmt.Sprintf("%-15s  %s", item.Status, shownPath(item.Path))
		if item.Note != "" {
			line += "  " + item.Note
		}
		if _, err := fmt.Fprintln(s.out, line); err != nil {
			return err
		}
		printed = true
		changed = changed || item.Status != genfile.Unchanged
	}
	if changed {
		return apperr.Exit(apperr.ExitFailed)
	}
	if !printed {
		_, err := fmt.Fprintln(s.out, "already up to date")
		return err
	}
	return nil
}
