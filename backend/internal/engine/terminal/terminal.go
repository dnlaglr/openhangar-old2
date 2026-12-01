// Package terminal runs a workspace's terminals: shells, presets and its lifecycle scripts.
package terminal

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dnlaglr/openhangar/backend/internal/engine/config"
	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/git"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox/worktree"
	"github.com/dnlaglr/openhangar/backend/internal/engine/store"
	"github.com/dnlaglr/openhangar/backend/internal/engine/term"
)

// RunPreset names the config's run commands; the Run button starts it.
const RunPreset = "run"

const maxSize = 1000

type Terminal struct {
	ID          string
	WorkspaceID string
	Name        string
	CreatedAt   time.Time
	*term.Session
}

// Exited reports whether the process has exited, without blocking.
func (t *Terminal) Exited() bool {
	select {
	case <-t.Done():
		return true
	default:
		return false
	}
}

// Service keeps terminals in memory: they end with the engine, which kills them on Close.
// Terminals run on the host in the worktree, whatever the agents' runtime.
type Service struct {
	Store   *store.Store
	Repos   git.Repos
	Runtime worktree.Runtime
	// KillGrace is how long a terminal gets to exit after its hangup before it is killed.
	KillGrace time.Duration

	mu    sync.Mutex
	terms map[string]*Terminal
}

func New(st *store.Store, repos git.Repos, rt worktree.Runtime) *Service {
	return &Service{Store: st, Repos: repos, Runtime: rt, KillGrace: 5 * time.Second, terms: map[string]*Terminal{}}
}

// Create starts a shell, or the preset's commands, in the workspace.
func (s *Service) Create(ctx context.Context, workspaceID, name, preset string, cols, rows int) (*Terminal, error) {
	if err := CheckSize(cols, rows); err != nil {
		return nil, err
	}
	w, err := s.active(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	argv := []string{cmp.Or(os.Getenv("SHELL"), "sh")}
	if preset != "" {
		c, err := config.Load(s.Runtime.Dir(w.ID))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", err, domain.ErrPrecondition)
		}
		cmds := presets(c)[preset]
		if len(cmds) == 0 {
			return nil, fmt.Errorf("no %q preset in %s: %w", preset, config.File, domain.ErrPrecondition)
		}
		argv = shell(c.Cwd, cmds)
	}

	return s.start(w, cmp.Or(name, preset, "shell"), argv, cols, rows)
}

func presets(c config.Config) map[string][]string {
	p := map[string][]string{RunPreset: c.Run}
	for name, cmd := range c.Presets {
		if name != RunPreset {
			p[name] = []string{cmd}
		}
	}

	return p
}

// shell runs cmds one after another, stopping at the first that fails.
func shell(cwd string, cmds []string) []string {
	script := strings.Join(cmds, " && ")
	if cwd != "" {
		script = "cd '" + strings.ReplaceAll(cwd, "'", `'\''`) + "' && " + script
	}

	return []string{"sh", "-c", script}
}

func CheckSize(cols, rows int) error {
	if cols < 1 || cols > maxSize || rows < 1 || rows > maxSize {
		return fmt.Errorf("terminal size %dx%d must be within 1-%d: %w", cols, rows, maxSize, domain.ErrInvalid)
	}

	return nil
}

func (s *Service) active(ctx context.Context, workspaceID string) (domain.Workspace, error) {
	w, err := s.Store.Workspace(ctx, workspaceID)
	if err == nil && w.Status != domain.WorkspaceActive {
		err = fmt.Errorf("workspace %s is %s: %w", w.ID, w.Status, domain.ErrPrecondition)
	}

	return w, err
}

func (s *Service) env(w domain.Workspace) []string {
	dir := s.Runtime.Dir(w.ID)

	return slices.Concat(os.Environ(), []string{"TERM=xterm-256color", "COLORTERM=truecolor"}, sandbox.NewSpec(w, s.Repos.Dir(w.ProjectID)).Env(dir))
}

// start replaces the workspace's terminal of the same name, so starting "run" again restarts it.
func (s *Service) start(w domain.Workspace, name string, argv []string, cols, rows int) (*Terminal, error) {
	if old := s.find(w.ID, name); old != nil {
		s.remove(old)
	}
	sess, err := term.Start(s.Runtime.Dir(w.ID), s.env(w), cols, rows, argv)
	if err != nil {
		return nil, err
	}
	t := &Terminal{ID: domain.NewID(), WorkspaceID: w.ID, Name: name, CreatedAt: domain.Now(), Session: sess}
	s.mu.Lock()
	s.terms[t.ID] = t
	s.mu.Unlock()

	return t, nil
}

func (s *Service) find(workspaceID, name string) *Terminal {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.terms {
		if t.WorkspaceID == workspaceID && t.Name == name {
			return t
		}
	}

	return nil
}

func (s *Service) Get(id string) (*Terminal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.terms[id]
	if !ok {
		return nil, fmt.Errorf("terminal %s: %w", id, domain.ErrNotFound)
	}

	return t, nil
}

// Listing is a workspace's terminals, oldest first, with what its config offers.
type Listing struct {
	Terminals []*Terminal
	Presets   []string
	Runnable  bool
	ConfigErr error
}

func (s *Service) List(ctx context.Context, workspaceID string) (Listing, error) {
	w, err := s.Store.Workspace(ctx, workspaceID)
	if err != nil {
		return Listing{}, err
	}

	var l Listing
	s.mu.Lock()
	for _, t := range s.terms {
		if t.WorkspaceID == w.ID {
			l.Terminals = append(l.Terminals, t)
		}
	}
	s.mu.Unlock()
	slices.SortFunc(l.Terminals, func(a, b *Terminal) int { return strings.Compare(a.ID, b.ID) })

	if w.Status == domain.WorkspaceActive {
		c, err := config.Load(s.Runtime.Dir(w.ID))
		delete(c.Presets, RunPreset)
		l.Presets, l.Runnable, l.ConfigErr = slices.Sorted(maps.Keys(c.Presets)), len(c.Run) > 0, err
	}

	return l, nil
}

// Close kills the terminal's processes and removes it.
func (s *Service) Close(id string) error {
	t, err := s.Get(id)
	if err != nil {
		return err
	}
	s.remove(t)

	return nil
}

func (s *Service) remove(ts ...*Terminal) {
	s.mu.Lock()
	for _, t := range ts {
		delete(s.terms, t.ID)
	}
	s.mu.Unlock()

	var wg sync.WaitGroup
	for _, t := range ts {
		wg.Go(func() { t.Kill(s.KillGrace) })
	}
	wg.Wait()
}

// Shutdown kills every terminal; call it when the engine stops.
func (s *Service) Shutdown() {
	s.mu.Lock()
	all := slices.Collect(maps.Values(s.terms))
	s.mu.Unlock()
	s.remove(all...)
}
