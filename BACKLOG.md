# sheaf — backlog

Open items. Closed items are in git history (see the former `PLAN.md`).

## Open

| # | Item |
|---|---|
| B25 | A terminal answering DA1 queries later than drainTimeout (300 ms) leaves the reply as typed text for the shell after quitting a TUI. Already happens from ~250 ms (two DA1 rounds within the 300 ms drain). |
| B26 | Keys typed while a TUI program drains terminal answers on quit (up to drainTimeout) are swallowed, ctrl+c included. |
| B38 | Ctrl-C during the gh default-repository call in plain `add` exits 0 with "done" and no warning, instead of 130. |
| B40 | `looksLikeGitHubAlias` treats GHES-like hosts (e.g. `github.mycorp.com`) as `github.com`: `wt pr`, `#` and `browse` then run gh against the default host. |
| B51 | Emergency stop (second signal) while the overview/report program is shutting down may leave terminal modes on (alt screen, raw mode, mouse reporting). Related: emergency stop during a progress-view dialog leaks query answers. |
| B54 | Deletion risk check (`gitx/risks.go` `remoteLocations`) reads configured remote URLs: if `url.*.insteadOf` rewrites a remote to a path inside the deleted tree, the "remotes all inside the deleted tree" risk is missed. |
| B57 | PR worktree arrows (`PR #7 ↑1 ↓2`) are counted against `refs/sheaf/pull/<n>`, refreshed only by `wt pr`, not by `sheaf fetch`/`update`. Option: fetch `refs/pull/<n>/head` for PR worktrees during fetch/update. |
| B61 | Opt-in to fetch or trust extra remotes for push/merge decisions (e.g. a per-repository `sheaf.yaml` setting); today only origin (or upstream + fork) count. |
| B63 | Help prose wider than 80 columns: ~230 lines of command Long texts and local flag usages still exceed 80 cols. |
| B66 | On a case-insensitive FS, `sheaf adopt API` with `api` registered says to rename and re-adopt, but the directory IS the registered repo; should say it's already registered. |
| B70 | Completion of pull request numbers, with titles, for `wt pr` and the home `#` key. |
| B71 | Issues assigned to the user first in the `w` prompt's issue mode and `--issue` completion. |
| B72 | Three pty tests depend on the length of TMPDIR (fail with ~85-character TMPDIR): `TestHomeOnPTYDoctorReportScrolls`, `TestHomeOnPTYReportScrollsLineByLine`, `TestHomeOnPTYWheelScrollsTheReport`. |
| B73 | `NewGH` caps `Limit` at `MaxInt32`, so `Limit+1` overflows where int is 32-bit (`ListRepos`, `ListForks`). |
