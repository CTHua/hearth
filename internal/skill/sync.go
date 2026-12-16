package skill

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/genfile"
	"github.com/CTHua/hearth/internal/giturl"
	"github.com/CTHua/hearth/internal/gitx"
)

// Result is what a sync did: skills that are in place with every link,
// warnings that do not change the exit code, and failures as
// "<name> (<category>)".
type Result struct {
	Ready  []string
	Warned []string
	Failed []string
}

// tally records per-skill outcomes, keeping only the first failure of each.
type tally struct {
	result Result
	errw   io.Writer
}

func (t *tally) fail(e *apperr.Error) {
	apperr.Print(t.errw, e)
	label := fmt.Sprintf("%s (%s)", e.Name, e.Category)
	if e.Name == "" {
		label = string(e.Category)
	}
	if !slices.Contains(t.result.Failed, label) {
		t.result.Failed = append(t.result.Failed, label)
	}
}

func (t *tally) warn(e *apperr.Error) {
	apperr.Warn(t.errw, e)
	t.result.Warned = append(t.result.Warned, fmt.Sprintf("%s (%s)", e.Name, e.Category))
}

// record prints a per-skill failure and reports whether it was one; any
// other error, such as an interrupt, is returned to stop the run.
func (t *tally) record(err error) (bool, error) {
	if err == nil {
		return false, nil
	}
	var e *apperr.Error
	if !errors.As(err, &e) {
		return false, err
	}
	t.fail(e)
	return true, nil
}

// CloneURLs returns the team-file URLs of the chosen external skills whose
// checkout is not at its pin, so the caller can settle the protocol before
// Sync needs the network; a group's URL is in it once, however many of its
// members are chosen. It only reads.
func CloneURLs(ctx context.Context, g *gitx.Git, home *config.Home, cat Catalog) ([]string, error) {
	var urls []string
	checked := map[string]bool{}
	for _, item := range choose(home, cat).wanted {
		entry := strings.ToLower(item.Skill.Name)
		if item.Source != External || item.Invalid != "" || checked[entry] {
			continue
		}
		checked[entry] = true
		state, err := checkoutState(ctx, g, home.Root, item.Skill)
		if err != nil {
			return nil, err
		}
		if state.state == NotInstalled || state.state == PinMismatch {
			urls = append(urls, item.Skill.URL)
		}
	}
	return urls, nil
}

// Plan reports the checkout, built-in file and link decisions without
// fetching the pins. An unseen pin is assumed to contain every SKILL.md;
// Sync verifies each member independently once the checkout is in place.
func Plan(ctx context.Context, g *gitx.Git, home *config.Home, cat Catalog) (map[string]genfile.Status, error) {
	sel := choose(home, cat)
	changes := map[string]genfile.Status{}
	builtin, builtinErr := planBuiltin(home.Root, len(sel.dirs) > 0)
	if builtinErr != nil {
		builtin = blocked(home.Root, builtinFile)
	}
	if builtin != "" {
		changes[builtinFile] = builtin
	}
	for _, item := range sel.wanted {
		if item.Invalid != "" {
			changes[item.Dir] = genfile.Invalid
			continue
		}
		switch item.Source {
		case External:
			ready, err := planCheckout(ctx, g, home.Root, item, changes)
			if err != nil {
				return nil, err
			}
			if !ready {
				continue
			}
		case Builtin:
			if builtinErr != nil {
				continue
			}
		}
		for _, dir := range sel.dirs {
			changes[dir+pathSeparator+item.Name] = planLink(home.Root, dir, item).status
		}
	}
	prunableLinks(home.Root, wantedLinks(sel), isManaged, func(shown string, problem *apperr.Error) {
		if problem != nil {
			changes[shown] = genfile.Conflict
			return
		}
		changes[shown] = genfile.Delete
	})
	return changes, nil
}

// planCheckout records a shared checkout once and reports whether this
// member can be linked. A broken member does not block its siblings.
func planCheckout(ctx context.Context, g *gitx.Git, root string, item Item, changes map[string]genfile.Status) (bool, error) {
	rel := VendorDir + pathSeparator + item.Skill.Name
	status, seen := changes[rel]
	if !seen {
		plan, err := planExternal(ctx, g, root, item.Skill)
		if err != nil {
			var e *apperr.Error
			if !errors.As(err, &e) {
				return false, err
			}
			if e.Category == apperr.SkillInvalid {
				changes[item.Dir] = genfile.Invalid
			} else {
				changes[rel] = blocked(root, rel)
			}
			return false, nil
		}
		status = plan.status
		changes[rel] = status
	}
	if status == genfile.Conflict || status == genfile.SymlinkBlocked {
		return false, nil
	}
	if status == genfile.Unchanged && item.Group != "" {
		if e := verifyMember(root, item); e != nil {
			changes[item.Dir] = genfile.Invalid
			return false, nil
		}
	}
	return true, nil
}

func blocked(root, rel string) genfile.Status {
	if _, symlink := checkout.CheckPath(root, rel); symlink {
		return genfile.SymlinkBlocked
	}
	return genfile.Conflict
}

