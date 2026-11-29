package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrRemoteRejected = errors.New("remote rejected the update")
	ErrRemoteAuth     = errors.New("remote denied access")
)

var (
	rejectedMarkers = []string{"[rejected]", "[remote rejected]", "non-fast-forward", "fetch first"}
	authMarkers     = []string{
		"Authentication failed",
		"could not read Username",
		"terminal prompts disabled",
		"Permission denied",
		"Repository not found",
		"The requested URL returned error: 403",
	}
)

// Fetch makes the local branch match the remote one. Forcing is safe because Hangar only moves a base branch after pushing it.
func (r Repos) Fetch(ctx context.Context, projectID, branch string) error {
	ref := "refs/heads/" + branch

	return remote(ctx, r.Dir(projectID), "fetch", "--quiet", "--no-tags", "origin", "+"+ref+":"+ref)
}

func (r Repos) Push(ctx context.Context, projectID, rev, branch string) error {
	return remote(ctx, r.Dir(projectID), "push", "--quiet", "--porcelain", "origin", rev+":refs/heads/"+branch)
}

func remote(ctx context.Context, dir string, args ...string) error {
	out, err := run(ctx, dir, args...)
	if err == nil {
		return nil
	}

	msg := out + err.Error()
	switch {
	case containsAny(msg, authMarkers):
		return fmt.Errorf("%w: %w", ErrRemoteAuth, err)
	case containsAny(msg, rejectedMarkers):
		return fmt.Errorf("%w: %w", ErrRemoteRejected, err)
	default:
		return err
	}
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}

	return false
}
