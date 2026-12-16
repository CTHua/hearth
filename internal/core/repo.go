package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/clone"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/giturl"
	"github.com/CTHua/hearth/internal/gitx"
)

const (
	fixedLabel     = "fixed"
	unchangedLabel = "unchanged"
)

// AddRepoParams describes a new [[repos]] entry. A nil field was not given:
// Name defaults to the URL's last segment, Path to products/<name> or
// products/<group>/<name>. Group and Path are mutually exclusive.
// Branch is asked from the remote, which may first detect the protocol.
// Description is trimmed; nil or blank leaves the entry without one.
type AddRepoParams struct {
	URL         string
	Name        *string
	Group       *string
	Path        *string
	Branch      *string
	Description *string
}

// AddRepoResult is the entry that was added. DetectedProtocol is set when
// the protocol was detected and saved, even when adding then failed.
type AddRepoResult struct {
	Repo             config.Repo
	DetectedProtocol string
}

// AddRepo adds a repo to the team file. Everything known locally is checked
// before the remote is contacted.
func (s *Service) AddRepo(ctx context.Context, p AddRepoParams) (AddRepoResult, error) {
	return writeHome(s, func() (AddRepoResult, error) {
		return s.addRepo(ctx, p)
	})
}

func (s *Service) addRepo(ctx context.Context, p AddRepoParams) (AddRepoResult, error) {
	var result AddRepoResult
	repo, err := newRepo(p)
	if err != nil {
		return result, err
	}
	if p.Branch == nil {
		if err := s.home.Team.CheckNew(repo, config.FieldBranch); err != nil {
			return result, addProblems(err)
		}
		branch, detected, err := s.remoteDefaultBranch(ctx, repo.URL)
		result.DetectedProtocol = detected
		if err != nil {
			return result, err
		}
		repo.Branch = branch
	}
	team, err := s.home.Team.WithRepo(repo)
	if err != nil {
		return result, addProblems(err)
	}
	if err := s.saveTeam(team); err != nil {
		return result, err
	}
	result.Repo = repo
	return result, nil
}

// newRepo fills the defaults: name from the URL, path from the name.
func newRepo(p AddRepoParams) (config.Repo, error) {
	if p.Group != nil && p.Path != nil {
		return config.Repo{}, apperr.New(apperr.Usage, "--group and --path cannot be used together")
	}
	u, err := giturl.Parse(p.URL)
	if err != nil {
		return config.Repo{}, apperr.New(apperr.Usage, "url %q: %v", p.URL, err)
	}
	name := u.DefaultName()
	if p.Name != nil {
		name = *p.Name
	}
	path := config.ProductsDir + pathSep + name
	if p.Group != nil {
		if err := checkRepoGroup(*p.Group); err != nil {
			return config.Repo{}, err
		}
		path = config.ProductsDir + pathSep + *p.Group + pathSep + name
	}
	if p.Path != nil {
		path = *p.Path
	}
	branch := ""
	if p.Branch != nil {
		branch = *p.Branch
	}
	description := ""
	if p.Description != nil {
		description = strings.TrimSpace(*p.Description)
	}
	return config.Repo{Name: name, URL: p.URL, Path: path, Branch: branch, Description: description}, nil
}

func checkRepoGroup(group string) error {
	if problem := config.RepoGroupProblem(group); problem != "" {
		return apperr.New(apperr.Usage, "invalid --group %q: %s", group, problem)
	}
	return nil
}

// repoFlags are the repo add flags that set a field of the same name.
var repoFlags = []string{config.FieldName, config.FieldPath, config.FieldBranch, config.FieldDescription}

// addProblems turns validation problems of the new entry into one usage
// error that names the flag to fix.
func addProblems(err error) error {
	return entryProblems("add repo", err, repoFlags)
}

