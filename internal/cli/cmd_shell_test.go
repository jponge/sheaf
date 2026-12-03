package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jponge/sheaf/internal/hosting"
	"github.com/jponge/sheaf/internal/testutil"
)

func TestCompletionScriptsAndHelp(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, sh := range []string{"bash", "zsh", "fish"} {
		out := e.mustRun(t, "completion", sh)
		if !strings.Contains(out, "sheaf") || len(out) < 500 {
			t.Fatalf("completion %s: implausible script (%d bytes)", sh, len(out))
		}
		help := e.mustRun(t, "completion", sh, "--help")
		if !strings.Contains(help, "sheaf completion "+sh) {
			t.Fatalf("completion %s --help lacks usage:\n%s", sh, help)
		}
	}
	h := e.mustRun(t, "completion", "fish", "--help")
	if !strings.Contains(h, "sheaf completion fish > ~/.config/fish/completions/sheaf.fish") {
		t.Fatalf("fish help lacks the install command:\n%s", h)
	}
	if h := e.mustRun(t, "completion", "bash", "--help"); !strings.Contains(h, "source <(sheaf completion bash)") {
		t.Fatalf("bash help:\n%s", h)
	}
	if h := e.mustRun(t, "completion", "zsh", "--help"); !strings.Contains(h, "compinit") {
		t.Fatalf("zsh help:\n%s", h)
	}
	if _, _, code := e.run(t, "completion", "tcsh"); code == 0 {
		t.Fatal("unknown shell accepted")
	}
	if _, _, code := e.run(t, "completion"); code == 0 {
		t.Fatal("missing shell accepted")
	}
}

func TestShellInitScripts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, sh := range []string{"bash", "zsh", "fish"} {
		out := e.mustRun(t, "shell-init", sh)
		if !strings.Contains(out, "scd") || !strings.Contains(out, "sheaf path") {
			t.Fatalf("shell-init %s:\n%s", sh, out)
		}
	}
	// The empty word being completed must reach `sheaf __complete` as an
	// argument (fish drops an unquoted empty command substitution); fish is
	// not always available to check the syntax, so pin this detail.
	if out := e.mustRun(t, "shell-init", "fish"); !strings.Contains(out, `set -a args "$a"`) {
		t.Fatalf("fish completion must keep an empty current token:\n%s", out)
	}
	if _, _, code := e.run(t, "shell-init", "tcsh"); code == 0 {
		t.Fatal("unknown shell accepted")
	}
	if h := e.mustRun(t, "shell-init", "--help"); !strings.Contains(h, `eval "$(sheaf shell-init bash)"`) || !strings.Contains(h, "sheaf shell-init fish | source") {
		t.Fatalf("shell-init help:\n%s", h)
	}
}

// TestGeneratedScriptsParse syntax-checks every generated script with the
// shells installed on the machine; the others are skipped explicitly.
func TestGeneratedScriptsParse(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	checks := map[string][]string{
		"bash": {"bash", "-n"},
		"zsh":  {"zsh", "-n"},
		"fish": {"fish", "--no-execute"},
	}
	for _, sh := range []string{"bash", "zsh", "fish"} {
		for _, gen := range []string{"completion", "shell-init"} {
			t.Run(gen+"/"+sh, func(t *testing.T) {
				var bin string
				if sh == "bash" {
					var err error
					if bin, err = exec.LookPath(sh); err != nil {
						t.Skipf("%s is not installed: generated %s script NOT syntax-checked", sh, gen)
					}
				} else {
					bin = shellBinary(t, sh)
				}
				script := filepath.Join(t.TempDir(), "script")
				if err := os.WriteFile(script, []byte(e.mustRun(t, gen, sh)), 0o644); err != nil {
					t.Fatal(err)
				}
				args := append(checks[sh][1:], script)
				if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
					t.Fatalf("%s %v: %v\n%s", sh, args, err, out)
				}
			})
		}
	}
}

// sheafBin is the sheaf binary built by sheafBinary.
var sheafBin struct {
	once sync.Once
	dir  string
	out  []byte
	err  error
}

// sheafBinary builds the sheaf binary once per test process, into a
// directory of the process (callers must not write into it), and returns the
// directory. The Go toolchain runs with the environment the process started
// with (see testutil.ToolchainEnv): its caches are under the real HOME.
func sheafBinary(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH: cannot build the sheaf binary")
	}
	dir := filepath.Join(testutil.ProcessTempDir(t), "sheaf-bin")
	sheafBin.once.Do(func() {
		// -buildvcs=false: `sheaf version` prints "dev" whatever the state of
		// the checkout the tests run in (see versionString).
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", filepath.Join(dir, "sheaf"), "github.com/jponge/sheaf/cmd/sheaf")
		cmd.Env = testutil.ToolchainEnv()
		sheafBin.out, sheafBin.err = cmd.CombinedOutput()
		sheafBin.dir = dir
	})
	if sheafBin.err != nil {
		t.Fatalf("go build: %v\n%s", sheafBin.err, sheafBin.out)
	}
	return sheafBin.dir
}

// runBash runs script in bash with the sheaf binary on PATH, from dir.
func runBash(t *testing.T, binDir, dir, script string) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	cmd := exec.Command(bash, "--norc", "--noprofile", "-c", script)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + binDir + ":" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "LC_ALL=C"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, out)
	}
	return string(out)
}

