package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func Run(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := run(ctx, dir, args...)

	return strings.TrimSpace(out), err
}

// run returns stdout untrimmed, and also on failure, because some commands report results through their exit code.
func run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}

	return stdout.String(), nil
}

func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}

	return -1
}

type Repos struct {
	Root string
}

func (r Repos) Dir(projectID string) string {
	return filepath.Join(r.Root, projectID+".git")
}

func (r Repos) Clone(ctx context.Context, projectID, remoteURL string) (defaultBranch string, err error) {
	dir := r.Dir(projectID)
	if err := os.MkdirAll(r.Root, 0o755); err != nil {
		return "", err
	}
	if _, err := Run(ctx, r.Root, "clone", "--bare", "--", remoteURL, dir); err != nil {
		return "", err
	}

	return Run(ctx, dir, "symbolic-ref", "--short", "HEAD")
}

func (r Repos) CreateBranch(ctx context.Context, projectID, branch, from string) error {
	_, err := Run(ctx, r.Dir(projectID), "branch", "--no-track", "--", branch, from)

	return err
}

func (r Repos) DeleteBranch(ctx context.Context, projectID, branch string) error {
	_, err := Run(ctx, r.Dir(projectID), "branch", "-D", "--", branch)

	return err
}

func (r Repos) Resolve(ctx context.Context, projectID, rev string) (string, error) {
	return Run(ctx, r.Dir(projectID), "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
}

// Ahead reports whether head has commits that base lacks.
func (r Repos) Ahead(ctx context.Context, projectID, base, head string) (bool, error) {
	n, err := Run(ctx, r.Dir(projectID), "rev-list", "--count", base+".."+head, "--")

	return n != "0", err
}

// UpdateBranch moves branch to commit only if it still points at old.
func (r Repos) UpdateBranch(ctx context.Context, projectID, branch, commit, old string) error {
	_, err := Run(ctx, r.Dir(projectID), "update-ref", "refs/heads/"+branch, commit, old)

	return err
}
