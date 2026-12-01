package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
)

var at = time.UnixMilli(1_790_000_000_000).UTC()

func openAt(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { s.Close() })

	return s
}

func seed(t *testing.T, s *Store) (domain.Project, domain.Workspace, domain.Chat) {
	t.Helper()
	ctx := t.Context()

	p := domain.Project{
		ID:            domain.NewID(),
		Name:          "hangar",
		RemoteURL:     "git@github.com:dnlaglr/openhangar.git",
		DefaultBranch: "main",
		MergeMode:     domain.MergePR,
		CreatedAt:     at,
	}

	w := domain.Workspace{
		ID: domain.NewID(), ProjectID: p.ID, Name: "Fix login", Slug: "fix-login",
		Status: domain.WorkspaceCreated, CreatedAt: at, UpdatedAt: at,
	}

	c := domain.Chat{
		ID: domain.NewID(), WorkspaceID: w.ID, Title: "Fix login",
		Agent:             domain.Agent{Provider: "claude-code", Model: "haiku", Effort: "low"},
		ProviderSessionID: "sess-1", CreatedAt: at,
	}

	if err := s.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	w, err := s.CreateWorkspace(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateChat(ctx, c); err != nil {
		t.Fatal(err)
	}

	return p, w, c
}

func TestMigrateAppliesOnlyPending(t *testing.T) {
	ctx := t.Context()
	conn, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	fsys := fstest.MapFS{"0001_a.sql": {Data: []byte("CREATE TABLE a (x INTEGER);")}}
	if err := migrate(ctx, conn, fsys); err != nil {
		t.Fatal(err)
	}

	fsys["0002_b.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE b (x INTEGER);")}
	if err := migrate(ctx, conn, fsys); err != nil {
		t.Fatalf("second run must skip 0001 and apply only 0002: %v", err)
	}

	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 2 {
		t.Fatalf("user_version = %d, want 2", version)
	}
}

func TestReopenKeepsRowsAndMachineID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "engine.db")
	s := openAt(t, path)
	p, w, c := seed(t, s)
	machineID := s.MachineID()
	s.Close()

	s = openAt(t, path)
	ctx := t.Context()
	if s.MachineID() != machineID || machineID == "" {
		t.Fatalf("machine id %q after reopen, want %q", s.MachineID(), machineID)
	}

	gotP, err := s.Project(ctx, p.ID)
	if err != nil || !reflect.DeepEqual(gotP, p) {
		t.Fatalf("project = %+v, %v; want %+v", gotP, err, p)
	}

	gotW, err := s.Workspace(ctx, w.ID)
	if err != nil || !reflect.DeepEqual(gotW, w) {
		t.Fatalf("workspace = %+v, %v; want %+v", gotW, err, w)
	}

	gotC, err := s.Chats(ctx, w.ID)
	if err != nil || !reflect.DeepEqual(gotC, []domain.Chat{c}) {
		t.Fatalf("chats = %+v, %v; want [%+v]", gotC, err, c)
	}

	if _, err := s.Workspace(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing workspace err = %v, want ErrNotFound", err)
	}
}

func TestWorkspaceStatusIsCompareAndSet(t *testing.T) {
	s := openAt(t, filepath.Join(t.TempDir(), "engine.db"))
	_, w, _ := seed(t, s)
	ctx := t.Context()

	if err := s.SetWorkspaceStatus(ctx, w.ID, domain.WorkspaceCreated, domain.WorkspaceActive, at); err != nil {
		t.Fatal(err)
	}

	if err := s.SetWorkspaceStatus(ctx, w.ID, domain.WorkspaceCreated, domain.WorkspaceActive, at); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("stale from-status err = %v, want ErrInvalidTransition", err)
	}

	if err := s.SetWorkspaceStatus(ctx, w.ID, domain.WorkspaceActive, domain.WorkspaceCreated, at); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("active -> created err = %v, want ErrInvalidTransition", err)
	}
}