// entryProblems turns validation problems of a new or changed team-file
// entry into one usage error; fields in flagged get a hint naming the flag.
func entryProblems(action string, err error, flagged []string) error {
	var problems config.FieldErrors
	if !errors.As(err, &problems) {
		return err
	}
	parts := make([]string, 0, len(problems))
	for _, problem := range problems {
		parts = append(parts, fmt.Sprintf("%s %s%s", problem.Field, problem.Message, flagHint(problem.Field, flagged)))
	}
	return apperr.New(apperr.Usage, "cannot %s: %s; %s is unchanged", action, strings.Join(parts, "; "), brand.TeamFile)
}

func flagHint(field string, flagged []string) string {
	if slices.Contains(flagged, field) {
		return fmt.Sprintf(" (choose another with --%s)", field)
	}
	return ""
}

// remoteURL returns git and the URL the user will clone rawURL with; that
// needs a protocol, which may first be detected.
func (s *Service) remoteURL(ctx context.Context, rawURL string) (*gitx.Git, string, string, error) {
	git, err := gitx.New(ctx)
	if err != nil {
		return nil, "", "", err
	}
	if s.machine != nil {
		return git, rawURL, "", nil
	}
	protocol, detected, err := s.ensureProtocol(ctx, git, []string{rawURL})
	if err != nil {
		return nil, "", "", err
	}
	url, err := giturl.Expected(rawURL, protocol)
	if err != nil {
		return nil, "", detected, apperr.New(apperr.Usage, "url %q: %v", rawURL, err)
	}
	return git, url, detected, nil
}

// remoteDefaultBranch asks the remote for its HEAD branch. The second
// result is the protocol it detected, if any.
func (s *Service) remoteDefaultBranch(ctx context.Context, rawURL string) (string, string, error) {
	git, url, detected, err := s.remoteURL(ctx, rawURL)
	if err != nil {
		return "", detected, err
	}
	branch, found, err := git.DefaultBranch(ctx, url)
	if err != nil {
		if ctx.Err() != nil {
			return "", detected, ctx.Err()
		}
		return "", detected, apperr.New(apperr.Env, "cannot ask %s for its default branch: %v; pass --branch", url, err)
	}
	if !found {
		return "", detected, apperr.New(apperr.Usage, "%s did not report a default branch; pass --branch", url)
	}
	return branch, detected, nil
}

// ensureProtocol returns the personal protocol, detecting and saving it
// first when it is not set yet. The second result is the detected protocol,
// empty when it was already set.
func (s *Service) ensureProtocol(ctx context.Context, git *gitx.Git, urls []string) (string, string, error) {
	if s.home.Personal.Protocol != "" {
		return s.home.Personal.Protocol, "", nil
	}
	protocol, err := s.detectAndSave(ctx, git, urls)
	if err != nil {
		return "", "", err
	}
	return protocol, protocol, nil
}

// ensureProtocolTo is ensureProtocol for a batch action, which reports the
// detection in its transcript.
func (s *Service) ensureProtocolTo(ctx context.Context, git *gitx.Git, urls []string, out Output, result *BatchResult) (string, error) {
	protocol, detected, err := s.ensureProtocol(ctx, git, urls)
	if err != nil {
		return "", err
	}
	if detected != "" {
		result.DetectedProtocol = detected
		fmt.Fprintln(out.Out, ProtocolNotice(detected))
	}
	return protocol, nil
}

// ProtocolNotice is the line telling the user a protocol was detected and saved.
func ProtocolNotice(protocol string) string {
	return fmt.Sprintf("protocol: detected %s and saved it to %s; change it with `%s config protocol <ssh|https>`",
		protocol, brand.LocalFile, brand.Name)
}

// RemoveRepoResult is the entry that was removed and whether its checkout
// is still on disk; it is never deleted.
type RemoveRepoResult struct {
	Repo         config.Repo
	CheckoutKept bool
}

// RemoveRepo removes a repo from the team file and leaves its checkout.
func (s *Service) RemoveRepo(name string) (RemoveRepoResult, error) {
	return writeHome(s, func() (RemoveRepoResult, error) {
		repo, found := s.home.Team.Find(name)
		if !found {
			return RemoveRepoResult{}, unknownNames([]string{name}, s.home.Team)
		}
		team, _ := s.home.Team.Without(name)
		if err := s.saveTeam(team); err != nil {
			return RemoveRepoResult{}, err
		}
		kept := exists(filepath.Join(s.home.Root, filepath.FromSlash(repo.Path)))
		return RemoveRepoResult{Repo: repo, CheckoutKept: kept}, nil
	})
}

