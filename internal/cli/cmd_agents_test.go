package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jponge/sheaf/internal/bundle"
	"github.com/jponge/sheaf/internal/hosting"
	"github.com/jponge/sheaf/internal/testutil"
)

func TestAgentsCommand(t *testing.T) {
	t.Parallel()
	e := newBundleEnv(t)
	e.addRepo(t, "alpha")
	e.addRepo(t, "beta")

	out := e.mustRun(t, "agents")
	if !strings.Contains(out, bundle.AgentsFileName) {
		t.Fatalf("stdout should mention the file name:\n%s", out)
	}

	data, err := os.ReadFile(filepath.Join(e.cwd, bundle.AgentsFileName))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"alpha", "beta", "# Bundle:"} {
		if !strings.Contains(content, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}

	// Add a third repo and regenerate.
	e.addRepo(t, "gamma")
	e.mustRun(t, "agents")
	data, _ = os.ReadFile(filepath.Join(e.cwd, bundle.AgentsFileName))
	if !strings.Contains(string(data), "gamma") {
		t.Fatal("AGENTS.md should contain gamma after regeneration")
	}
}

func TestAgentsCommandEmptyBundle(t *testing.T) {
	t.Parallel()
	e := newBundleEnv(t)

	out := e.mustRun(t, "agents")
	if !strings.Contains(out, bundle.AgentsFileName) {
		t.Fatalf("stdout should mention the file:\n%s", out)
	}

	data, err := os.ReadFile(filepath.Join(e.cwd, bundle.AgentsFileName))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "# Bundle:") {
		t.Error("missing heading")
	}
	if !strings.Contains(content, "No repositories") {
		t.Error("empty bundle should say no repositories")
	}
}

func TestAutoRegenOnAdd(t *testing.T) {
	t.Parallel()
	e := newBundleEnv(t)
	e.addRepo(t, "alpha")
	e.mustRun(t, "agents") // create the file

	o := testutil.NewOrigin(t, testutil.OriginOpts{})
	e.fake.AddRepo(hosting.Repo{Owner: "o", Name: "newrepo", CloneURL: o.URL, DefaultBranch: "main"})
	e.mustRun(t, "add", "o/newrepo")

	data, err := os.ReadFile(filepath.Join(e.cwd, bundle.AgentsFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "newrepo") {
		t.Fatal("AGENTS.md should contain newrepo after add")
	}
}

func TestAutoRegenOnRemove(t *testing.T) {
	t.Parallel()
	e := newBundleEnv(t)
	e.addRepo(t, "alpha")
	e.mustRun(t, "agents")

	e.mustRun(t, "remove", "alpha", "--yes")

	data, err := os.ReadFile(filepath.Join(e.cwd, bundle.AgentsFileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "o/alpha") {
		t.Fatal("AGENTS.md should not contain alpha after remove")
	}
}

func TestAutoRegenSkippedWithoutFile(t *testing.T) {
	t.Parallel()
	e := newBundleEnv(t)
	e.addRepo(t, "alpha")
	// Do NOT run sheaf agents.

	o := testutil.NewOrigin(t, testutil.OriginOpts{})
	e.fake.AddRepo(hosting.Repo{Owner: "o", Name: "beta", CloneURL: o.URL, DefaultBranch: "main"})
	e.mustRun(t, "add", "o/beta")

	if exists(filepath.Join(e.cwd, bundle.AgentsFileName)) {
		t.Fatal("AGENTS.md should not be created when it did not exist before")
	}
}

func TestNoAgentsFlag(t *testing.T) {
	t.Parallel()
	e := newBundleEnv(t)
	e.addRepo(t, "alpha")
	e.mustRun(t, "agents") // create the file

	o := testutil.NewOrigin(t, testutil.OriginOpts{})
	e.fake.AddRepo(hosting.Repo{Owner: "o", Name: "charlie", CloneURL: o.URL, DefaultBranch: "main"})
	e.mustRun(t, "add", "--no-agents", "o/charlie")

	data, _ := os.ReadFile(filepath.Join(e.cwd, bundle.AgentsFileName))
	if strings.Contains(string(data), "charlie") {
		t.Fatal("AGENTS.md should not contain charlie when --no-agents was used")
	}
}

func TestAutoRegenOnAdopt(t *testing.T) {
	t.Parallel()
	e := newBundleEnv(t)
	e.mustRun(t, "agents") // create on empty bundle

	o := testutil.NewOrigin(t, testutil.OriginOpts{})
	dir := filepath.Join(e.cwd, "adopted")
	testutil.Git(t, e.cwd, "clone", "-q", o.URL, dir)

	e.mustRun(t, "adopt", dir, "--default-branch", "main")

	data, err := os.ReadFile(filepath.Join(e.cwd, bundle.AgentsFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "adopted") {
		t.Fatal("AGENTS.md should contain adopted repo")
	}
}
