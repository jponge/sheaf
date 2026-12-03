package cli

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jponge/sheaf/internal/gitx"
	"github.com/jponge/sheaf/internal/hosting"
	"github.com/jponge/sheaf/internal/ops"
	"github.com/spf13/cobra"
)

// completionTimeout bounds one completion request; completions never touch
// the network (except gh for wt add --issue): this guards against a stuck
// git or gh.
const completionTimeout = 5 * time.Second

// completionIssueLimit is the number of issues wt add --issue completes.
const completionIssueLimit = 200

// installCompletions attaches the dynamic completion functions to the
// commands registered on root, by command path, so the commands themselves
// do not know about completion. Completion functions never print errors and
// never use the network (except gh, for the issues of wt add --issue): when
// anything fails they offer no candidates. The bundle is the one of the
// --bundle flag if it is on the command line, else the one around the
// working directory.
func installCompletions(root *cobra.Command, d Deps) { _ = installCompletionsReport(root, d) }

// installCompletionsReport does the work of installCompletions and returns
// the targets (command paths, "path --flag") it did not find; tests require
// it to be empty so that a renamed command cannot silently lose completion.
func installCompletionsReport(root *cobra.Command, d Deps) []string {
	k := completer{d}
	var missing []string
	find := func(path []string) *cobra.Command {
		c, _, err := root.Find(path)
		if err != nil || c == root || c.Name() != path[len(path)-1] {
			missing = append(missing, strings.Join(path, " "))
			return nil
		}
		return c
	}
	argsOf := func(path []string, fn cobra.CompletionFunc) {
		if c := find(path); c != nil {
			c.ValidArgsFunction = fn
		}
	}
	flagOf := func(path []string, flag string, fn cobra.CompletionFunc) {
		if c := find(path); c != nil {
			if c.Flags().Lookup(flag) == nil {
				missing = append(missing, strings.Join(path, " ")+" --"+flag)
				return
			}
			_ = c.RegisterFlagCompletionFunc(flag, fn)
		}
	}

	// --bundle takes a directory.
	if root.PersistentFlags().Lookup("bundle") != nil {
		_ = root.RegisterFlagCompletionFunc("bundle", cobra.FixedCompletions(nil, cobra.ShellCompDirectiveFilterDirs))
	} else {
		missing = append(missing, "--bundle")
	}
	// Commands without positional arguments must not offer files.
	for _, p := range [][]string{{"version"}, {"status"}, {"update"}, {"fetch"}, {"sync"},
		{"completion"}, {"completion", "bash"}, {"completion", "zsh"}, {"completion", "fish"}} {
		argsOf(p, cobra.NoFileCompletions)
	}
	for _, f := range []string{"repo", "as"} { // names on the hosting service, not in the bundle
		flagOf([]string{"add"}, f, cobra.NoFileCompletions)
	}

	argsOf([]string{"shell-init"}, k.positional(func(_ *cobra.Command, args []string) []string {
		if len(args) == 0 {
			return shells
		}
		return nil
	}))
	argsOf([]string{"remove"}, k.positional(k.repoOnly))
	argsOf([]string{"browse"}, k.positional(k.repoOnly))
	argsOf([]string{"worktree", "list"}, k.positional(k.repoOnly))
	argsOf([]string{"worktree", "add"}, k.positional(func(c *cobra.Command, args []string) []string {
		if c.Flags().Changed("tag") || c.Flags().Changed("issue") { // the only positional argument is the repository
			return k.repoOnly(c, args)
		}
		switch len(args) {
		case 0:
			return append(k.repos(c), k.branchesToAdd(c, "")...)
		case 1:
			return k.branchesToAdd(c, args[0])
		}
		return nil
	}))
	argsOf([]string{"worktree", "remove"}, k.positional(func(c *cobra.Command, args []string) []string {
		switch len(args) {
		case 0:
			return append(k.repos(c), k.worktrees(c, "", true, kindAny)...)
		case 1:
			return k.worktrees(c, args[0], true, kindAny)
		}
		return nil
	}))
	argsOf([]string{"path"}, k.positional(func(c *cobra.Command, args []string) []string {
		switch len(args) {
		case 0:
			if repo, _ := c.Flags().GetString("repo"); repo != "" {
				return k.worktrees(c, repo, false, kindAny)
			}
			return append(k.repos(c), k.worktrees(c, "", false, kindAny)...)
		case 1:
			if repo, _ := c.Flags().GetString("repo"); repo == "" {
				return k.worktrees(c, args[0], false, kindAny)
			}
		}
		return nil
	}))

	for _, p := range [][]string{{"status"}, {"update"}, {"run"}, {"fetch"}, {"path"}} {
		flagOf(p, "repo", k.flag(func(c *cobra.Command, _ []string) []string { return k.repos(c) }))
	}
	selector := func(kind targetKind, excludePrimary bool) cobra.CompletionFunc {
		return k.flag(func(c *cobra.Command, args []string) []string {
			repo, _ := c.Flags().GetString("repo")
			if repo == "" && len(args) > 0 {
				repo = args[0]
			}
			return k.worktrees(c, repo, excludePrimary, kind)
		})
	}
	flagOf([]string{"path"}, "branch", selector(kindBranch, false))
	flagOf([]string{"path"}, "dir", selector(kindDir, false))
	flagOf([]string{"worktree", "remove"}, "branch", selector(kindBranch, true))
	flagOf([]string{"worktree", "remove"}, "dir", selector(kindDir, true))
	flagOf([]string{"worktree", "add"}, "tag", k.flag(func(c *cobra.Command, args []string) []string {
		repo := ""
		if len(args) > 0 {
			repo = args[0]
		}
		return k.tagsToAdd(c, repo)
	}))
	flagOf([]string{"worktree", "add"}, "issue", func(c *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		repo := ""
		if len(args) > 0 {
			repo = args[0]
		}
		issues, ok := k.issues(c, repo)
		dir := cobra.ShellCompDirectiveNoFileComp
		if ok { // the order of the hosting service: most recently updated first
			dir |= cobra.ShellCompDirectiveKeepOrder
		}
		return filterCandidates(issues, toComplete), dir
	})
	for _, p := range [][]string{{"add"}, {"sync"}} {
		flagOf(p, "org", k.flag(func(c *cobra.Command, _ []string) []string { return k.orgs(c) }))
	}
	return missing
}

