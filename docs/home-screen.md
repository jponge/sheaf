# Home screen — full specification

This is the detailed specification of the home screen. The
[README](../README.md#the-home-screen) has the summary.

## Columns

The overview shows columns REPO, BRANCH, AGE, STATE.

Rows are grouped by repository (primary first, problem rows last): REPO is
shown on every row, faint when it repeats the visible row above (with a
filter, the row above among those it shows), except on the first row on
screen when the list is scrolled. Faint is a text style: on a terminal
without styles (`TERM=dumb`), every row shows the name alike.

There is no DIR column: the directory of a checkout is the one sheaf
derives from BRANCH (the branch or tag normalized as in
[Repository layout](../README.md#repository-layout), e.g. `feat-x` for
`feat/x`, or `main` for the primary checkout of `main`), except when
BRANCH is followed by a faint `(in <dir>)`, e.g. `fix/x-v2 (in fix-x)`: a
directory that differs, a detached checkout (`(detached 1a2b3c4) (in
exp)`), a worktree outside the repository directory
(`(in <dir>, outside)`) or a problem row (`- (in <dir>)`). The filter
matches every directory, shown or not, and the branch with its `(in <dir>)`
as shown (e.g. `v2 (in fix`).

### AGE

The age of the last commit of the checkout (the author date of HEAD, as
`git log` shows it; a rebase keeps it), rounded down: `now` under a minute,
then minutes (`5m`), hours (`3h`), days (`2d`), weeks under 30 days (`4w`),
months of 30 days up to `11mo`, then years of 365 days (`1y` from
360 days, `2y`). Empty on problem rows, error rows, for a branch without
commits (unborn) and when the commit cannot be read.

### STATE

`clean` or `dirty` (anything not committed, untracked files included),
followed by `↑N ↓M`, the commits to push and to pull relative to the
upstream as of the last fetch (e.g. `clean, ↑2 ↓1`; a zero side is
omitted, nothing is shown when in sync), or by `upstream gone` or
`no upstream`. A pull request worktree whose branch tracks
`refs/pull/<n>/head` (what `wt pr` sets up for a pull request from a fork;
git sees no upstream) shows `PR #<n>` instead, followed by the arrows
relative to the pull request head recorded by the last `wt pr` (e.g.
`clean, PR #7 ↑1`).

STATE is coloured by its worst part: red for a divergence (`↑` and `↓`),
`upstream gone`, errors and problem rows; yellow for local changes or
commits to push or pull (`dirty`, `↑`, `↓`); faint for `no upstream`;
green otherwise (clean, in sync or detached).

### Truncation

In a narrow terminal, BRANCH is truncated (with `…`), the `(in <dir>)`
part first (down to five characters and `…`, e.g. `(in f…`; left out when
that does not fit), then the branch, down to 8 columns, so that STATE
fits; lines that still do not fit are cut at the right, ending with `…`
(as in every view of the TUI). The title (`sheaf: <bundle>`) and that of
the report view show the home directory as `~`; commands in hints keep
absolute paths, so that they can be pasted.

## Status line

Below the table, the status line gives the number of rows selected, the
number shown by the filter (`N shown`) and the scroll position
(`rows a-b of n`), then the message: the outcome of the last action, or
why a key was refused. The message wins: `N shown` and the scroll position
are left out when they would cut it, and a message that does not fit after
the number selected wraps to a second line (after the parts that leave it
whole), cut with `…` only beyond it. On a problem row, the message is the
whole problem (the table may cut it), until the cursor moves or a key gets
another answer.

## Hyperlinks

On a terminal (not with `TERM=dumb`), the names of the repositories hosted
on github.com are hyperlinks to their page (for a clone of your fork, the
repository, as `sheaf browse` opens it), and `PR #<n>` in STATE to the
pull request (OSC 8 sequences: most terminals open them with a ctrl- or
cmd-click; others show the text alone). Repositories on other hosts,
including SSH aliases of github.com, have no link.

## Mouse

The overview and the report view turn on the terminal's mouse reporting
(clicks are ignored), which is off again in the other views and once sheaf
ends. While it is on, dragging no longer selects text: most terminals
still select it with a modifier held, usually shift (option in iTerm2).
Not with `TERM=dumb`.

## Report view

Actions run on the normal screen. What the action prints (the report of
`doctor`, summaries, notes, warnings, errors) appears there as it runs, as
for the command alone, and stays there as a log you see after quitting or
after an interruption. It is then shown again (except for `b`, whose
outcome fits in the overview's message) in a report view on the alternate
screen, titled `sheaf <action>: <bundle>`, whether the action succeeded,
failed or changed nothing. Lines wider than the terminal wrap, their
continuation lines indented under the text (after the level word or a
short label, e.g. `OK`, `done`, `hint:`; by 2 columns after a path).

Up/down (k/j) and the mouse wheel scroll it, pgup/pgdown (b/space) by a
page, home/end (g/G) jump to the top or the bottom; q, esc or enter
returns to the overview (other keys are ignored), ctrl+c exits with 130. An
action cancelled in its dialog, menu or prompt (enter in the `sync` menu
with nothing selected counts as cancelled) shows no report view, unless it
printed something (e.g. the warnings of `sync` before its menu; progress
lines such as `listing repositories of acme...` do not count). q, esc and
enter pressed during the first quarter second of the view (e.g. typed while
the action ran) are ignored, so the report is not skipped unseen.

## Outcome messages

The overview then shows the outcome: the counts of the command's summary,
without the zero ones (e.g. `update: 1 fast-forwarded, 1 skipped
(diverged)`, `wt rm: 2 removed, 1 refused`, `prune: 1 removed`,
`sync: 1 added`, `doctor: 2 warnings` or `doctor: all OK`), followed by
`(see report)` when some failed (`sync: 2 added, 1 failed (see report)`),
`prune: nothing to prune` when nothing changed, `add failed: ...`,
`<action>: done` for the others; quitting afterwards still exits with
0. The selection is kept, except after an update, fetch or removal of the
selected rows that succeeded.

## Ctrl-C during actions

Ctrl-C during an action (in its progress view, which says `^C cancel`, its
dialogs, menus or prompt, or while it prints on the normal screen) cancels
the action, not sheaf: its work is interrupted as for the command alone
(see [Interruption](../README.md#interruption-ctrl-c)), the report view
shows what it printed (none when it printed nothing, e.g. Ctrl-C in its
prompt), then the overview comes back with `<action>: interrupted` (e.g.
`fetch: interrupted`) and the selection kept. A second Ctrl-C during the
same action is the emergency stop, which ends sheaf with 130. Ctrl-C in
the overview or the report view exits with 130.

## Key help

The key help below the table is one short line (`space toggle · a/n
all/none · enter cd · u update · f fetch · ? more · q quit`, with
`enter path` without the shell function). `?` shows the full list (with
`/`, movement and every action), and the next overviews keep that choice
until `?` is pressed again. The selection menus of the commands (e.g.
`sync`, `init`) work the same way: their short line lists space, `a`, `n`,
enter, `? more` and esc/q, and `?` shows the others (`/`, movement).

## Alternate screen

The overview is drawn on the terminal's alternate screen, so each one
starts on a clear screen. Actions run with the TUI of the corresponding
command (progress view, confirmation dialogs, menus, prompt) on the normal
screen.

## `w` prompt details

A prompt asks for a branch (an existing local or remote one, else a new
branch from the default branch, as `wt add`), ctrl+t switches to a tag,
then to a GitHub issue (`#` typed first in the branch mode switches to the
issue directly). Up to five candidates are listed under the input: local
branches and the branches of `origin` (for a clone of your fork, of
`origin` and `upstream`), or tags, read from the local refs (nothing is
fetched), or the first 200 open issues with their titles, most recently
updated first (listed by gh; for a clone of your fork, those of the
reference repository); the prompt does not wait for them.

The candidates are those containing the text (case-insensitively, in issue
titles too), the ones starting with it first, branches and tags in byte
order (uppercase before lowercase). ↑/↓ select a candidate and tab takes
it. The rest of the selected candidate, when it starts with the text
(case-sensitively), else of the first one that does, is shown faint after
the cursor: → or ctrl+e accepts it. Enter confirms the text as typed, not
the selected candidate.

In the issue mode, the text must be a number (`#123` also accepted;
anything else is refused and the prompt stays open): the title of that
issue is shown under the input, or, for a number that is not in the list,
`not among the first 200 open issues: wt add --issue checks it` (still
accepted: enter runs `wt add --issue`, which refuses a pull request or an
issue that does not exist, and warns about a closed one); when the issues
cannot be listed (gh missing or not logged in, issues disabled, a
repository not on GitHub), one line says why.