func TestScdEndToEndInBash(t *testing.T) {
	t.Parallel()
	bin := sheafBinary(t)
	_, root := complBundle(t)
	pre := `eval "$(sheaf shell-init bash)"; `

	got := runBash(t, bin, root, pre+`scd a; echo "PWD=$PWD"`)
	if want := "PWD=" + filepath.Join(root, "a", "main") + "\n"; got != want {
		t.Fatalf("scd a: got %q, want %q", got, want)
	}
	got = runBash(t, bin, root, pre+`scd a feat/x; echo "PWD=$PWD"; scd; echo "PWD=$PWD"`)
	want := "PWD=" + filepath.Join(root, "a", "feat-x") + "\nPWD=" + root + "\n"
	if got != want {
		t.Fatalf("scd a feat/x: got %q, want %q", got, want)
	}
	// inside a checkout one argument is a worktree of that repository
	got = runBash(t, bin, filepath.Join(root, "a", "main"), pre+`scd feat-x; echo "PWD=$PWD"`)
	if want := "PWD=" + filepath.Join(root, "a", "feat-x") + "\n"; got != want {
		t.Fatalf("scd feat-x: got %q, want %q", got, want)
	}
	// failure: no cd, status propagated
	got = runBash(t, bin, root, pre+`scd nosuch; echo "rc=$? PWD=$PWD"`)
	if !strings.Contains(got, `no repository named "nosuch"`) || !strings.HasSuffix(got, "rc=1 PWD="+root+"\n") {
		t.Fatalf("scd nosuch: got %q", got)
	}
	// completion of scd mirrors sheaf path
	got = runBash(t, bin, root, pre+`COMP_WORDS=(scd a ""); COMP_CWORD=2; _sheaf_scd; printf '%s\n' "${COMPREPLY[@]}"; `+
		`COMP_WORDS=(scd ""); COMP_CWORD=1; _sheaf_scd; printf '%s\n' "${COMPREPLY[@]}"; `+
		`COMP_WORDS=(scd a f); COMP_CWORD=2; _sheaf_scd; printf '%s\n' "${COMPREPLY[@]}"; complete -p scd`)
	if want := "feat-x\nfeat/x\nmain\na\nb\nfeat-x\nfeat/x\ncomplete -F _sheaf_scd scd\n"; got != want {
		t.Fatalf("scd completion: got %q, want %q", got, want)
	}
}

// complete is the bash completion of scd for the given words; the last one is
// the word being completed. It prints one candidate per line in brackets.
func scdComplete(words ...string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = "'" + w + "'"
	}
	return fmt.Sprintf(`COMP_WORDS=(%s); COMP_CWORD=%d; _sheaf_scd; printf '[%%s]\n' "${COMPREPLY[@]}"; `, strings.Join(q, " "), len(words)-1)
}

func TestScdBashCompletionEscapesCandidates(t *testing.T) {
	t.Parallel()
	bin := sheafBinary(t)
	e, root := complBundle(t)
	e.mustRun(t, "wt", "add", "a", "q&r", "--no-fetch")
	e.mustRun(t, "wt", "add", "a", "x$y", "--no-fetch")
	pre := `eval "$(sheaf shell-init bash)"; `
	got := runBash(t, bin, root, pre+scdComplete("scd", "a", "q")+scdComplete("scd", "a", "x"))
	if want := "[q\\&r]\n[q-r]\n[x\\$y]\n[x-y]\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestScdBashCompletionBundleFlag(t *testing.T) {
	t.Parallel()
	bin := sheafBinary(t)
	_, root := complBundle(t)
	home, name := filepath.Dir(root), filepath.Base(root)
	elsewhere := t.TempDir()
	pre := `eval "$(sheaf shell-init bash)"; HOME=` + home + `; `
	want := "[feat-x]\n[feat/x]\n[main]\n"
	for desc, words := range map[string][]string{
		"separate":      {"scd", "--bundle", root, "a", ""},
		"equals":        {"scd", "--bundle=" + root, "a", ""},
		"split equals":  {"scd", "--bundle", "=", root, "a", ""},
		"tilde":         {"scd", "--bundle", "~/" + name, "a", ""},
		"tilde equals":  {"scd", "--bundle", "=", "~/" + name, "a", ""},
		"tilde at word": {"scd", "--bundle=~/" + name, "a", ""},
	} {
		if got := runBash(t, bin, elsewhere, pre+scdComplete(words...)); got != want {
			t.Errorf("%s: got %q, want %q", desc, got, want)
		}
	}
	// the value of --bundle is completed with directories
	got := runBash(t, bin, home, pre+scdComplete("scd", "--bundle", name[:3])+`complete -p scd >/dev/null`)
	if want := "[" + name + "]\n"; got != want {
		t.Errorf("--bundle directories: got %q, want %q", got, want)
	}
	got = runBash(t, bin, elsewhere, pre+scdComplete("scd", "--bundle", "=", "~/"+name[:3]))
	if want := "[" + home + "/" + name + "]\n"; got != want && got != "[~/"+name+"]\n" {
		t.Errorf("--bundle=~ directories: got %q", got)
	}
}

func TestScdBashCompletionHidesGlobalFlags(t *testing.T) {
	t.Parallel()
	bin := sheafBinary(t)
	_, root := complBundle(t)
	got := runBash(t, bin, root, `eval "$(sheaf shell-init bash)"; `+scdComplete("scd", "-"))
	for _, bad := range []string{"--jobs", "--no-tui", "-j"} {
		if strings.Contains(got, "["+bad+"]") {
			t.Errorf("%s offered:\n%s", bad, got)
		}
	}
	for _, good := range []string{"--bundle", "--repo", "--branch", "--dir"} {
		if !strings.Contains(got, "["+good+"]") {
			t.Errorf("%s not offered:\n%s", good, got)
		}
	}
}

