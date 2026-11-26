package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jponge/sheaf/internal/bundle"
)

func TestGenerateAgentsMD_WithRepositories(t *testing.T) {
	t.Parallel()
	b := &bundle.Bundle{
		Version: 1,
		Repositories: []bundle.Repository{
			{
				Name:          "widget",
				Slug:          "alice/widget",
				URL:           "git@github.com:alice/widget.git",
				DefaultBranch: "main",
				Origin:        "explicit",
			},
			{
				Name:          "gadget",
				Slug:          "bob/gadget",
				URL:           "git@gitlab.com:bob/gadget.git",
				DefaultBranch: "develop",
				Origin:        "explicit",
				Host:          "gitlab.com",
				Fork:          bundle.Fork{Slug: "me/gadget", URL: "git@gitlab.com:me/gadget.git"},
			},
		},
	}
	root := "/home/dev/work"
	out := string(GenerateAgentsMD(b, root))

	for _, want := range []string{
		"# Bundle:",
		"alice/widget",
		"bob/gadget",
		"widget/main/",
		"gadget/develop/",
		"me/gadget",
		"gitlab.com",
		"sheaf wt add",
		"ask the user",
		"git worktree list",
		"sheaf status --json",
		"before fetching from the network",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
}

func TestGenerateAgentsMD_Empty(t *testing.T) {
	t.Parallel()
	b := &bundle.Bundle{Version: 1}
	out := string(GenerateAgentsMD(b, "/home/dev/empty"))

	if !strings.Contains(out, "# Bundle:") {
		t.Error("missing heading")
	}
	if !strings.Contains(out, "No repositories") {
		t.Error("empty bundle should say no repositories")
	}
	if strings.Contains(out, "| Name") {
		t.Error("empty bundle should not have a table")
	}
}

func TestWriteAndExistsAgentsMD(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if AgentsMDExists(dir) {
		t.Fatal("should not exist yet")
	}

	data := []byte("# test\n")
	if err := WriteAgentsMD(dir, data); err != nil {
		t.Fatal(err)
	}
	if !AgentsMDExists(dir) {
		t.Fatal("should exist after write")
	}

	got, err := os.ReadFile(filepath.Join(dir, bundle.AgentsFileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("got %q, want %q", got, data)
	}

	// Overwrite.
	data2 := []byte("# updated\n")
	if err := WriteAgentsMD(dir, data2); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(dir, bundle.AgentsFileName))
	if string(got) != string(data2) {
		t.Fatalf("overwrite: got %q, want %q", got, data2)
	}
}

func TestWriteAgentsMD_CleansUpOnRenameFail(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Place a directory where AGENTS.md would go — Rename to a directory fails.
	target := filepath.Join(dir, bundle.AgentsFileName)
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	err := WriteAgentsMD(dir, []byte("# test\n"))
	if err == nil {
		t.Fatal("expected error when target is a directory")
	}

	// No orphaned temp files should remain.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".AGENTS.md.tmp-") {
			t.Fatalf("orphaned temp file: %s", e.Name())
		}
	}
}