// DescribeRepoResult is the entry after describe and whether the team file
// was rewritten; it is not when the description was already the same.
type DescribeRepoResult struct {
	Repo    config.Repo
	Changed bool
}

// DescribeRepo sets the description of a repo in the team file; a blank
// description removes it. It needs no git and contacts no remote.
func (s *Service) DescribeRepo(name string, description string) (DescribeRepoResult, error) {
	return writeHome(s, func() (DescribeRepoResult, error) {
		return s.describeRepo(name, description)
	})
}

func (s *Service) describeRepo(name string, description string) (DescribeRepoResult, error) {
	repo, found := s.home.Team.Find(name)
	if !found {
		return DescribeRepoResult{}, unknownNames([]string{name}, s.home.Team)
	}
	text := strings.TrimSpace(description)
	if repo.Description == text {
		return DescribeRepoResult{Repo: repo}, nil
	}
	team, _, err := s.home.Team.WithDescription(name, text)
	if err != nil {
		return DescribeRepoResult{}, entryProblems("describe repo", err, nil)
	}
	if err := s.saveTeam(team); err != nil {
		return DescribeRepoResult{}, err
	}
	repo.Description = text
	return DescribeRepoResult{Repo: repo, Changed: true}, nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func unknownNames(names []string, team config.Team) error {
	return apperr.New(apperr.Usage, "unknown repo name(s): %s; available: %s", strings.Join(names, ", "), LabelList(team.Names()))
}

// NotSelectedLabel is the status shown for a repo the personal file does
// not choose and that has no checkout.
const NotSelectedLabel = "not-selected"

// RepoRow is one repo, the state of its checkout, and whether the personal
// file chooses it. Group uses the first member's spelling in the team file.
type RepoRow struct {
	Repo   config.Repo
	Group  string
	Status checkout.Status
	Chosen bool
}

// NotSelected reports whether the repo is not chosen and not cloned; a repo
// that is not chosen but cloned is shown and checked like any other.
func (r RepoRow) NotSelected() bool {
	return !r.Chosen && r.Status.State == checkout.Missing
}

// StatusLabel is the status to show: NotSelectedLabel, or the checkout state.
func (r RepoRow) StatusLabel() string {
	if r.NotSelected() {
		return NotSelectedLabel
	}
	return string(r.Status.State)
}

// ListRepos inspects every checkout; it only reads. With no repos it needs
// no git and returns no rows.
func (s *Service) ListRepos(ctx context.Context) ([]RepoRow, error) {
	if _, err := s.reload(); err != nil {
		return nil, err
	}
	if len(s.home.Team.Repos) == 0 {
		return nil, nil
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]RepoRow, 0, len(s.home.Team.Repos))
	groups := s.home.Team.RepoGroups()
	for i, repo := range s.home.Team.Repos {
		expected, err := giturl.Expected(repo.URL, s.home.Personal.Protocol)
		if err != nil {
			return nil, apperr.ForRepo(apperr.Config, repo.Name, "%v", err)
		}
		status, err := checkout.Inspect(ctx, git, s.home.Root, repo.Path, expected)
		if err != nil {
			return nil, err
		}
		rows = append(rows, RepoRow{
			Repo: repo, Group: groups[i], Status: status, Chosen: s.home.Personal.RepoChosen(repo.Name),
		})
	}
	return rows, nil
}

// RepoDisplayOrder returns a copy of ListRepos rows with each group's
// members together at its first occurrence, still in team-file order.
func RepoDisplayOrder(rows []RepoRow) []RepoRow {
	members := make(map[string][]RepoRow)
	for _, row := range rows {
		if row.Group != "" {
			members[row.Group] = append(members[row.Group], row)
		}
	}
	ordered := make([]RepoRow, 0, len(rows))
	for _, row := range rows {
		if row.Group == "" {
			ordered = append(ordered, row)
			continue
		}
		ordered = append(ordered, members[row.Group]...)
		delete(members, row.Group)
	}
	return ordered
}