func TestWorkspacesTakeLowestFreePortBlock(t *testing.T) {
	s := openAt(t, filepath.Join(t.TempDir(), "engine.db"))
	p, first, _ := seed(t, s)
	ctx := t.Context()

	create := func(slug string) domain.Workspace {
		t.Helper()
		w, err := s.CreateWorkspace(ctx, domain.Workspace{
			ID: domain.NewID(), ProjectID: p.ID, Name: slug, Slug: slug,
			Status: domain.WorkspaceActive, CreatedAt: at, UpdatedAt: at,
		})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	second, third := create("second"), create("third")
	if got := []int{first.PortBase, second.PortBase, third.PortBase}; !reflect.DeepEqual(got, []int{40000, 40010, 40020}) {
		t.Fatalf("port bases = %v, want 40000, 40010, 40020", got)
	}

	if err := s.SetWorkspaceStatus(ctx, second.ID, domain.WorkspaceActive, domain.WorkspaceArchived, at); err != nil {
		t.Fatal(err)
	}
	if got := create("fourth").PortBase; got != 40010 {
		t.Fatalf("after archiving the second workspace, next port base = %d, want its 40010", got)
	}
	if got := create("fifth").PortBase; got != 40030 {
		t.Fatalf("next port base = %d, want 40030", got)
	}
}

func TestPortMigrationGivesLiveWorkspacesDistinctBlocks(t *testing.T) {
	ctx := t.Context()
	conn, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	before := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_chat_agent.sql", "0003_workspace_merge.sql", "0004_trim_scope.sql"} {
		data, err := fs.ReadFile(migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = &fstest.MapFile{Data: data}
	}
	if err := migrate(ctx, conn, before); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO projects (id, name, remote_url, default_branch, merge_mode, created_at) VALUES ('p', 'p', 'u', 'main', 'pr', 1);
		INSERT INTO workspaces (id, project_id, name, slug, status, created_at, updated_at) VALUES
			('w1', 'p', 'a', 'a', 'active', 1, 1),
			('w2', 'p', 'b', 'b', 'archived', 2, 2),
			('w3', 'p', 'c', 'c', 'active', 3, 3);`); err != nil {
		t.Fatal(err)
	}

	if err := migrate(ctx, conn, migrations); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	rows, err := conn.QueryContext(ctx, "SELECT id, port_base FROM workspaces")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var port int
		if err := rows.Scan(&id, &port); err != nil {
			t.Fatal(err)
		}
		got[id] = port
	}
	if want := map[string]int{"w1": 40000, "w2": 0, "w3": 40010}; !reflect.DeepEqual(got, want) {
		t.Fatalf("port bases = %v, want %v", got, want)
	}
}

func TestEventsAreAppendOnly(t *testing.T) {
	s := openAt(t, filepath.Join(t.TempDir(), "engine.db"))
	_, _, c := seed(t, s)
	ctx := t.Context()

	var want []domain.Event
	for _, id := range []string{"c", "b", "a"} {
		e := domain.Event{
			ID: id, ChatID: c.ID, Author: "user", MachineID: s.MachineID(),
			Type: "message", Payload: json.RawMessage(`{"text":"` + id + `"}`), CreatedAt: at,
		}
		if err := s.AppendEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
		want = append(want, e)
	}

	got, err := s.Events(ctx, c.ID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %+v, %v; want append order %+v", got, err, want)
	}

	mustFail := func(query string) {
		t.Helper()
		if _, err := s.sql.ExecContext(ctx, query); err == nil {
			t.Fatalf("%q succeeded, events must be immutable", query)
		}
	}
	mustFail(`UPDATE events SET payload = '{}' WHERE id = 'a'`)
	mustFail(`DELETE FROM events WHERE id = 'a'`)
	if _, err := s.sql.ExecContext(ctx, `UPDATE events SET seq = 1 WHERE id = 'a'`); err != nil {
		t.Fatalf("assigning seq once must succeed: %v", err)
	}
	mustFail(`UPDATE events SET seq = 2 WHERE id = 'a'`)
}