// ptyDriver runs an interactive bash or zsh (the binary given as first
// argument; rc, then PS1 set to recognise prompts) on a pty and types each
// argument (backslash escapes decoded),
// waiting for events instead of fixed delays: the first prompt; after keys
// ending with a newline, the next prompt; after other keys (e.g. ending with
// a tab), the echo of their printable part, the rest (the completion) being
// processed by readline before the next keys, like typeahead. A wait that
// times out (per step, and 20 s overall) is noted in the output and the
// driver goes on; the test's assertions report it. The shell's PATH is the
// sheaf binary's directory, then that of the suite's git, then /usr/bin:/bin.
const ptyDriver = `
import os, pty, select, shlex, shutil, sys, time
shell, bindir, cwd, rc = sys.argv[1:5]
zsh = os.path.basename(shell).startswith("zsh")
# The system bashrc may set PS1: set it after rc, to recognise prompts.
wrapper = rc + "-driver"
if zsh:  # zsh reads $ZDOTDIR/.zshrc
    os.mkdir(wrapper)
    wrapper = os.path.join(wrapper, ".zshrc")
with open(wrapper, "w") as f:
    f.write(". %s\nPS1='PROMPT$ '\n" % shlex.quote(rc))
pid, fd = pty.fork()
if pid == 0:
    os.chdir(cwd)
    # The suite's git first, before the system one (macOS: the xcrun shim).
    git = shutil.which("git")
    path = bindir + (":" + os.path.dirname(git) if git else "") + ":/usr/bin:/bin"
    env = {"PATH": path, "HOME": cwd, "TERM": "dumb", "PS1": "PROMPT$ ", "LC_ALL": "C"}
    if zsh:  # -d: no global rc files; see shellBinary for the passed-through variables
        env["ZDOTDIR"] = os.path.dirname(wrapper)
        for k in ("LD_LIBRARY_PATH", "FPATH", "SHEAF_TEST_ZSH_MODULE_PATH"):
            if k in os.environ:
                env[k] = os.environ[k]
        os.execve(shell, ["zsh", "-d", "-i"], env)
    os.execve(shell, ["bash", "--noprofile", "--rcfile", wrapper, "-i"], env)
overall = time.time() + 20
out = b""
eof = False
def wait(what, cond, step=10):
    global out, eof
    end = min(time.time() + step, overall)
    while not cond(out.decode(errors="replace")):
        if eof or time.time() >= end:
            out += ("\nDRIVER: gave up waiting for %s\n" % what).encode()
            return
        r, _, _ = select.select([fd], [], [], 0.05)
        if r:
            try:
                b = os.read(fd, 65536)
            except OSError:
                b = b""
            if not b:
                eof = True
            out += b
prompts = lambda s: s.count("PROMPT$ ")
wait("the first prompt", lambda s: prompts(s) >= 1)
for keys in sys.argv[5:]:
    k = keys.encode().decode("unicode_escape")
    if k.endswith("\n"):
        n = prompts(out.decode(errors="replace"))
        os.write(fd, k.encode())
        wait("the prompt after %r" % keys, lambda s, n=n: prompts(s) > n)
    else:
        start = len(out.decode(errors="replace"))
        os.write(fd, k.encode())
        echo = k.rstrip("".join(map(chr, range(32))))  # without the tab
        wait("the echo of %r" % keys, lambda s, start=start, echo=echo: echo in s[start:])
os.write(fd, b"exit\n")
wait("the shell to exit", lambda s: eof, step=5)
if not eof:
    os.kill(pid, 9)
os.waitpid(pid, 0)
sys.stdout.write(out.decode(errors="replace"))
`