// Clone clones the named repos, or every chosen repo when names is empty,
// that are not cloned yet. A named repo is cloned whether it is chosen or
// not, and the choice is left as it is. One repo failing does not stop the
// others.
func (s *Service) Clone(ctx context.Context, names []string, out Output) (BatchResult, error) {
	return s.CloneWithGroups(ctx, names, nil, out)
}

// CloneWithGroups adds every repo under the given groups to the named
// repos. Only when both lists are empty does the personal choice apply.
func (s *Service) CloneWithGroups(ctx context.Context, names, groups []string, out Output) (BatchResult, error) {
	return writeHome(s, func() (BatchResult, error) {
		return s.clone(ctx, names, groups, out)
	})
}

func (s *Service) clone(ctx context.Context, names, groups []string, out Output) (BatchResult, error) {
	result := newBatch(string(clone.Cloned), string(clone.Skipped))
	selected, err := selectRepos(s.home.Team, names, groups)
	if err != nil {
		return result, err
	}
	if len(selected) == 0 {
		return noRepos(out, result)
	}
	if len(names) == 0 && len(groups) == 0 {
		selected = s.chosenRepos()
	}
	if len(selected) == 0 {
		fmt.Fprintf(out.Out, "No repos selected in %s\n", brand.LocalFile)
		result.Empty = true
		return result, nil
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return result, err
	}
	return s.cloneRepos(ctx, git, selected, out, result)
}

// cloneMissing is the clone step of Sync: it clones the chosen repos with
// nothing at their path yet. A repo already there, even with another origin
// or as something that is not a checkout, is left to Clone, repo list and
// doctor. With nothing to clone it prints nothing, needs no git and
// contacts no remote, and the result is Empty.
func (s *Service) cloneMissing(ctx context.Context, out Output) (BatchResult, error) {
	result := newBatch(string(clone.Cloned), string(clone.Skipped))
	missing := s.missingRepos()
	if len(missing) == 0 {
		result.Empty = true
		return result, nil
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return result, err
	}
	return s.cloneRepos(ctx, git, missing, out, result)
}

// missingRepos is the exact set Sync sends to the clone step.
func (s *Service) missingRepos() []config.Repo {
	var missing []config.Repo
	for _, repo := range s.chosenRepos() {
		if !exists(filepath.Join(s.home.Root, filepath.FromSlash(repo.Path))) {
			missing = append(missing, repo)
		}
	}
	return missing
}

// chosenRepos returns the repos the personal file chooses, in team-file order.
func (s *Service) chosenRepos() []config.Repo {
	var chosen []config.Repo
	for _, repo := range s.home.Team.Repos {
		if s.home.Personal.RepoChosen(repo.Name) {
			chosen = append(chosen, repo)
		}
	}
	return chosen
}

// cloneRepos clones each of repos that is not cloned yet, first detecting
// the protocol when it is not set, and ends with the summary.
func (s *Service) cloneRepos(ctx context.Context, git *gitx.Git, repos []config.Repo, out Output, result BatchResult) (BatchResult, error) {
	protocol, err := s.ensureProtocolTo(ctx, git, repoURLs(repos), out, &result)
	if err != nil {
		return result, err
	}
	targets, err := clone.Targets(repos, protocol)
	if err != nil {
		return result, err
	}
	for _, target := range targets {
		outcome, err := clone.One(ctx, git, s.home.Root, target, out.Err)
		if err := result.record(out, target.Repo.Name, err); err != nil {
			return result, err
		}
		if err != nil {
			continue
		}
		if outcome == clone.Cloned {
			fmt.Fprintf(out.Out, "cloned %s -> %s (%s)\n", target.Repo.Name, target.Repo.Path, target.Repo.Branch)
			result.Done = append(result.Done, target.Repo.Name)
			continue
		}
		fmt.Fprintf(out.Out, "skipped %s: already cloned at %s\n", target.Repo.Name, target.Repo.Path)
		result.Skipped = append(result.Skipped, target.Repo.Name)
	}
	return result.finish(out)
}

