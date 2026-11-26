package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jponge/sheaf/internal/bundle"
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
