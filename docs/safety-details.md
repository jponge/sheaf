# Safety model — detailed rules

This is the full specification of the safety rules. The
[README](../README.md#safety-model) has the summary.

## Hint formatting

In plain mode, nothing is deleted without `--yes` (`remove`, `wt rm`,
`sync --remove-gone`); `prune` without `--yes` is a dry run. sheaf never
prompts in plain mode: missing input is an error. In TUI mode, a dialog
shows what will be deleted and asks for confirmation unless `--yes` is
given.

The hints of refusals and of `prune` give the complete command to run
(e.g. with `--force`, `-D` or `--offline`).

### `--yes` propagation

When `remove`, `wt rm` or `prune` was run with `--yes` in plain mode, the
hints that run the refused removal again with `--force` or `-D`, the
`wt rm` hint of a worktree that `prune` kept, and the
`prune --include-branches` hint include `--yes`, so that they run as
printed; such a hint always names the bundle with `--bundle <root>`, so
that pasted in another bundle it still acts on this one. So do the other
hints that carry `--yes`: the "needs confirmation" hints of `remove` and
`wt rm` in plain mode, the dry-run hint of `prune`, and the
`sync --remove-gone --yes` hints of `sync`.

Every other hint leaves `--yes` out, so that the pasted command asks for
confirmation (a dialog in TUI mode, a hint with `--yes` in plain mode),
and names the bundle only when `--bundle` was given. That is the case in
TUI mode, without `--yes`, and always for the `--offline` hints (offline,
the stale remote-tracking refs that the failed fetch could not refresh
count, so the plan must be confirmed again), the hints about pull request
worktrees that `prune` skips (and about tag worktrees, in its `--json`
skips), the `sheaf remove` hints of `sync --remove-gone` (its `--yes`
confirms removing gone repositories, not forcing past their risks) and
the `sheaf remove` that `wt rm` suggests for a primary checkout.

## Fetch-first details

`remove`, `wt rm` and `prune` fetch before deciding, so that commits whose
remote branch was deleted count as unpushed. `--offline` skips the fetch
and decides on the remote-tracking refs of the last fetch (possibly stale).
For a fork, when your fork is gone or with `--offline`, its
remote-tracking refs are not trusted (not pushed, not a merge target).

Only the remotes sheaf fetches count: `origin` (`upstream` and your fork
for a fork). sheaf never fetches other remotes, so their remote-tracking
refs may be stale (a branch deleted there, a remote that no longer exists)
and are never trusted, with or without `--offline`: commits only on them
count as unpushed (push to `origin`, or use `--force` or `-D`).

Of a trusted remote, only the refs its fetch writes and prunes count: the
destinations of its fetch refspecs (`remote.<name>.fetch`, by default
`refs/remotes/<name>/*`, as configured in the primary checkout, where sheaf
fetches), not the refs of other remotes inside them (e.g. of a remote named
`origin/x`); a remote with a negative refspec (`^...`) is not trusted at
all.

In a nested repository, which is fetched with `git fetch --all`, the same
applies to the remotes that command fetches (not those with
`remote.<name>.skipFetchAll`, nor those whose URL, after `insteadOf`
rewriting, is inside the deleted tree), also with `--offline`. The
refusals about unpushed branches (`remove`) and unmerged branches
(`wt rm -d`, `prune --delete-branches`) name the untrusted refs that hold
the commits; the others (detached HEAD, nested repositories) do not.
`sync` does not accept `--offline`.

## Data at risk (refused unless `--force`)

- `remove`: uncommitted changes, untracked files, stashes, unpushed commits
  in any checkout or worktree; entries of the repository directory that
  belong to no checkout (OS files such as `.DS_Store` excepted); nested
  repositories (also inside ignored directories) that are dirty, have
  stashes, unpushed commits or no remote, or whose fetch failed (their
  remote state is unknown); a remote repository that no longer exists.
  Commits reachable from a pull request head recorded by `wt pr` count as
  pushed (with `--offline`, as of its last fetch).
- `wt rm`: uncommitted changes, untracked files, commits only on a detached
  HEAD in that worktree.
- `sync --remove-gone`: as `remove`; in addition, a gone repository whose
  remote still answers (a likely gh token scope issue) is refused unless
  `--force`. When more than half of an organization's tracked repositories
  (more than one) look gone, removal also needs `--allow-mass-removal`.

Commits reachable only from local tags are reported but never block (as
for ignored files, the line says "informational, not blocking"): tags
fetched from a remote cannot be told apart from local ones.

## Never overridden by `--force`

- the working directory is inside the repository or worktree to delete;
- locked worktrees (`git worktree unlock` first);
- worktrees outside the repository directory, and worktrees of another
  repository inside it (`remove`). For `remove`, outside means not inside
  `<bundle>/<repo>` at any depth (a worktree deeper inside is removed with
  the directory); for `wt rm` and `prune`, it means not a direct child of
  `<bundle>/<repo>/` (by its path or its resolved path), so a worktree such
  as `<repo>/group/x` is refused there;
- a missing primary checkout or a repository directory that is a symbolic
  link (`remove`); a worktree whose directory is missing (`wt rm`: run
  `git worktree prune`);
- a failed fetch of `origin` (for a fork: of `upstream` or of your fork),
  except, for `remove` and `sync --remove-gone`, a remote that appears to
  be gone (data at risk, see above); for `wt rm` a gone `origin` or
  `upstream` is a failed fetch too, while a gone fork is not (its
  remote-tracking refs are just not trusted). `--offline` decides on local
  data instead. The failed fetch of a nested repository is not one of
  these: it is data at risk, which `--force` overrides (`remove`, `wt rm`);
- the primary checkout in `wt rm` (use `sheaf remove`).

`remove` only deletes inside `<bundle>/<repo>`, a real directory directly
under the bundle root; symbolic links inside it are removed, not followed.
It checks the plan again under `.sheaf.lock` after confirmation.

## Branch deletion

Mirrors `git branch -d/-D`. `wt rm -d` deletes the branch only if it is
merged into its own upstream or into `origin/<default>` (`upstream/<default>`
for a fork), or contained in another ref (an upstream or ref of a remote
sheaf does not fetch does not count, see above); `-D` deletes it even if
unmerged (its commits are lost). When `wt rm -d` finds the branch unmerged,
it refuses the whole removal: the worktree is not removed either.
`prune --delete-branches` instead removes the worktree and keeps the
unmerged branch. `--force` only concerns the worktree's own data, never the
branch. Tags of tag worktrees are always kept.

## Prune

`prune` has no `--force`: a worktree with uncommitted changes or untracked
files is kept (ignored files do not block it). It never touches the primary
checkout, worktrees outside the repository directory (not a direct child
of it, see above), locked worktrees, tag worktrees (never candidates, so
its text output does not mention them; `--json` lists them in `skipped`),
or `wt pr` branches. A branch without commits of its own is never
considered merged; a branch being rebased or bisected counts as in use.