func noRepos(out Output, result BatchResult) (BatchResult, error) {
	fmt.Fprintf(out.Out, "No repos configured in %s\n", brand.TeamFile)
	result.Empty = true
	return result, nil
}

// EnableRepos chooses the named repos in the personal file and returns the
// ones that were not chosen yet, as the team file spells them. Without a
// repos key every repo is already chosen, so nothing is written. A name the
// team file does not have is a usage error, and then nothing is written.
func (s *Service) EnableRepos(names []string) ([]string, error) {
	return writeHome(s, func() ([]string, error) {
		return s.enableRepos(names)
	})
}

func (s *Service) enableRepos(names []string) ([]string, error) {
	repos, err := s.namedRepos(names)
	if err != nil {
		return nil, err
	}
	if s.home.Personal.Repos == nil {
		return nil, nil
	}
	chosen := slices.Clone(s.home.Personal.Repos)
	var added []string
	for _, repo := range repos {
		if !containsFold(chosen, repo.Name) {
			chosen = append(chosen, repo.Name)
			added = append(added, repo.Name)
		}
	}
	if len(added) == 0 {
		return nil, nil
	}
	if err := s.savePersonal(s.home.Personal.WithRepos(chosen)); err != nil {
		return nil, err
	}
	return added, nil
}

// DisableRepos stops choosing the named repos and returns them as they were
// written in the choice. Without a repos key the choice starts as every
// team-file repo in file order, and disabling the last chosen one writes
// `repos = []` rather than removing the key. Stale names in the choice are
// kept. A name the team file does not have is a usage error, as is a name
// that is not chosen; then nothing is written. Checkouts are never touched.
func (s *Service) DisableRepos(names []string) ([]string, error) {
	return writeHome(s, func() ([]string, error) {
		return s.disableRepos(names)
	})
}

func (s *Service) disableRepos(names []string) ([]string, error) {
	if _, err := s.namedRepos(names); err != nil {
		return nil, err
	}
	current := s.home.Personal.Repos
	if current == nil {
		current = s.home.Team.Names()
	}
	chosen, removed, err := withoutChoices(current, names)
	if err != nil {
		return nil, err
	}
	if chosen == nil {
		// Non-nil keeps the key: nil would choose every repo again.
		chosen = []string{}
	}
	if err := s.savePersonal(s.home.Personal.WithRepos(chosen)); err != nil {
		return nil, err
	}
	return removed, nil
}

// namedRepos returns the team-file repos called names, compared
// case-insensitively; any other name is a usage error.
func (s *Service) namedRepos(names []string) ([]config.Repo, error) {
	var repos []config.Repo
	var unknown []string
	for _, name := range names {
		index := slices.IndexFunc(s.home.Team.Repos, func(r config.Repo) bool { return strings.EqualFold(r.Name, name) })
		if index < 0 {
			unknown = append(unknown, name)
			continue
		}
		repos = append(repos, s.home.Team.Repos[index])
	}
	if len(unknown) > 0 {
		return nil, unknownNames(unknown, s.home.Team)
	}
	return repos, nil
}

// selectRepos returns the union in team-file order, each repo once, or
// every repo with no arguments. All selectors must match before cloning.
func selectRepos(team config.Team, names, groups []string) ([]config.Repo, error) {
	if len(names) == 0 && len(groups) == 0 {
		return team.Repos, nil
	}
	wanted := make(map[string]bool)
	var unknown []string
	for _, name := range names {
		_, found := team.Find(name)
		if !found && !slices.Contains(unknown, name) {
			unknown = append(unknown, name)
		}
		wanted[name] = true
	}
	if len(unknown) > 0 {
		return nil, unknownNames(unknown, team)
	}
	// One scan per flag suits small team files. Index prefixes if both
	// the group arguments and the repo list grow to thousands.
	for _, group := range groups {
		if err := checkRepoGroup(group); err != nil {
			return nil, err
		}
		matched := false
		for _, repo := range team.Repos {
			if repo.InGroup(group) {
				wanted[repo.Name] = true
				matched = true
			}
		}
		if !matched {
			return nil, unknownRepoGroup(group, team)
		}
	}
	var selected []config.Repo
	for _, repo := range team.Repos {
		if wanted[repo.Name] {
			selected = append(selected, repo)
		}
	}
	return selected, nil
}