type targetKind int

const (
	kindAny targetKind = iota
	kindBranch
	kindDir
)

type completer struct{ d Deps }

// positional wraps a candidate function into a ValidArgsFunction.
func (k completer) positional(fn func(c *cobra.Command, args []string) []string) cobra.CompletionFunc {
	return func(c *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return filterCandidates(fn(c, args), toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// flag wraps a candidate function into a flag completion function.
func (k completer) flag(fn func(c *cobra.Command, args []string) []string) cobra.CompletionFunc {
	return k.positional(fn)
}

func (k completer) repoOnly(c *cobra.Command, args []string) []string {
	if len(args) == 0 {
		return k.repos(c)
	}
	return nil
}

// filterCandidates returns the names (without duplicates, in their order)
// whose value, the part before a TAB and a description, starts with typed;
// when none does, those whose value contains typed, ignoring case: "muti"
// completes smallrye-mutiny. The shell scripts let these through (see
// cmd_shell.go): bash and zsh would otherwise keep only prefix matches, fish
// matches substrings itself.
func filterCandidates(names []string, typed string) []string {
	value := func(n string) string { v, _, _ := strings.Cut(n, "\t"); return v }
	var out []string
	for _, n := range names {
		if strings.HasPrefix(value(n), typed) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	if out != nil {
		return out
	}
	lower := strings.ToLower(typed)
	for _, n := range names {
		if strings.Contains(strings.ToLower(value(n)), lower) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func completionContext(c *cobra.Command) (context.Context, context.CancelFunc) {
	ctx := c.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, completionTimeout)
}

func (k completer) workspace(c *cobra.Command) *ops.Workspace {
	w, err := openWorkspace(c, k.d)
	if err != nil {
		return nil
	}
	return w
}

func (k completer) repos(c *cobra.Command) []string {
	w := k.workspace(c)
	if w == nil {
		return nil
	}
	var names []string
	for _, r := range w.Bundle().Repositories {
		names = append(names, r.Name)
	}
	return names
}

func (k completer) orgs(c *cobra.Command) []string {
	w := k.workspace(c)
	if w == nil {
		return nil
	}
	var names []string
	for _, s := range w.Bundle().Sources {
		names = append(names, s.Org)
	}
	return names
}

// listing resolves repoArg (empty: inferred from the working directory) and
// lists its checkouts.
func (k completer) listing(c *cobra.Command, repoArg string) (*ops.Workspace, string, []ops.WorktreeInfo) {
	w := k.workspace(c)
	if w == nil {
		return nil, "", nil
	}
	wd, err := k.d.getwd()
	if err != nil {
		return nil, "", nil
	}
	rc, err := ops.ResolveRepo(w, repoArg, wd)
	if err != nil {
		return nil, "", nil
	}
	ctx, cancel := completionContext(c)
	defer cancel()
	infos, _, err := ops.ListWorktrees(ctx, w, rc.Name)
	if err != nil {
		return nil, "", nil
	}
	return w, rc.Name, infos
}

// worktrees returns the branch and directory names of the checkouts of the
// repository (see listing); the primary checkout is left out when
// excludePrimary is set, and so are missing (prunable) ones unless it is.
func (k completer) worktrees(c *cobra.Command, repoArg string, excludePrimary bool, kind targetKind) []string {
	_, _, infos := k.listing(c, repoArg)
	var names []string
	for _, in := range infos {
		if in.Primary && excludePrimary || in.Prunable && !excludePrimary {
			continue
		}
		if kind != kindBranch && in.Dir != "" {
			names = append(names, in.Dir)
		}
		if kind != kindDir && in.Branch != "" {
			names = append(names, in.Branch)
		}
		if kind == kindAny && in.Tag != "" {
			names = append(names, in.Tag)
		}
	}
	slices.Sort(names)
	return names
}

// branchesToAdd returns the branches `worktree add` can create a worktree
// for: the local branches and origin's branches (upstream's too for a
// repository with a fork; from the refs already in
// the primary checkout, no fetch) that are not checked out anywhere, and not
// the default branch (it lives in the primary checkout).
func (k completer) branchesToAdd(c *cobra.Command, repoArg string) []string {
	w, repo, infos := k.listing(c, repoArg)
	if w == nil || len(infos) == 0 || !infos[0].Primary {
		return nil
	}
	taken := map[string]bool{}
	for _, in := range infos {
		taken[in.Branch] = true
	}
	remotes := gitx.OriginRemotes.BranchSearch()
	for _, r := range w.Bundle().Repositories {
		if r.Name == repo {
			taken[r.DefaultBranch] = true
			remotes = ops.RemotesOf(r).BranchSearch()
		}
	}
	ctx, cancel := completionContext(c)
	defer cancel()
	args := []string{"for-each-ref", "--format=%(refname)", "refs/heads"}
	for _, rem := range remotes {
		args = append(args, "refs/remotes/"+rem)
	}
	out, err := gitx.Run(ctx, infos[0].Path, args...)
	if err != nil {
		return nil
	}
	var names []string
	seen := map[string]bool{}
	for ref := range strings.SplitSeq(out, "\n") {
		b := strings.TrimPrefix(ref, "refs/heads/")
		if b == ref {
			b = ""
			for _, rem := range remotes {
				if s, ok := strings.CutPrefix(ref, "refs/remotes/"+rem+"/"); ok {
					b = s
					break
				}
			}
		}
		if b != "" && b != "HEAD" && !taken[b] && !seen[b] {
			seen[b] = true
			names = append(names, b)
		}
	}
	slices.Sort(names)
	return names
}

// tagsToAdd returns the local tags of the repository (see listing; no
// fetch) that no worktree is pinned to, for `worktree add --tag`.
func (k completer) tagsToAdd(c *cobra.Command, repoArg string) []string {
	w, _, infos := k.listing(c, repoArg)
	if w == nil || len(infos) == 0 || !infos[0].Primary {
		return nil
	}
	taken := map[string]bool{}
	for _, in := range infos {
		if in.Tag != "" {
			taken[in.Tag] = true
		}
	}
	ctx, cancel := completionContext(c)
	defer cancel()
	out, err := gitx.Run(ctx, infos[0].Path, "for-each-ref", "--format=%(refname)", "refs/tags")
	if err != nil {
		return nil
	}
	var names []string
	for ref := range strings.SplitSeq(out, "\n") {
		if t, ok := strings.CutPrefix(ref, "refs/tags/"); ok && t != "" && !taken[t] {
			names = append(names, t)
		}
	}
	slices.Sort(names)
	return names
}

// issues returns the open issues of the repository (see ops.ResolveRepo),
// "<number>\t<title>" in the order of the hosting service, for `worktree add
// --issue`: those of the reference repository for a clone of your fork,
// none for a repository that is not on GitHub (gh is not run). ok reports
// whether the hosting service answered (possibly with a truncated list).
func (k completer) issues(c *cobra.Command, repoArg string) (candidates []string, ok bool) {
	w := k.workspace(c)
	if w == nil {
		return nil, false
	}
	wd, err := k.d.getwd()
	if err != nil {
		return nil, false
	}
	rc, err := ops.ResolveRepo(w, repoArg, wd)
	if err != nil {
		return nil, false
	}
	r, found := w.Bundle().Repository(rc.Name)
	if !found || !ops.OnGitHub(*r) {
		return nil, false
	}
	owner, name, _ := strings.Cut(r.Slug, "/")
	ctx, cancel := completionContext(c)
	defer cancel()
	issues, err := k.d.hosting().Issues(ctx, owner, name, completionIssueLimit)
	if err != nil && !errors.Is(err, hosting.ErrPossiblyTruncated) {
		return nil, false
	}
	for _, is := range issues {
		candidates = append(candidates, cobra.CompletionWithDesc(strconv.Itoa(is.Number), oneLine(is.Title)))
	}
	return candidates, true
}

// oneLine returns s without its format characters (invisible: bidi
// controls, zero-width spaces, byte order marks) and with each run of
// control characters and white space replaced by one space, without
// leading or trailing space: a completion description must not contain a
// tab or a newline (they separate the value from the description, and the
// candidates), nor reorder or hide what the shell shows.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }), " ")
}
