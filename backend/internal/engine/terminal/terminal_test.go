package terminal_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/git"
	"github.com/dnlaglr/openhangar/backend/internal/engine/gittest"
	"github.com/dnlaglr/openhangar/backend/internal/engine/project"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox/worktree"
	"github.com/dnlaglr/openhangar/backend/internal/engine/store"
	"github.com/dnlaglr/openhangar/backend/internal/engine/terminal"
	"github.com/dnlaglr/openhangar/backend/internal/engine/workspace"
)

type env struct {
	terms      *terminal.Service
	workspaces workspace.Service
	ws         domain.Workspace
}

// newEnv creates a workspace from a remote whose .hangar/config.json is config.
func newEnv(t *testing.T, config string) env {
	t.Helper()
	remote := gittest.NewRemote(t)
	if err := os.MkdirAll(filepath.Join(remote, ".hangar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(remote, ".hangar", "config.json"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Must(t, remote, "add", ".hangar")
	gittest.Must(t, remote, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "-m", "config")

	root := t.TempDir()
	st, err := store.Open(t.Context(), filepath.Join(root, "engine.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	repos := git.Repos{Root: filepath.Join(root, "repos")}
	rt := worktree.Runtime{Root: filepath.Join(root, "worktrees")}

	terms := terminal.New(st, repos, rt)
	terms.KillGrace, terms.TeardownTimeout = time.Second, 10*time.Second
	t.Cleanup(terms.Shutdown)
	workspaces := workspace.Service{Store: st, Repos: repos, Runtime: rt, Terminals: terms}

	p, err := project.Service{Store: st, Repos: repos}.Add(t.Context(), domain.Project{Name: "hangar", RemoteURL: remote, MergeMode: domain.MergePR})
	if err != nil {
		t.Fatal(err)
	}
	w, _, err := workspaces.Create(t.Context(), p.ID, "Fix login", domain.Agent{Provider: "claude-code"})
	if err != nil {
		t.Fatal(err)
	}

	return env{terms: terms, workspaces: workspaces, ws: w}
}

func (e env) list(t *testing.T) terminal.Listing {
	t.Helper()
	l, err := e.terms.List(t.Context(), e.ws.ID)
	if err != nil {
		t.Fatal(err)
	}

	return l
}

func output(t *testing.T, term *terminal.Terminal) string {
	t.Helper()
	select {
	case <-term.Done():
	case <-time.After(10 * time.Second):
		t.Fatalf("terminal %s still running", term.Name)
	}
	replay, _, detach := term.Attach()
	detach()

	return string(replay)
}

func TestSetupRunsInATerminalAndTurnsWaitForIt(t *testing.T) {
	e := newEnv(t, `{"setup": ["echo setup on $HANGAR_PORT", "exit 4"]}`)

	l := e.list(t)
	if len(l.Terminals) != 1 || l.Terminals[0].Name != "setup" {
		t.Fatalf("terminals = %+v, want one named setup", l.Terminals)
	}
	setup := l.Terminals[0]

	e.terms.WaitSetup(t.Context(), e.ws.ID)
	if !setup.Exited() {
		t.Fatal("WaitSetup returned while setup was running")
	}
	if got := output(t, setup); !strings.Contains(got, "setup on 40000") || setup.ExitCode() != 4 {
		t.Fatalf("setup output %q, exit %d; want it to run with HANGAR_PORT and keep exit 4", got, setup.ExitCode())
	}
}

func TestRunStartsAgainInPlaceOfTheOldRun(t *testing.T) {
	e := newEnv(t, `{"run": ["echo serving on $HANGAR_PORT", "sleep 60"]}`)
	if !e.list(t).Runnable {
		t.Fatal("config with run commands is not runnable")
	}

	first, err := e.terms.Create(t.Context(), e.ws.ID, "", terminal.RunPreset, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.terms.Create(t.Context(), e.ws.ID, "", terminal.RunPreset, 80, 24)
	if err != nil {
		t.Fatal(err)
	}

	if !first.Exited() {
		t.Fatal("the first run still runs after starting run again")
	}
	if l := e.list(t); len(l.Terminals) != 1 || l.Terminals[0].ID != second.ID || second.Name != "run" {
		t.Fatalf("terminals = %+v, want only the second run", l.Terminals)
	}
}

func TestArchiveRunsTeardownThenKillsTerminals(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "torn-down")
	e := newEnv(t, `{"teardown": ["echo $HANGAR_WORKSPACE_NAME > `+marker+`"]}`)
	shell, err := e.terms.Create(t.Context(), e.ws.ID, "", "", 80, 24)
	if err != nil {
		t.Fatal(err)
	}

	w, warning, err := e.workspaces.Archive(t.Context(), e.ws.ID)
	if err != nil || warning != "" || w.Status != domain.WorkspaceArchived {
		t.Fatalf("archive = %s, warning %q, err %v", w.Status, warning, err)
	}
	if got, err := os.ReadFile(marker); err != nil || strings.TrimSpace(string(got)) != "Fix login" {
		t.Fatalf("teardown marker = %q, %v", got, err)
	}
	if !shell.Exited() || len(e.list(t).Terminals) != 0 {
		t.Fatal("terminals survived the archive")
	}
}

func TestFailedTeardownWarnsButArchives(t *testing.T) {
	for _, tt := range []struct {
		name, teardown, want string
	}{
		{"exit status", `"echo cleanup-broke >&2", "exit 1"`, "cleanup-broke"},
		{"timeout", `"echo stuck", "sleep 60"`, "timed out"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, `{"teardown": [`+tt.teardown+`]}`)
			e.terms.TeardownTimeout = 200 * time.Millisecond

			w, warning, err := e.workspaces.Archive(t.Context(), e.ws.ID)
			if err != nil || w.Status != domain.WorkspaceArchived {
				t.Fatalf("archive = %s, %v; want archived despite the teardown", w.Status, err)
			}
			if !strings.Contains(warning, tt.want) {
				t.Fatalf("warning = %q, want it to mention %q", warning, tt.want)
			}
		})
	}
}
