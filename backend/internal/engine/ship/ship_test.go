package ship

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dnlaglr/openhangar/backend/internal/engine/chat"
	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/git"
	"github.com/dnlaglr/openhangar/backend/internal/engine/github"
	"github.com/dnlaglr/openhangar/backend/internal/engine/gittest"
	"github.com/dnlaglr/openhangar/backend/internal/engine/project"
	"github.com/dnlaglr/openhangar/backend/internal/engine/provider"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox/worktree"
	"github.com/dnlaglr/openhangar/backend/internal/engine/store"
	"github.com/dnlaglr/openhangar/backend/internal/engine/workspace"
)

const fakeGH = `#!/bin/sh
echo "$@" >> "$0.log"
case "$1 $2" in
"pr list") cat "$0.open" 2>/dev/null || echo '[]' ;;
"pr create") echo 'https://github.com/o/r/pull/7' && echo '[{"url":"https://github.com/o/r/pull/7"}]' > "$0.open" ;;
esac
`

type env struct {
	svc    Service
	ws     domain.Workspace
	remote string
	repo   string
	dir    string
}

// newEnv uses a non-bare remote that accepts pushes to its checked-out branch, like a user's local-only repository.
func newEnv(t *testing.T, mode domain.MergeMode, setup func(remote string)) env {
	t.Helper()
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test@example.com")
	}

	remote := gittest.NewRemote(t)
	gittest.Must(t, remote, "config", "receive.denyCurrentBranch", "updateInstead")
	if setup != nil {
		setup(remote)
	}

	root := t.TempDir()
	st, err := store.Open(t.Context(), filepath.Join(root, "engine.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	repos := git.Repos{Root: filepath.Join(root, "repos")}
	rt := worktree.Runtime{Root: filepath.Join(root, "worktrees")}
	p, err := project.Service{Store: st, Repos: repos}.Add(t.Context(), domain.Project{Name: "hangar", RemoteURL: remote, MergeMode: mode})
	if err != nil {
		t.Fatal(err)
	}

	workspaces := workspace.Service{Store: st, Repos: repos, Runtime: rt}
	ws, _, err := workspaces.Create(t.Context(), p.ID, "Fix login", domain.Agent{Provider: "fake"})
	if err != nil {
		t.Fatal(err)
	}

	gh := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(gh, []byte(fakeGH), 0o755); err != nil {
		t.Fatal(err)
	}

	chats := &chat.Service{Store: st, Repos: repos, Runtime: rt, Providers: map[string]provider.Provider{}}
	t.Cleanup(chats.Close)

	return env{
		svc:    Service{Workspaces: workspaces, Chats: chats, GitHub: github.CLI{Bin: gh}},
		ws:     ws,
		remote: remote,
		repo:   repos.Dir(p.ID),
		dir:    rt.Dir(ws.ID),
	}
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func commit(t *testing.T, dir, message string, files map[string]string) {
	t.Helper()
	write(t, dir, files)
	gittest.Must(t, dir, "add", "--all")
	gittest.Must(t, dir, "commit", "--quiet", "-m", message)
}

func wantReason(t *testing.T, err error, want Reason) *Error {
	t.Helper()
	var se *Error
	if !errors.As(err, &se) || se.Reason != want {
		t.Fatalf("err = %v, want ship error %s", err, want)
	}

	return se
}

func TestDiffComparesBranchWithMergeBase(t *testing.T) {
	old := strings.Repeat("unchanged line\n", 10)
	var initial string
	e := newEnv(t, domain.MergeLocal, func(remote string) {
		commit(t, remote, "seed", map[string]string{"old.txt": old, "gone.txt": "bye\n"})
		initial = gittest.Must(t, remote, "rev-parse", "HEAD")
	})

	gittest.Must(t, e.dir, "mv", "old.txt", "moved.txt")
	gittest.Must(t, e.dir, "rm", "--quiet", "gone.txt")
	commit(t, e.dir, "work", map[string]string{
		"README.md":   "hangar, fixed\n",
		"src/new.txt": "a\nb\n",
		"logo.bin":    "\x00\x01\x02",
	})
	commit(t, e.remote, "upstream", map[string]string{"upstream.txt": "later\n"})
	if err := e.svc.Workspaces.Repos.Fetch(t.Context(), e.ws.ProjectID, "main"); err != nil {
		t.Fatal(err)
	}

	base, d, err := e.svc.Diff(t.Context(), e.ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if base != "main" || d.BaseCommit != initial || d.HeadCommit != gittest.Must(t, e.repo, "rev-parse", e.ws.Branch()) {
		t.Fatalf("base %s, base commit %s, head %s; want main at %s", base, d.BaseCommit, d.HeadCommit, initial)
	}

	type summary struct {
		oldPath    string
		status     git.FileStatus
		binary     bool
		add, del   int
		patchStart string
	}
	got := map[string]summary{}
	for _, f := range d.Files {
		header, _, _ := strings.Cut(f.Patch, "\n")
		got[f.Path] = summary{f.OldPath, f.Status, f.Binary, f.Additions, f.Deletions, header}
	}
	want := map[string]summary{
		"README.md":   {"", git.FileModified, false, 1, 1, "diff --git a/README.md b/README.md"},
		"gone.txt":    {"", git.FileDeleted, false, 0, 1, "diff --git a/gone.txt b/gone.txt"},
		"logo.bin":    {"", git.FileAdded, true, 0, 0, "diff --git a/logo.bin b/logo.bin"},
		"moved.txt":   {"old.txt", git.FileRenamed, false, 0, 0, "diff --git a/old.txt b/moved.txt"},
		"src/new.txt": {"", git.FileAdded, false, 2, 0, "diff --git a/src/new.txt b/src/new.txt"},
	}
	if len(got) != len(want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	for path, w := range want {
		if got[path] != w {
			t.Errorf("%s = %+v, want %+v", path, got[path], w)
		}
	}

	for _, f := range d.Files {
		if f.Path == "src/new.txt" && !strings.HasSuffix(f.Patch, "@@ -0,0 +1,2 @@\n+a\n+b\n") {
			t.Errorf("src/new.txt patch = %q", f.Patch)
		}
	}
}

func TestMergePushesBaseAndRecordsCommit(t *testing.T) {
	for _, tt := range []struct {
		strategy Strategy
		parents  int
	}{{Squash, 1}, {Merge, 2}} {
		t.Run(string(tt.strategy), func(t *testing.T) {
			e := newEnv(t, domain.MergeLocal, nil)
			commit(t, e.dir, "checkpoint 1", map[string]string{"feature.txt": "one\n"})
			commit(t, e.dir, "checkpoint 2", map[string]string{"feature.txt": "two\n"})
			commit(t, e.remote, "upstream", map[string]string{"upstream.txt": "later\n"})
			upstream := gittest.Must(t, e.remote, "rev-parse", "HEAD")

			w, err := e.svc.Merge(t.Context(), e.ws.ID, tt.strategy, "Fix login", false)
			if err != nil {
				t.Fatal(err)
			}

			remoteMain := gittest.Must(t, e.remote, "rev-parse", "main")
			if w.MergeCommit == "" || remoteMain != w.MergeCommit || gittest.Must(t, e.repo, "rev-parse", "main") != w.MergeCommit {
				t.Fatalf("merge commit %s, remote main %s; want both main branches at the merge", w.MergeCommit, remoteMain)
			}
			parents := strings.Fields(gittest.Must(t, e.remote, "rev-list", "--parents", "-n1", "main"))[1:]
			if len(parents) != tt.parents || parents[0] != upstream {
				t.Fatalf("parents = %v, want %d starting with fetched upstream %s", parents, tt.parents, upstream)
			}
			if msg := gittest.Must(t, e.remote, "log", "-1", "--format=%s"); msg != "Fix login" {
				t.Fatalf("message = %q", msg)
			}
			if content, err := os.ReadFile(filepath.Join(e.remote, "feature.txt")); err != nil || string(content) != "two\n" {
				t.Fatalf("remote checkout feature.txt = %q, %v", content, err)
			}

			stored, err := e.svc.Workspaces.Store.Workspace(t.Context(), e.ws.ID)
			if err != nil || stored.MergeCommit != w.MergeCommit || stored.Status != domain.WorkspaceActive {
				t.Fatalf("stored workspace = %+v, %v", stored, err)
			}
		})
	}
}

func TestMergeFailuresLeaveBaseUntouched(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, e env)
		reason  Reason
		paths   []string
	}{
		{"conflict", func(t *testing.T, e env) {
			commit(t, e.dir, "ours", map[string]string{"README.md": "ours\n", "clean.txt": "fine\n"})
			commit(t, e.remote, "theirs", map[string]string{"README.md": "theirs\n"})
		}, ReasonConflict, []string{"README.md"}},
		{"rejected push", func(t *testing.T, e env) {
			commit(t, e.dir, "ours", map[string]string{"feature.txt": "one\n"})
			write(t, e.remote, map[string]string{".git/hooks/pre-receive": "#!/bin/sh\nexit 1\n"})
			if err := os.Chmod(filepath.Join(e.remote, ".git/hooks/pre-receive"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, ReasonRemoteRejected, nil},
		{"nothing to merge", func(*testing.T, env) {}, ReasonNoChanges, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, domain.MergeLocal, nil)
			tt.prepare(t, e)
			remoteMain := gittest.Must(t, e.remote, "rev-parse", "main")

			_, err := e.svc.Merge(t.Context(), e.ws.ID, Squash, "", false)
			if se := wantReason(t, err, tt.reason); !slices.Equal(se.Paths, tt.paths) {
				t.Fatalf("paths = %v, want %v", se.Paths, tt.paths)
			}

			if got := gittest.Must(t, e.remote, "rev-parse", "main"); got != remoteMain {
				t.Fatalf("remote main moved to %s", got)
			}
			if got := gittest.Must(t, e.repo, "rev-parse", "main"); got != remoteMain {
				t.Fatalf("local main %s, want fetched %s", got, remoteMain)
			}
			if w, _ := e.svc.Workspaces.Store.Workspace(t.Context(), e.ws.ID); w.MergeCommit != "" {
				t.Fatalf("merge commit recorded: %s", w.MergeCommit)
			}
		})
	}
}

func TestMergeCommitsLeftoversAndArchives(t *testing.T) {
	e := newEnv(t, domain.MergeLocal, nil)
	write(t, e.dir, map[string]string{"crashed.txt": "half done\n"})

	w, err := e.svc.Merge(t.Context(), e.ws.ID, Squash, "", true)
	if err != nil {
		t.Fatal(err)
	}

	if w.Status != domain.WorkspaceArchived {
		t.Fatalf("status = %s, want archived", w.Status)
	}
	if subj := gittest.Must(t, e.repo, "log", "-1", "--format=%s", e.ws.Branch()); subj != "Uncommitted changes" {
		t.Fatalf("branch tip subject = %q, want the leftover checkpoint", subj)
	}
	if msg := gittest.Must(t, e.remote, "log", "-1", "--format=%s"); msg != "Fix login" {
		t.Fatalf("message = %q, want the workspace name", msg)
	}
	if _, err := os.Stat(filepath.Join(e.remote, "crashed.txt")); err != nil {
		t.Fatalf("leftover not merged: %v", err)
	}
	if _, err := os.Stat(e.dir); !os.IsNotExist(err) {
		t.Fatalf("sandbox still present: %v", err)
	}
}

func TestOpenPullRequestPushesAndReusesOpenPR(t *testing.T) {
	e := newEnv(t, domain.MergePR, nil)
	commit(t, e.dir, "checkpoint 1", map[string]string{"feature.txt": "one\n"})

	w, err := e.svc.OpenPullRequest(t.Context(), e.ws.ID, "", "Fixes the login.")
	if err != nil {
		t.Fatal(err)
	}
	if w.PullRequestURL != "https://github.com/o/r/pull/7" {
		t.Fatalf("pull request url = %q", w.PullRequestURL)
	}

	commit(t, e.dir, "checkpoint 2", map[string]string{"feature.txt": "two\n"})
	if _, err := e.svc.OpenPullRequest(t.Context(), e.ws.ID, "Ignored", ""); err != nil {
		t.Fatal(err)
	}

	if got, want := gittest.Must(t, e.remote, "rev-parse", e.ws.Branch()), gittest.Must(t, e.repo, "rev-parse", e.ws.Branch()); got != want {
		t.Fatalf("remote branch at %s, want pushed %s", got, want)
	}
	log, err := os.ReadFile(e.svc.GitHub.Bin + ".log")
	if err != nil {
		t.Fatal(err)
	}
	creates := 0
	for line := range strings.Lines(string(log)) {
		if strings.HasPrefix(line, "pr create") {
			creates++
			want := "pr create --repo " + e.remote + " --base main --head hangar/fix-login --title Fix login --body Fixes the login.\n"
			if line != want {
				t.Fatalf("gh call = %q, want %q", line, want)
			}
		}
	}
	if creates != 1 {
		t.Fatalf("gh pr create ran %d times, want once:\n%s", creates, log)
	}
	if stored, _ := e.svc.Workspaces.Store.Workspace(t.Context(), e.ws.ID); stored.PullRequestURL != w.PullRequestURL {
		t.Fatalf("stored pull request url = %q", stored.PullRequestURL)
	}
}

func TestOpenPullRequestFailures(t *testing.T) {
	tests := []struct {
		name   string
		gh     string
		commit bool
		reason Reason
	}{
		{"gh missing", "/nonexistent/gh", true, ReasonGHMissing},
		{"gh logged out", "#!/bin/sh\necho 'run gh auth login' >&2\nexit 4\n", true, ReasonGHUnauthenticated},
		{"no commits", fakeGH, false, ReasonNoChanges},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, domain.MergePR, nil)
			if strings.HasPrefix(tt.gh, "#!") {
				if err := os.WriteFile(e.svc.GitHub.Bin, []byte(tt.gh), 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				e.svc.GitHub.Bin = tt.gh
			}
			if tt.commit {
				commit(t, e.dir, "checkpoint", map[string]string{"feature.txt": "one\n"})
			}

			_, err := e.svc.OpenPullRequest(t.Context(), e.ws.ID, "", "")
			wantReason(t, err, tt.reason)
		})
	}
}