// TestScdBashCompletionInteractive drives a real readline through a pty: the
// inserted word must be escaped so that the shell passes it as one argument.
func TestScdBashCompletionInteractive(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed: no pty-driven completion test")
	}
	bin := sheafBinary(t)
	e, root := complBundle(t)
	e.mustRun(t, "wt", "add", "a", "w&z", "--no-fetch")
	e.mustRun(t, "wt", "add", "a", "x$y", "--no-fetch")
	dir := t.TempDir()
	rc := filepath.Join(dir, "rc")
	script := filepath.Join(dir, "drive.py")
	dump := filepath.Join(dir, "dump")
	// args stands for scd and shows the arguments it receives
	const bash = "/bin/bash"
	rcText := "eval \"$(sheaf shell-init bash)\"\nargs() { printf '<%s>' \"$@\"; echo; }\ncomplete -F _sheaf_scd args\n" +
		scdCompletionDumpRC(bash, dump)
	for f, c := range map[string]string{rc: rcText, script: ptyDriver} {
		if err := os.WriteFile(f, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	defer logScdCompletionDiagnostics(t, bin, root, dump, "w&", "x$")
	out, err := exec.Command(py, "-I", script, bash, bin, root, rc, "args a w\\\\&\\t", "\\n", "args a x\\\\$\\t", "\\n").CombinedOutput()
	if err != nil {
		t.Fatalf("driver: %v\n%s", err, out)
	}
	for _, want := range []string{"<a><w&z>", "<a><x$y>"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

// The pty driver's shell finds the git the suite uses first on its PATH,
// not only the system one: on macOS, /usr/bin/git is the xcrun shim, whose
// first (cold) call can outlast sheaf's 5 s completion timeout, which then
// completes nothing (B65: TestScdBashCompletionInteractive failed that way
// on the macOS runner). A wrapper git put first on the suite's PATH stands
// for a git that is not /usr/bin/git.
func TestPTYDriverShellUsesTheSuiteGit(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed: no pty-driven test")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	gitDir := t.TempDir()
	git := filepath.Join(gitDir, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\nexec "+shellQuote(real)+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", gitDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	bin := sheafBinary(t)
	dir := t.TempDir()
	rc := filepath.Join(dir, "rc")
	script := filepath.Join(dir, "drive.py")
	for f, c := range map[string]string{rc: "\n", script: ptyDriver} {
		if err := os.WriteFile(f, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(py, "-I", script, "/bin/bash", bin, dir, rc, "command -v git\\n").CombinedOutput()
	if err != nil {
		t.Fatalf("driver: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "\n"+git) {
		t.Errorf("the shell does not run the suite's git %s:\n%s", git, out)
	}
}

// scdCompletionDumpRC is bash rc code, loaded after shell-init, for the
// diagnostics of a failed interactive completion test (B65: it fails with
// macOS's /bin/bash 3.2 only): it appends to the file dump the version of the
// shell (bash, its binary: bash 3.2 sets $BASH by a PATH lookup of its argv[0])
// and its readline settings, then, after each call of _sheaf_scd (wrapped, its
// status and COMPREPLY kept), the completion variables, the dequoted current
// word and COMPREPLY. It writes only to dump.
func scdCompletionDumpRC(bash, dump string) string {
	return "_sheaf_dump=" + shellQuote(dump) + `
{
  echo "BASH_VERSION=$BASH_VERSION MACHTYPE=$MACHTYPE BASH=$BASH"
  ` + shellQuote(bash) + ` --version
  printf 'COMP_WORDBREAKS=[%s]\n' "$COMP_WORDBREAKS"
  complete -p args
  bind -v
} >> "$_sheaf_dump" 2>&1
_sheaf_f=$(declare -f _sheaf_scd)
eval "_sheaf_scd_orig${_sheaf_f#_sheaf_scd}"
_sheaf_scd() {
  local rc dq dq_quote dq_head
  _sheaf_scd_orig "$@"
  rc=$?
  {
    printf -- '--- _sheaf_scd %s (status %s)\n' "$*" "$rc"
    printf 'COMP_LINE=[%s] COMP_POINT=%s COMP_CWORD=%s\n' "$COMP_LINE" "$COMP_POINT" "$COMP_CWORD"
    printf 'COMP_WORDS(%s):' "${#COMP_WORDS[@]}"; printf ' [%s]' "${COMP_WORDS[@]}"; echo
    _sheaf_scd_dequote "${COMP_WORDS[COMP_CWORD]}"
    printf 'current word dequoted=[%s] open quote=[%s] head=[%s]\n' "$dq" "$dq_quote" "$dq_head"
    printf 'COMPREPLY(%s):' "${#COMPREPLY[@]}"; printf ' [%s]' "${COMPREPLY[@]}"; echo
  } >> "$_sheaf_dump" 2>&1
  return $rc
}
`
}

// logScdCompletionDiagnostics logs, when the test failed, the dump written by
// scdCompletionDumpRC and the output of `sheaf __complete path a <word>` for
// each word, run from root with the environment of the pty driver.
func logScdCompletionDiagnostics(t *testing.T, binDir, root, dump string, words ...string) {
	t.Helper()
	if !t.Failed() {
		return
	}
	b, err := os.ReadFile(dump)
	t.Logf("diagnostics: the shell's dump (%v):\n%s", err, b)
	for _, w := range words {
		cmd := exec.Command(filepath.Join(binDir, "sheaf"), "__complete", "path", "a", w)
		cmd.Dir = root
		path := binDir
		if git, err := exec.LookPath("git"); err == nil {
			path += ":" + filepath.Dir(git) // as the pty driver
		}
		cmd.Env = []string{"PATH=" + path + ":/usr/bin:/bin", "HOME=" + root, "TERM=dumb", "LC_ALL=C"}
		out, err := cmd.CombinedOutput()
		t.Logf("diagnostics: sheaf __complete path a %q from %s (%v):\n%s", w, root, err, out)
	}
}

// shellQuote quotes s for sh as one word.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// shellBinary returns the fish or zsh binary used by the shell tests: the
// path in SHEAF_TEST_FISH or SHEAF_TEST_ZSH when set, else the shell found on
// PATH; the test is skipped, saying so, when there is none. A shell unpacked
// outside its install prefix may need more environment, which the tests pass
// through to it: LD_LIBRARY_PATH (its libraries), FPATH (zsh: the function
// directories, for compinit) and SHEAF_TEST_ZSH_MODULE_PATH (zsh: the module
// directory, prepended to module_path; zsh does not import MODULE_PATH). fish
// finds its data relative to the binary when <prefix>/share/fish and
// <prefix>/etc/fish both exist for <prefix>/bin/fish. With
// SHEAF_TEST_REQUIRE_SHELLS set, a missing shell fails the test instead
// (`make test-shells` sets it, and sets up shells unpacked from packages).
func shellBinary(t *testing.T, name string) string {
	t.Helper()
	v := "SHEAF_TEST_" + strings.ToUpper(name)
	if p := os.Getenv(v); p != "" {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		return p
	}
	p, err := exec.LookPath(name)
	if err != nil && os.Getenv("SHEAF_TEST_REQUIRE_SHELLS") != "" {
		t.Fatalf("%s is not installed (nor %s set) and SHEAF_TEST_REQUIRE_SHELLS is set", name, v)
	}
	if err != nil {
		t.Skipf("%s is not installed (nor %s set): %s integration NOT tested", name, v, name)
	}
	return p
}

// shellEnv is the environment of the shells run by the tests: the sheaf
// binary first on PATH, a HOME and XDG directories of the test, and the
// variables documented at shellBinary.
func shellEnv(t *testing.T, binDir string) []string {
	home := t.TempDir()
	env := []string{"PATH=" + binDir + ":" + os.Getenv("PATH"), "HOME=" + home, "LC_ALL=C",
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache")}
	for _, k := range []string{"LD_LIBRARY_PATH", "FPATH", "SHEAF_TEST_ZSH_MODULE_PATH"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// runFish runs script in fish (no user configuration) with the sheaf
// completion and scd loaded, from dir; t prints the candidates of `complete
// -C <line>` without descriptions, sorted, then "==".
func runFish(t *testing.T, binDir, dir, script string) string {
	t.Helper()
	fish := shellBinary(t, "fish")
	pre := "sheaf completion fish | source; sheaf shell-init fish | source\n" +
		"function t; complete -C $argv[1] | string replace -r -- '\\t.*' '' | sort; echo ==; end\n"
	cmd := exec.Command(fish, "--no-config", "-c", pre+script)
	cmd.Dir = dir
	cmd.Env = shellEnv(t, binDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fish: %v\n%s", err, out)
	}
	return string(out)
}

// shellBundle, like complBundle, has repositories a and b, in a directory
// whose path has a space; a has worktrees feat/x, q&r and x$y (shell
// metacharacters), a tag worktree v1 (tag v2 is free) and branch dev; the
// organization o is tracked.
func shellBundle(t *testing.T) (*env, string) {
	t.Helper()
	e := newEnv(t)
	root := filepath.Join(t.TempDir(), "my bundle")
	e.mustRun(t, "create", root)
	root, _ = filepath.EvalSymlinks(root)
	e.cwd = root
	o := testutil.NewOrigin(t, testutil.OriginOpts{Branches: []string{"feat/x", "dev", "q&r", "x$y"}})
	e.fake.AddRepo(hosting.Repo{Owner: "o", Name: "a", CloneURL: o.URL, DefaultBranch: "main"})
	e.origin(t, "o", "b", false)
	e.mustRun(t, "add", "o/a", "o/b")
	e.mustRun(t, "add", "--org", "o", "--all") // tracks the organization o
	primary := filepath.Join(root, "a", "main")
	testutil.Git(t, primary, "tag", "v1")
	testutil.Git(t, primary, "tag", "v2")
	for _, args := range [][]string{{"feat/x"}, {"q&r"}, {"x$y"}, {"--tag", "v1"}} {
		e.mustRun(t, append(append([]string{"wt", "add", "a"}, args...), "--no-fetch")...)
	}
	return e, root
}

func TestScdEndToEndInFish(t *testing.T) {
	t.Parallel()
	shellBinary(t, "fish")
	bin := sheafBinary(t)
	_, root := shellBundle(t)
	got := runFish(t, bin, root, `scd a; pwd; scd a feat/x; pwd; scd a 'q&r'; pwd; scd a 'x$y'; pwd; scd a v1; pwd; scd; pwd
scd nosuch; echo "status=$status"; pwd
cd a/main; scd feat-x; pwd; scd b; pwd`)
	j := func(p ...string) string { return filepath.Join(append([]string{root}, p...)...) }
	want := strings.Join([]string{j("a", "main"), j("a", "feat-x"), j("a", "q-r"), j("a", "x-y"), j("a", "v1"), root,
		`sheaf: no repository named "nosuch" in the bundle (repositories: a, b)`, "status=1", root,
		j("a", "feat-x"), j("b", "main")}, "\n") + "\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFishCompletion(t *testing.T) {
	t.Parallel()
	shellBinary(t, "fish")
	bin := sheafBinary(t)
	_, root := shellBundle(t)
	parent, name := filepath.Dir(root), filepath.Base(root)
	all := "feat-x\nfeat/x\nmain\nq&r\nq-r\nv1\nx$y\nx-y\n==\n"
	for _, c := range []struct{ dir, line, want string }{
		{root, "scd ", "a\nb\n==\n"},
		{root, "scd a ", all},
		{root, "scd a f", "feat-x\nfeat/x\n==\n"},
		{parent, `scd --bundle "` + name + `" a `, all},
		{parent, `scd --bundle ` + strings.ReplaceAll(name, " ", `\ `) + ` a `, all},
		{filepath.Join(root, "a", "main"), "scd ", "a\nb\n" + all},
		{root, "sheaf wt rm a ", "feat-x\nfeat/x\nq&r\nq-r\nv1\nx$y\nx-y\n==\n"},
		{root, "sheaf wt add a ", "dev\n==\n"},
		{root, "sheaf wt add a --tag ", "v2\n==\n"},
		{root, "sheaf add --org ", "o\n==\n"},
		// the current token as typed, with quotes or escapes
		{root, `scd a q\&`, "q&r\n==\n"},
		{root, `scd a 'x$`, "x$y\n==\n"},
		{parent, `scd --bundle my\ bu`, name + "/\n==\n"},
		{root, `sheaf path a q\&`, "q&r\n==\n"},
		{root, `sheaf path a 'x$`, "x$y\n==\n"},
		// no candidate starts with the word: those that contain it,
		// ignoring case (fish matches them itself)
		{root, "scd a ain", "main\n==\n"},
		{root, "scd a MAIN", "main\n==\n"},
		{root, "sheaf path a ain", "main\n==\n"},
		{root, "sheaf wt add a EV", "dev\n==\n"},
		{root, `scd a \&r`, "q&r\n==\n"},
		// previous words with spaces (fish passes them unescaped)
		{parent, `sheaf --bundle "` + name + `" path a `, all},
		{parent, `sheaf --bundle ` + strings.ReplaceAll(name, " ", `\ `) + ` path a `, all},
	} {
		line := strings.ReplaceAll(c.line, `\`, `\\`)
		line = strings.ReplaceAll(line, `'`, `\'`)
		if got := runFish(t, bin, c.dir, "t '"+line+"'"); got != c.want {
			t.Errorf("complete -C %q in %s:\ngot:\n%s\nwant:\n%s", c.line, c.dir, got, c.want)
		}
	}
	// ~ in previous words is expanded (HOME is the shell's own): by scd's
	// completion on every fish, by the sheaf completion through `commandline
	// -x`, which fish has since 4.0 (older fish: a limit the README states).
	sheafTilde, want := ` t 'sheaf --bundle ~/b path a ';`, all+all
	if major, minor := fishVersion(t, bin); major < 4 {
		t.Logf("fish %d.%d has no `commandline -x` (fish >= 4.0): the expansion of ~ by the sheaf completion is NOT tested (documented limit); scd's is", major, minor)
		sheafTilde, want = "", all
	}
	got := runFish(t, bin, parent, `ln -s "`+root+`" ~/b;`+sheafTilde+` t 'scd --bundle ~/b a '`)
	if got != want {
		t.Errorf("--bundle ~/b:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// fishVersion is the version of the fish used by the tests, from `fish
// --version` ("fish, version 3.7.0"); output it can't read fails the test.
func fishVersion(t *testing.T, binDir string) (major, minor int) {
	t.Helper()
	cmd := exec.Command(shellBinary(t, "fish"), "--version")
	cmd.Env = shellEnv(t, binDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fish --version: %v\n%s", err, out)
	}
	m := regexp.MustCompile(`\bversion (\d+)\.(\d+)`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("fish --version: no version in %q", out)
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	return major, minor
}

// TestFishCompletionDoesNotEvaluateWords: completing must not run code in
// the words of the command line (fish does not expand (...) inside quotes).
func TestFishCompletionDoesNotEvaluateWords(t *testing.T) {
	t.Parallel()
	shellBinary(t, "fish")
	bin := sheafBinary(t)
	_, root := shellBundle(t)
	mark := filepath.Join(t.TempDir(), "evaluated")
	for _, line := range []string{
		`sheaf path "(touch ` + mark + `)" `,
		`sheaf path "$(touch ` + mark + `)" `,
		`scd "(touch ` + mark + `)" `,
		`scd "$(touch ` + mark + `)" `,
	} {
		runFish(t, bin, root, "t '"+line+"'")
		if _, err := os.Stat(mark); err == nil {
			t.Fatalf("completing %q ran the command substitution", line)
		}
	}
}

// TestZshCompletionInteractive drives zsh's completion system through a pty:
// the inserted word must be the candidate, escaped, for the words as typed.
func TestZshCompletionInteractive(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed: no pty-driven completion test")
	}
	zsh := shellBinary(t, "zsh")
	bin := sheafBinary(t)
	_, root := shellBundle(t)
	parent, name := filepath.Dir(root), filepath.Base(root)
	dir := t.TempDir()
	rc := filepath.Join(dir, "rc")
	script := filepath.Join(dir, "drive.py")
	// args stands for scd and shows the arguments it receives
	rcText := `[[ -n $SHEAF_TEST_ZSH_MODULE_PATH ]] && module_path=(${(s.:.)SHEAF_TEST_ZSH_MODULE_PATH} $module_path)
autoload -U compinit && compinit -u -D
source <(sheaf completion zsh)
eval "$(sheaf shell-init zsh)"
args() { printf '<%s>' "$@"; echo; }
compdef _sheaf_scd args
`
	for f, c := range map[string]string{rc: rcText, script: ptyDriver} {
		if err := os.WriteFile(f, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	esc := strings.ReplaceAll(name, " ", `\\ `) // decoded by the driver: "my\ bundle"
	cases := []struct{ keys, want string }{
		{`cd ` + esc + `\n`, ""},
		{`args a ma\t`, "<a><main>"},
		{`args a q\\&\t`, "<a><q&r>"},
		{`args a x\\$\t`, "<a><x$y>"},
		{`cd ..\n`, ""},
		{`args --bundle ` + esc + ` a ma\t`, "<--bundle><" + name + "><a><main>"},
		{`args --bundle '` + name + `' a ma\t`, "<--bundle><" + name + "><a><main>"},
		{`sheaf path --bundle ` + esc + ` a q\\&\t`, filepath.Join(root, "a", "q-r")},
		{`args --bundle ` + esc + ` a 'x$\t`, "<--bundle><" + name + "><a><x$y>"}, // last: if the quote is left open, the next lines are a continuation
	}
	args := []string{"-I", script, zsh, bin, parent, rc}
	for _, c := range cases {
		args = append(args, c.keys, `\n`)
		if strings.HasSuffix(c.keys, `\n`) {
			args = args[:len(args)-1]
		}
	}
	out, err := exec.Command(py, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("driver: %v\n%s", err, out)
	}
	// parts[i+1]: from the prompt where case i is typed to the next one
	parts := strings.Split(string(out), "PROMPT$ ")
	for i, c := range cases {
		if i+1 >= len(parts) {
			t.Errorf("%q: no prompt", c.keys)
		} else if c.want != "" && !strings.Contains(parts[i+1], c.want+"\r\n") {
			t.Errorf("%q: missing %q", c.keys, c.want)
		}
	}
	if strings.Contains(string(out), "DRIVER:") {
		t.Error("the driver timed out")
	}
	if t.Failed() {
		t.Logf("pty output:\n%s", out)
	}
}

func TestScdEndToEndInZsh(t *testing.T) {
	t.Parallel()
	zsh := shellBinary(t, "zsh")
	bin := sheafBinary(t)
	_, root := shellBundle(t)
	cmd := exec.Command(zsh, "-f", "-c", `[[ -n $SHEAF_TEST_ZSH_MODULE_PATH ]] && module_path=(${(s.:.)SHEAF_TEST_ZSH_MODULE_PATH} $module_path)
eval "$(sheaf shell-init zsh)"
scd a; pwd; scd a feat/x; pwd; scd a 'q&r'; pwd; scd a 'x$y'; pwd; scd a v1; pwd; scd; pwd
scd nosuch; echo "status=$?"; pwd
cd a/main; scd feat-x; pwd; scd b; pwd`)
	cmd.Dir = root
	cmd.Env = shellEnv(t, bin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("zsh: %v\n%s", err, out)
	}
	j := func(p ...string) string { return filepath.Join(append([]string{root}, p...)...) }
	want := strings.Join([]string{j("a", "main"), j("a", "feat-x"), j("a", "q-r"), j("a", "x-y"), j("a", "v1"), root,
		`sheaf: no repository named "nosuch" in the bundle (repositories: a, b)`, "status=1", root,
		j("a", "feat-x"), j("b", "main")}, "\n") + "\n"
	if string(out) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

// TestScdBashCompletionQuotedWords drives readline through a pty: words typed
// with quotes or escapes (including an open quote in the word being completed)
// must reach sheaf unquoted, and the inserted candidate must give back the
// candidate as one argument. Each case runs in its own shell, so that a quote
// left open cannot affect the next ones.
func TestScdBashCompletionQuotedWords(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed: no pty-driven completion test")
	}
	bin := sheafBinary(t)
	_, root := shellBundle(t)
	parent, name := filepath.Dir(root), filepath.Base(root)
	// a bundle directory name with a backslash (git refuses them in branches)
	if err := os.Symlink(root, filepath.Join(parent, `back\slash`)); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	rc := filepath.Join(dir, "rc")
	script := filepath.Join(dir, "drive.py")
	// args stands for scd and shows the arguments it receives
	rcText := "eval \"$(sheaf shell-init bash)\"\nargs() { printf '<%s>' \"$@\"; echo; }\ncomplete -F _sheaf_scd args\n"
	for f, c := range map[string]string{rc: rcText, script: ptyDriver} {
		if err := os.WriteFile(f, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b := "<--bundle><" + name + "><a>"
	// keys are decoded by the driver: \\ is one backslash, \t a tab
	for _, c := range []struct{ keys, want string }{
		{`args --bundle 'my bundle' a ma\t`, b + "<main>"},
		{`args --bundle "my bundle" a q-\t`, b + "<q-r>"},
		{`args --bundle my' 'bun"dle" a ma\t`, b + "<main>"},
		{`args --bundle my\\ bundle a q\\&\t`, b + "<q&r>"},
		{`args --bundle my\\ bundle a 'x$\t`, b + "<x$y>"},
		{`args --bundle my\\ bundle a "q&\t`, b + "<q&r>"},
		{`args --bundle my\\ bundle a "x$\t`, b + "<x$y>"},
		{`args --bundle back\\\\slash a ma\t`, `<--bundle><back\slash><a><main>`},
		{`args --bundle 'back\\slash' a ma\t`, `<--bundle><back\slash><a><main>`},
		{`args --bundle "back\\\\slash" a ma\t`, `<--bundle><back\slash><a><main>`},
	} {
		out, err := exec.Command(py, "-I", script, "/bin/bash", bin, parent, rc, c.keys, `\n`).CombinedOutput()
		if err != nil {
			t.Fatalf("driver: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), c.want+"\r\n") || strings.Contains(string(out), "DRIVER:") {
			t.Errorf("%s: want %s in:\n%s", c.keys, c.want, out)
		}
	}
}

// issueShellBin is a directory for the shells' PATH with the sheaf binary
// and a stub gh answering `issue list` with three open issues, in an order
// that neither a lexical nor a numeric sort gives (9, 30, 4), one title with
// a tab and a newline (gh returns titles verbatim).
func issueShellBin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(sheafBinary(t), "sheaf"), filepath.Join(dir, "sheaf")); err != nil {
		t.Fatal(err)
	}
	list := `[{"number":9,"title":"Nine","state":"OPEN","url":"https://github.com/o/a/issues/9"},` +
		`{"number":30,"title":"Fix\tthing\nnow","state":"OPEN","url":"https://github.com/o/a/issues/30"},` +
		`{"number":4,"title":"Four","state":"OPEN","url":"https://github.com/o/a/issues/4"}]`
	stub := "#!/bin/sh\n[ \"$1 $2\" = 'issue list' ] || exit 1\ncat '" + filepath.Join(dir, "issues.json") + "'\n"
	for f, c := range map[string]string{"issues.json": list, "gh": stub} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(c), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The --issue completion in fish: the titles as descriptions, on one line,
// in gh's order.
func TestFishIssueCompletion(t *testing.T) {
	t.Parallel()
	fish := shellBinary(t, "fish")
	bin := issueShellBin(t)
	_, root := shellBundle(t)
	cmd := exec.Command(fish, "--no-config", "-c", "sheaf completion fish | source; complete -C 'sheaf wt add a --issue '")
	cmd.Dir = root
	cmd.Env = shellEnv(t, bin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fish: %v\n%s", err, out)
	}
	if want := "9\tNine\n30\tFix thing now\n4\tFour\n"; string(out) != want {
		t.Errorf("got:\n%q\nwant:\n%q", out, want)
	}
}

// The --issue completion listed by zsh and bash (two tabs): the titles as
// descriptions, on one line, in gh's order.
func TestZshBashIssueCompletionListing(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed: no pty-driven completion test")
	}
	bin := issueShellBin(t)
	_, root := shellBundle(t)
	for _, c := range []struct {
		shell, rc string
		want      *regexp.Regexp
	}{
		{"zsh", "[[ -n $SHEAF_TEST_ZSH_MODULE_PATH ]] && module_path=(${(s.:.)SHEAF_TEST_ZSH_MODULE_PATH} $module_path)\n" +
			"autoload -U compinit && compinit -u -D\nsource <(sheaf completion zsh)\n",
			regexp.MustCompile(`9 +-- +Nine\s+30 +-- +Fix thing now\s+4 +-- +Four`)},
		{"bash", "source <(sheaf completion bash)\n",
			regexp.MustCompile(`9 +\(Nine\)\s+30 +\(Fix thing now\)\s+4 +\(Four\)`)},
	} {
		t.Run(c.shell, func(t *testing.T) {
			shell, rcText := "/bin/bash", c.rc
			if c.shell == "zsh" {
				shell = shellBinary(t, "zsh")
			} else {
				// its compatibility functions (_get_comp_words_by_ref, used
				// by cobra) are in etc/bash_completion.d next to share/
				bc := bashCompletion(t)
				compat := filepath.Join(filepath.Dir(bc), "..", "..", "..", "etc", "bash_completion.d")
				rcText = "BASH_COMPLETION_COMPAT_DIR='" + compat + "'\n. '" + bc + "'\n" + rcText
			}
			dir := t.TempDir()
			rc, script := filepath.Join(dir, "rc"), filepath.Join(dir, "drive.py")
			for f, s := range map[string]string{rc: rcText, script: ptyDriver} {
				if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out, err := exec.Command(py, "-I", script, shell, bin, root, rc, `sheaf wt add a --issue \t\t`, `\x15\n`).CombinedOutput()
			if err != nil {
				t.Fatalf("driver: %v\n%s", err, out)
			}
			if !c.want.Match(out) || strings.Contains(string(out), "DRIVER:") {
				t.Errorf("no listing matching %s in:\n%s", c.want, out)
			}
		})
	}
}

// bashCompletion is the bash-completion package's main script, which
// cobra's bash completion needs (README): SHEAF_TEST_BASH_COMPLETION, else
// the usual path; without it, the test is skipped.
func bashCompletion(t *testing.T) string {
	t.Helper()
	p := os.Getenv("SHEAF_TEST_BASH_COMPLETION")
	if p == "" {
		p = "/usr/share/bash-completion/bash_completion"
	}
	if _, err := os.Stat(p); err != nil {
		t.Skipf("bash-completion not found (%v; SHEAF_TEST_BASH_COMPLETION not set): bash completion of sheaf NOT tested", err)
	}
	return p
}

// fuzzyBundle is shellBundle with the worktrees feature/1234-a, fix/1234-b,
// alpha-mutiny and beta-mutiny in a: "1234" is a substring of four candidates
// whose longest common prefix, "f", does not contain it; the part common to
// the candidates that contain "muti" is "-mutiny", a flag for cobra.
func fuzzyBundle(t *testing.T) (*env, string) {
	t.Helper()
	e, root := shellBundle(t)
	for _, b := range []string{"feature/1234-a", "fix/1234-b", "alpha-mutiny", "beta-mutiny"} {
		e.mustRun(t, "wt", "add", "a", b, "--no-fetch")
	}
	return e, root
}

// Without a candidate that starts with the word, the bash completion of scd
// offers those that contain it (ignoring case), escaped; when readline would
// replace the word with their longest common prefix, which does not contain
// it, an empty candidate keeps the word as typed.
func TestScdBashCompletionFallsBackToSubstring(t *testing.T) {
	t.Parallel()
	bin := sheafBinary(t)
	_, root := fuzzyBundle(t)
	pre := `eval "$(sheaf shell-init bash)"; `
	for _, c := range []struct {
		words []string
		want  string
	}{
		{[]string{"scd", "a", "ain"}, "[main]\n"},
		{[]string{"scd", "a", "MAIN"}, "[main]\n"},
		{[]string{"scd", "a", "&r"}, "[q\\&r]\n"},
		{[]string{"scd", "a", "eat"}, "[feat-x]\n[feat/x]\n[feature-1234-a]\n[feature/1234-a]\n"},
		{[]string{"scd", "a", "EAT"}, "[feat-x]\n[feat/x]\n[feature-1234-a]\n[feature/1234-a]\n"}, // "feat" contains it, ignoring case
		{[]string{"scd", "a", "1234"}, "[feature-1234-a]\n[feature/1234-a]\n[fix-1234-b]\n[fix/1234-b]\n[]\n"},
		{[]string{"scd", "a", "zz"}, "[]\n"}, // no candidate: printf prints the empty format once
		{[]string{"scd", "a", "f"}, "[feat-x]\n[feat/x]\n[feature-1234-a]\n[feature/1234-a]\n[fix-1234-b]\n[fix/1234-b]\n"},
	} {
		if got := runBash(t, bin, root, pre+scdComplete(c.words...)); got != c.want {
			t.Errorf("%q: got %q, want %q", c.words, got, c.want)
		}
	}
	// Inside a quote, readline replaces the text after it: a candidate that
	// does not start with the text before the quote can't be inserted.
	for word, want := range map[string]string{`"'ain"`: "[main]\n", `"ea'T"`: "[]\n"} {
		script := pre + "COMP_WORDS=(scd a " + word + "); COMP_CWORD=2; _sheaf_scd; printf '[%s]\\n' \"${COMPREPLY[@]}\"; "
		if got := runBash(t, bin, root, script); got != want {
			t.Errorf("%s: got %q, want %q", word, got, want)
		}
	}
}

// The words inserted by bash and zsh for a word that no candidate starts
// with, through the completion of scd and that of sheaf (cobra's scripts):
// a single match replaces the word. With several, bash keeps what was typed
// unless their longest common prefix contains it; zsh starts menu completion
// (the first candidate, then the next one on each TAB).
func TestFuzzyCompletionInteractive(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed: no pty-driven completion test")
	}
	bin := sheafBinary(t)
	_, root := fuzzyBundle(t)
	// args shows the arguments it receives; for cobra's scripts, it is sheaf
	// when they run it as `args __complete ...`.
	const args = "args() { if [ \"$1\" = __complete ]; then command sheaf \"$@\"; else printf '<%s>' \"$@\"; echo; fi; }\n"
	zshRC := "[[ -n $SHEAF_TEST_ZSH_MODULE_PATH ]] && module_path=(${(s.:.)SHEAF_TEST_ZSH_MODULE_PATH} $module_path)\n" +
		"autoload -U compinit && compinit -u -D\nsource <(sheaf completion zsh)\neval \"$(sheaf shell-init zsh)\"\n" + args
	for _, c := range []struct {
		shell, name, rc string
	}{
		{"bash", "scd", "eval \"$(sheaf shell-init bash)\"\n" + args + "complete -F _sheaf_scd args\n"},
		{"bash", "sheaf", "source <(sheaf completion bash)\n" + args + "complete -F __start_sheaf args\n"},
		{"zsh", "scd", zshRC + "compdef _sheaf_scd args\n"},
		{"zsh", "sheaf", zshRC + "compdef _sheaf args\n"},
	} {
		t.Run(c.shell+"/"+c.name, func(t *testing.T) {
			shell, rcText := "/bin/bash", c.rc
			if c.shell == "zsh" {
				shell = shellBinary(t, "zsh")
			} else if c.name == "sheaf" {
				bc := bashCompletion(t)
				compat := filepath.Join(filepath.Dir(bc), "..", "..", "..", "etc", "bash_completion.d")
				rcText = "BASH_COMPLETION_COMPAT_DIR='" + compat + "'\n. '" + bc + "'\n" + rcText
			}
			// scd's arguments are those of sheaf path
			pre := "args "
			if c.name == "sheaf" {
				pre = "args path "
			}
			wantPre := strings.Repeat("<path>", strings.Count(pre, "path")) + "<a>"
			cases := []struct{ keys, want string }{
				{pre + `a ain\t`, wantPre + "<main>"},
				{pre + `a MAIN\t`, wantPre + "<main>"},
				{pre + `a \\&r\t`, wantPre + "<q&r>"},
				{pre + `a fe\t`, wantPre + "<feat>"}, // prefix matches, as before
			}
			if c.shell == "bash" {
				cases = append(cases,
					struct{ keys, want string }{pre + `a 1234\t`, wantPre + "<1234>"},
					struct{ keys, want string }{pre + `a muti\t`, wantPre + "<muti>"},
					struct{ keys, want string }{pre + `a eat\t`, wantPre + "<feat>"})
			} else {
				cases = append(cases,
					struct{ keys, want string }{pre + `a 1234\t`, wantPre + "<feature-1234-a>"},
					struct{ keys, want string }{pre + `a muti\t`, wantPre + "<alpha-mutiny>"},
					struct{ keys, want string }{pre + `a muti\t\t`, wantPre + "<beta-mutiny>"})
			}
			if c.name == "sheaf" { // a flag value given with =
				muti := "<--branch=muti>" // bash: no common prefix
				if c.shell == "zsh" {
					muti = "<--branch=alpha-mutiny>"
				}
				cases = append(cases,
					struct{ keys, want string }{`args path --repo a --branch=fe\t`, "<path><--repo><a><--branch=feat>"},
					struct{ keys, want string }{`args path --repo a --branch=muti\t`, "<path><--repo><a>" + muti})
			}
			dir := t.TempDir()
			rc, script := filepath.Join(dir, "rc"), filepath.Join(dir, "drive.py")
			for f, s := range map[string]string{rc: rcText, script: ptyDriver} {
				if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			argv := []string{"-I", script, shell, bin, root, rc}
			for _, k := range cases {
				argv = append(argv, k.keys, `\n`)
			}
			out, err := exec.Command(py, argv...).CombinedOutput()
			if err != nil {
				t.Fatalf("driver: %v\n%s", err, out)
			}
			// in order (zsh redraws the prompt after listing a menu)
			rest := string(out)
			for _, k := range cases {
				i := strings.Index(rest, "\n"+k.want+"\r\n")
				if i < 0 {
					t.Errorf("%q: missing %q", k.keys, k.want)
					continue
				}
				rest = rest[i+1+len(k.want):]
			}
			if strings.Contains(string(out), "DRIVER:") {
				t.Error("the driver timed out")
			}
			if t.Failed() {
				t.Logf("pty output:\n%s", out)
			}
		})
	}
}