func verifyMember(root string, item Item) *apperr.Error {
	target := filepath.Join(root, filepath.FromSlash(VendorDir+pathSeparator+item.Skill.Name))
	return VerifySubdir(target, item.Name, item.Subdir, item.Skill.Commit)
}

// wantedLinks also protects the old links of a skill whose install failed.
func wantedLinks(sel selection) map[string]bool {
	keep := map[string]bool{}
	for _, item := range sel.wanted {
		if item.Invalid != "" {
			continue
		}
		for _, dir := range sel.dirs {
			keep[dir+pathSeparator+item.Name] = true
		}
	}
	return keep
}

// Sync checks the chosen agents' CLIs, installs or moves each chosen
// external skill to its pin, writes or removes the built-in skill, creates
// or repairs each link, then removes the managed links nothing chosen needs.
// One skill failing does not stop the others. Progress lines go to out,
// problems and git's own output to errw. The error is set only when the
// run must stop, such as on an interrupt.
func Sync(ctx context.Context, g *gitx.Git, home *config.Home, cat Catalog, out io.Writer, errw io.Writer) (Result, error) {
	t := &tally{errw: errw}
	sel := choose(home, cat)
	for _, agent := range MissingAgents(home.Personal.Agents) {
		t.warn(apperr.ForRepo(apperr.AgentMissing, agent, "%s not found in PATH; links are created anyway, and %s does not install agents", agent, brand.Name))
	}
	for _, name := range sel.stale {
		t.warn(apperr.ForRepo(apperr.Category(Unknown), name, "%s", StaleDetail(name)))
	}
	ready, err := installAll(ctx, g, home, sel, t, out)
	if err != nil {
		return Result{}, err
	}
	for _, item := range ready {
		linked := true
		for _, dir := range sel.dirs {
			line, err := syncLink(home.Root, dir, item)
			failed, err := t.record(err)
			if err != nil {
				return Result{}, err
			}
			if failed {
				linked = false
				continue
			}
			fmt.Fprintln(out, line)
		}
		if linked {
			t.result.Ready = append(t.result.Ready, item.Name)
		}
	}
	removed, problems := PruneLinks(home.Root, wantedLinks(sel), isManaged)
	for _, shown := range removed {
		fmt.Fprintf(out, "link %s: removed\n", shown)
	}
	for _, problem := range problems {
		t.fail(problem)
	}
	if len(home.Personal.Agents) == 0 && len(home.Personal.Skills) == 0 {
		fmt.Fprintf(out, "Nothing enabled in %s\n", brand.LocalFile)
	}
	return t.result, nil
}

// installAll brings every chosen skill into place and returns the ones
// ready to be linked; the built-in skill is removed when no agent is chosen.
// A group's checkout is installed once, for its first valid chosen member,
// and then every chosen member is checked in it on its own.
func installAll(ctx context.Context, g *gitx.Git, home *config.Home, sel selection, t *tally, out io.Writer) ([]Item, error) {
	var ready []Item
	builtinWanted := false
	// groups maps the lowercase name of each group already installed to
	// whether its checkout is in place.
	groups := map[string]bool{}
	for _, item := range sel.wanted {
		if item.Invalid != "" {
			t.fail(apperr.ForRepo(apperr.SkillInvalid, item.Name, "%s; not linked", item.Invalid))
			continue
		}
		if item.Group != "" {
			key := strings.ToLower(item.Group)
			inPlace, seen := groups[key]
			if !seen {
				line, err := installItem(ctx, g, home, item, t.errw)
				failed, err := t.record(err)
				if err != nil {
					return nil, err
				}
				inPlace = !failed
				groups[key] = inPlace
				if inPlace && line != "" {
					fmt.Fprintln(out, line)
				}
			}
			if !inPlace {
				continue
			}
			if e := verifyMember(home.Root, item); e != nil {
				t.fail(e)
				continue
			}
			ready = append(ready, item)
			continue
		}
		line, err := installItem(ctx, g, home, item, t.errw)
		failed, err := t.record(err)
		if err != nil {
			return nil, err
		}
		builtinWanted = builtinWanted || item.Source == Builtin
		if failed {
			continue
		}
		if line != "" {
			fmt.Fprintln(out, line)
		}
		ready = append(ready, item)
	}
	if builtinWanted {
		return ready, nil
	}
	line, err := syncBuiltin(home.Root, false)
	if _, err := t.record(err); err != nil {
		return nil, err
	}
	if line != "" {
		fmt.Fprintln(out, line)
	}
	return ready, nil
}

func installItem(ctx context.Context, g *gitx.Git, home *config.Home, item Item, progress io.Writer) (string, error) {
	switch item.Source {
	case External:
		url, err := giturl.Expected(item.Skill.URL, home.Personal.Protocol)
		if err != nil {
			return "", apperr.ForRepo(apperr.Config, item.Name, "%v", err)
		}
		return installExternal(ctx, g, home.Root, item.Skill, url, progress)
	case Builtin:
		return syncBuiltin(home.Root, true)
	}
	return "", nil
}