func unknownRepoGroup(group string, team config.Team) error {
	var available []string
	seen := make(map[string]bool)
	for _, name := range team.RepoGroups() {
		if name != "" && !seen[name] {
			seen[name] = true
			available = append(available, name)
		}
	}
	return apperr.New(apperr.Usage, "no repos match --group %q; available groups: %s", group, LabelList(available))
}

func repoURLs(repos []config.Repo) []string {
	urls := make([]string, 0, len(repos))
	for _, repo := range repos {
		urls = append(urls, repo.URL)
	}
	return urls
}

// FixRemote points origin at the expected URL for the named repos, or every
// repo when names is empty, when only the protocol differs.
func (s *Service) FixRemote(ctx context.Context, names []string, out Output) (BatchResult, error) {
	return writeHome(s, func() (BatchResult, error) {
		return s.fixRemote(ctx, names, out)
	})
}

func (s *Service) fixRemote(ctx context.Context, names []string, out Output) (BatchResult, error) {
	result := newBatch(fixedLabel, unchangedLabel)
	git, err := gitx.New(ctx)
	if err != nil {
		return result, err
	}
	selected, err := selectRepos(s.home.Team, names, nil)
	if err != nil {
		return result, err
	}
	if len(selected) == 0 {
		return noRepos(out, result)
	}
	targets, err := clone.Targets(selected, s.home.Personal.Protocol)
	if err != nil {
		return result, err
	}
	for _, target := range targets {
		fixed, err := fixOne(ctx, out, git, s.home.Root, target)
		if err := result.record(out, target.Repo.Name, err); err != nil {
			return result, err
		}
		if err != nil {
			continue
		}
		if fixed {
			result.Done = append(result.Done, target.Repo.Name)
			continue
		}
		result.Skipped = append(result.Skipped, target.Repo.Name)
	}
	return result.finish(out)
}

// fixOne changes origin only when it differs from the expected URL by
// protocol alone; every other difference is reported and left as it is.
func fixOne(ctx context.Context, out Output, git *gitx.Git, root string, t clone.Target) (bool, error) {
	status, err := checkout.Inspect(ctx, git, root, t.Repo.Path, t.URL)
	if err != nil {
		return false, err
	}
	switch status.State {
	case checkout.OK:
		fmt.Fprintf(out.Out, "unchanged %s: origin is already %s\n", t.Repo.Name, t.URL)
		return false, nil
	case checkout.Missing:
		fmt.Fprintf(out.Out, "unchanged %s: not cloned at %s\n", t.Repo.Name, t.Repo.Path)
		return false, nil
	case checkout.PathConflict:
		return false, apperr.ForRepo(apperr.PathConflict, t.Repo.Name, "%s", status.Detail)
	}
	if !status.HasOrigin || !giturl.OnlyProtocolDiffers(status.Origin, t.URL) {
		message := clone.MismatchMessage(t, status) + "; it differs by more than the protocol, so fix it yourself"
		return false, apperr.ForRepo(apperr.RemoteMismatch, t.Repo.Name, "%s", message)
	}
	target := filepath.Join(root, filepath.FromSlash(t.Repo.Path))
	if _, err := git.Run(ctx, "", "-C", target, "remote", "set-url", "origin", t.URL); err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, apperr.ForRepo(apperr.RemoteMismatch, t.Repo.Name, "git remote set-url failed: %v", err)
	}
	fmt.Fprintf(out.Out, "fixed %s: origin %s -> %s\n", t.Repo.Name, status.Origin, t.URL)
	return true, nil
}
