# sheaf — design reference

This document captures the design decisions, architecture and recurring
pitfalls of the sheaf codebase. It is the companion to
[AGENTS.md](AGENTS.md) (working rules for contributors and coding agents)
and [BACKLOG.md](BACKLOG.md) (open items).

## Decisions taken

| Topic | Decision |
|---|---|
| Dependencies | `spf13/cobra`, `charmbracelet/bubbletea`, `bubbles`, `lipgloss`, `go.yaml.in/yaml/v3` (maintained successor of gopkg.in/yaml.v3, approved 2026-10-14). Tests: stdlib `testing` only. Nothing else without asking. |
| Module / Go | `github.com/jponge/sheaf`, Go 1.27 |
| Repo directory | `<bundle>/<repo>/`; a name clash across owners is an error unless `--as <dir>` is given |
| Primary checkout | the directory `<bundle>/<repo>/<default-branch-normalized>/`; it may have any branch checked out (temporary switches in the primary are a normal workflow) |
| Worktrees | `<bundle>/<repo>/<branch-normalized>/` as siblings of the primary; created with `git worktree add` from the primary |
| Normalization | `/` and other path-unsafe characters → `-`, consecutive `-` collapsed; collisions (e.g. `feat/a-b` vs `feat-a/b`) are detected and refused |
| update | one fetch per repository, then `git merge --ff-only @{upstream}` in each checkout (only checked-out branches move); skip and report when the tree is dirty (staged or unstaged), there is no upstream, or the branch has diverged |
| remove | refuses when any checkout/worktree has uncommitted changes, stashes, unpushed commits (commits of a recorded `wt pr` head count as pushed), unknown entries, or the remote is gone; `--force` overrides only these. Never overridden: working directory inside, repository directory a symlink, no or several primaries, locked worktrees, worktrees outside the directory or of other repositories inside it, unreadable directories in unknown entries, other fetch failures |
| UI mode | TUI when stdin+stdout are TTYs; plain CLI otherwise or with `--no-tui`. In CLI mode every TUI choice has a flag equivalent; missing required input is an error, never a prompt |
| Bundle discovery | walk up from CWD to the first directory containing `sheaf.yaml`; `--bundle <dir>` overrides |
| adopt | a plain clone `foo/` is moved to `foo/<default-branch-normalized>/` whatever branch it has checked out (never switched, see the design decision of 2026-10-14); existing linked worktrees fixed with `git worktree repair`; refuse if the target exists |
| Org listing | archived repos hidden unless `--include-archived`; forks listed and marked |
| Primary checkout model | The primary checkout is a *directory* (`<repo>/<normalized default>/`) that may have any branch checked out. adopt/init move or rename into `<repo>/<default-dir>/` and never switch branches or create worktrees. Laid-out detection keys on the default branch, not the checked-out one. `update` fast-forwards only checked-out branches. `wt add <default>` while the primary is off-default is refused with a switch-back hint. |
| Fork push | Forked repos keep git's default push behaviour (no `remote.pushDefault` set by sheaf). |
| Trusted remotes | Only the remotes sheaf fetches count for push/merge decisions: `origin` (or `upstream` + fork). Extra remotes' refs may be stale and are never trusted. See B58/B61. |

## Architecture

```
cmd/sheaf/            main.go only
internal/bundle/      sheaf.yaml model, Load/Save, Find (walk up), layout & name normalization
internal/gitx/        thin exec wrapper over git: clone, default branch, status (porcelain v2), ahead/behind,
                      stash count, worktree add/list/remove/repair, fetch (one remote, all remotes, explicit
                      refspecs), fast-forward of a checkout to its upstream after the fetch (merge --ff-only),
                      deletion risks, per-command query cache
internal/hosting/     interface Hosting { ListRepos, Repo, PR, CurrentUser, ListForks }; gh CLI impl (gh repo
                      list/view --json, gh api user); in-memory Fake for tests in the subpackage
                      hosting/hostingtest (like net/http/httptest)
internal/ops/         use cases, UI-agnostic; emit progress events (repo, worktree, phase, message, error) on a channel;
                      bounded-parallel executor (-j N, default NumCPU)
internal/tui/         bubbletea models: multi-select (filter, select all/none), progress view over ops events, confirm dialog
internal/cli/         cobra commands; chooses TUI or plain renderer
internal/testutil/    fixtures: local bare "origin" repos with commits/branches in t.TempDir(), file:// clone URLs,
                      isolated HOME / GIT_CONFIG_GLOBAL so tests never read the user's git config
```

The source of truth for worktrees is git (`git worktree list --porcelain`), not `sheaf.yaml`, which avoids the two drifting apart.

### `sheaf.yaml` (v1)

```yaml
version: 1
sources:                     # tracked by `sync`
  - org: smallrye
    exclude: [legacy-thing]  # deliberately declined; sync stops proposing them
repositories:
  - name: boiler-vroom       # directory name
    slug: jponge/boiler-vroom
    url: git@github.com:jponge/boiler-vroom.git
    default_branch: main
    origin: explicit         # explicit | org:<name> | adopted
    host: gitlab.com         # optional; omitted = github.com, "local" for file:// origins; gh features skip non-GitHub repos
    fork:                    # optional: your fork, cloned as origin (the repository above is then upstream)
      slug: jponge-fork/boiler-vroom
      url: git@github.com:jponge-fork/boiler-vroom.git
```

## Takeaways

### What worked

- Test-first plus a separate adversarial reviewer per step: reviews found
  ~20 blocking defects that green test suites had missed, almost all
  data-loss paths in destructive commands (remove, sync --remove-gone,
  prune, wt rm -d, adopt).
- Mutation checks ("break the code, does a test fail?") repeatedly exposed
  vacuous or weak tests.
- Registration hooks in separate files (`cmd_*.go`) let parallel agents
  work without editing the same file.

### Recurring defect classes

Check these first when touching related code:

- **Inherited environment:** `GIT_*` variables from hooks, user git config
  (`status.showUntrackedFiles`, `pull.ff`, `autocrlf`), locale. Isolate
  tests and sanitize child envs.
- **Remote-state assumptions:** stale remote-tracking refs, remotes that
  vanished, listings incomplete because of auth scope. Never treat absence
  in a listing as proof of deletion; confirm, and treat "remote gone" as a
  data risk.
- **Git discovery:** walking up into an enclosing repository when a checkout
  lost its `.git`.
- **Process lifetime:** kill process groups (Setsid + SIGTERM, then
  SIGKILL), `WaitDelay` false failures, SIGPIPE, temp files on emergency
  exit.
- **Hidden git state:** branches being rebased/bisected (detached HEAD),
  reftable HEAD placeholders, skip-worktree/assume-unchanged files, nested
  and bare repositories, FETCH_HEAD shared between processes.
- **Terminal I/O:** library init-time terminal queries (bubbletea v1),
  query replies leaking after exit (v2), escaping in completion scripts.

### What to do differently

- Settle the core domain model before building on it: the "primary checkout
  is a directory on any branch" correction came after adopt had been built
  around "primary is on the default branch" and cost a rework.
- Give every agent an explicit rule against touching real external tools in
  tests (one test run reached the real `gh auth status`).
- Paste-friendly commands for the user: short lines, no multi-line blocks
  (terminal wrapping broke fish input twice).
- Prefer targeted re-reviews over full ones after a blocking fix.
