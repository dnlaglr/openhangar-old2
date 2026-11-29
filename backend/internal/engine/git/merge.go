package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var ErrNothingToMerge = errors.New("nothing to merge")

type ConflictError struct {
	Paths []string
}

func (e *ConflictError) Error() string {
	return "merge conflicts in " + strings.Join(e.Paths, ", ")
}

// MergeCommit writes a commit that merges head into base without touching any branch or working tree.
// A squash gets base as its only parent; otherwise head is the second parent.
func (r Repos) MergeCommit(ctx context.Context, projectID, base, head, message string, squash bool) (string, error) {
	dir := r.Dir(projectID)
	out, err := run(ctx, dir, "merge-tree", "--write-tree", "--name-only", "--no-messages", base, head)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	switch {
	case err != nil && exitCode(err) == 1:
		paths := slices.Compact(slices.Sorted(slices.Values(lines[1:])))
		return "", &ConflictError{Paths: paths}
	case err != nil:
		return "", err
	}

	tree := lines[0]
	baseTree, err := Run(ctx, dir, "rev-parse", base+"^{tree}")
	if err != nil {
		return "", err
	}
	if tree == baseTree {
		return "", fmt.Errorf("%s already contains %s: %w", base, head, ErrNothingToMerge)
	}

	args := []string{"commit-tree", tree, "-p", base, "-m", message}
	if !squash {
		args = append(args, "-p", head)
	}

	return Run(ctx, dir, args...)
}
