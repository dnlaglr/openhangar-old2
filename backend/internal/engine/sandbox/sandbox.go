package sandbox

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
)

type Spec struct {
	WorkspaceID string
	RepoDir     string
	Branch      string
	Name        string
	PortBase    int
}

func NewSpec(w domain.Workspace, repoDir string) Spec {
	return Spec{WorkspaceID: w.ID, RepoDir: repoDir, Branch: w.Branch(), Name: w.Name, PortBase: w.PortBase}
}

// Env is what every process in the workspace gets: agents, terminals and lifecycle scripts. dir is the worktree.
func (s Spec) Env(dir string) []string {
	return []string{
		"HANGAR_PORT=" + strconv.Itoa(s.PortBase),
		"HANGAR_WORKSPACE_PATH=" + dir,
		"HANGAR_WORKSPACE_NAME=" + s.Name,
		"HANGAR_ROOT_PATH=" + s.RepoDir,
	}
}

type Cmd struct {
	Name string
	Args []string
	Env  []string
}

type Process interface {
	Stdin() io.WriteCloser
	Stdout() io.Reader
	Wait() error
	// Kill stops the process and everything it started, escalating from a graceful signal after a grace period.
	Kill() error
}

type Runtime interface {
	Create(ctx context.Context, spec Spec) error
	Destroy(ctx context.Context, spec Spec) error
	Exec(ctx context.Context, spec Spec, cmd Cmd) (Process, error)
	Isolated() bool
}

func Output(ctx context.Context, rt Runtime, spec Spec, cmd Cmd) (string, error) {
	p, err := rt.Exec(ctx, spec, cmd)
	if err != nil {
		return "", err
	}

	closeErr := p.Stdin().Close()
	out, readErr := io.ReadAll(p.Stdout())
	if err := errors.Join(p.Wait(), readErr, closeErr); err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}
