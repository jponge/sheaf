# Terminal controls — detailed rules

This is the full specification of terminal control behaviour. The
[README](../README.md#tui-and-plain-mode) has the summary.

## Colour details

Colours are used only outside plain mode (standard input and output on
terminals, no `--no-tui`), never in plain mode, when the output is not a
terminal, or with `--json` (standard output and error). They are dropped
when `NO_COLOR` is non-empty or `CLICOLOR=0` (without `CLICOLOR_FORCE`);
bold and faint are kept.

Besides the TUI itself, the level words of what commands print are
coloured, OK green, INFO faint, WARN yellow, FAIL red: `OK`, `INFO`,
`WARN`, `FAIL` of `doctor`; `done`, `skipped`, `failed` of summaries (and
`fast-forwarded`, `up to date`, `pinned` of `update`); the `warning:` and
`note:` markers; `clean`, `dirty`, `error:` and `problem:` of `status`
(the whole STATE of its compact table). The report view of the home screen
colours them the same way.

## Working indicator

When standard error is a terminal, a spinner line shows there during
phases that print nothing for more than 200 ms: the listing of `sync` and
`add --org`, the fetches of `wt add`, the gh default repository calls of
`add`, `adopt` and `sync`. It is erased as soon as something is printed
and when the phase ends. It is not shown while git may prompt on the
terminal (interactive git, e.g. `wt add` with standard input on a
terminal), nor during a progress view.

## Terminal access for git

git normally runs in its own session without the terminal, so it cannot
prompt: use an SSH agent or a credential helper. In plain mode with
standard input on a terminal, git keeps the terminal (so ssh can ask for
a passphrase or a host key confirmation) for the single-repository
commands `remove`, `wt add`, `wt rm` and `wt pr`, and for the other
commands with `-j 1`. In TUI mode git never gets the terminal.

## Window title

The home screen sets the terminal window title to `sheaf: <bundle>` (CSI
22/23 t: pushed on entry, popped on exit, including signals and the
emergency stop). Not set with `TERM=dumb`.

## Progress indicator

The home screen shows a native tab/taskbar progress indicator during
update/fetch (OSC 9;4): indeterminate until planned, value during
execution, Error once a row failed, Warning during questions, reset on
every exit. Not set with `TERM=dumb`. Terminal support outside Windows
Terminal is unknown.

## Clipboard

`y` in the overview sends the checkout path to the clipboard via OSC 52.
Gated on terminal and `TERM≠dumb`. Some terminals ignore or block OSC 52
by default (inside tmux, it depends on `set-clipboard`).

## Mouse reporting

The overview and report view use cell-motion mouse reporting (1002+1006).
Clicks are ignored; the wheel moves 3 rows. Mouse reporting is off in
other views and once sheaf ends. While on, dragging no longer selects
text — most terminals still select with shift held (option in iTerm2).
Not with `TERM=dumb`.

## Hyperlinks

Repository names on github.com and `PR #<n>` in the overview are OSC 8
hyperlinks. For a clone of your fork, the link points to the reference
repository. Not set with `TERM=dumb` or for non-GitHub hosts (including
SSH aliases of github.com).

## Standard output gone

When the reader of standard output goes away (e.g. `sheaf run ... | head`),
sheaf stops quietly with exit status 141.
