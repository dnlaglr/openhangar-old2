package ship

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/dnlaglr/openhangar/backend/internal/engine/chat"
	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/git"
	"github.com/dnlaglr/openhangar/backend/internal/engine/github"
	"github.com/dnlaglr/openhangar/backend/internal/engine/workspace"
)

type Strategy string

const (
	Squash Strategy = "squash"
	Merge  Strategy = "merge"
)

// Service gets a workspace's branch into its project's base branch, by pull request or by merging locally.
type Service struct {
	Workspaces workspace.Service
	Chats      *chat.Service
	GitHub     github.CLI
}

func (s Service) Diff(ctx context.Context, workspaceID string) (base string, d git.Diff, err error) {
	w, p, err := s.load(ctx, workspaceID)
	if err != nil {
		return "", git.Diff{}, err
	}
	d, err = s.Workspaces.Repos.Diff(ctx, p.ID, p.DefaultBranch, w.Branch())

	return p.DefaultBranch, d, err
}

// OpenPullRequest pushes the branch and opens a pull request for it, or reuses the one already open.
func (s Service) OpenPullRequest(ctx context.Context, workspaceID, title, body string) (domain.Workspace, error) {
	w, p, err := s.loadFor(ctx, workspaceID, domain.MergePR)
	if err != nil {
		return domain.Workspace{}, err
	}
	release, err := s.hold(ctx, w)
	if err != nil {
		return domain.Workspace{}, err
	}
	defer release()

	repos := s.Workspaces.Repos
	ahead, err := repos.Ahead(ctx, p.ID, p.DefaultBranch, w.Branch())
	if err != nil {
		return domain.Workspace{}, err
	}
	if !ahead {
		return domain.Workspace{}, &Error{Reason: ReasonNoChanges, Err: fmt.Errorf("%s has no commits ahead of %s", w.Branch(), p.DefaultBranch)}
	}
	if err := repos.Push(ctx, p.ID, w.Branch(), w.Branch()); err != nil {
		return domain.Workspace{}, classify(err)
	}

	url, err := s.GitHub.OpenPullRequest(ctx, p.RemoteURL, w.Branch())
	if err == nil && url == "" {
		url, err = s.GitHub.CreatePullRequest(ctx, p.RemoteURL, p.DefaultBranch, w.Branch(), cmp.Or(title, w.Name), body)
	}
	if err != nil {
		return domain.Workspace{}, classify(err)
	}

	w.PullRequestURL, w.UpdatedAt = url, domain.Now()

	return w, s.Workspaces.Store.SetWorkspacePullRequestURL(ctx, w.ID, url, w.UpdatedAt)
}

// Merge merges the branch into the base branch and pushes the base, then optionally archives the workspace.
// The local base only moves once the push succeeded, so a rejected push changes nothing.
func (s Service) Merge(ctx context.Context, workspaceID string, strategy Strategy, message string, archive bool) (domain.Workspace, error) {
	w, p, err := s.loadFor(ctx, workspaceID, domain.MergeLocal)
	if err != nil {
		return domain.Workspace{}, err
	}
	release, err := s.hold(ctx, w)
	if err != nil {
		return domain.Workspace{}, err
	}
	defer release()

	repos := s.Workspaces.Repos
	if err := repos.Fetch(ctx, p.ID, p.DefaultBranch); err != nil {
		return domain.Workspace{}, classify(err)
	}
	base, err := repos.Resolve(ctx, p.ID, p.DefaultBranch)
	if err != nil {
		return domain.Workspace{}, err
	}
	head, err := repos.Resolve(ctx, p.ID, w.Branch())
	if err != nil {
		return domain.Workspace{}, err
	}

	commit, err := repos.MergeCommit(ctx, p.ID, base, head, cmp.Or(message, w.Name), strategy != Merge)
	if err != nil {
		return domain.Workspace{}, classify(err)
	}
	if err := repos.Push(ctx, p.ID, commit, p.DefaultBranch); err != nil {
		return domain.Workspace{}, classify(err)
	}
	if err := repos.UpdateBranch(ctx, p.ID, p.DefaultBranch, commit, base); err != nil {
		return domain.Workspace{}, err
	}

	w.MergeCommit, w.UpdatedAt = commit, domain.Now()
	if err := s.Workspaces.Store.SetWorkspaceMergeCommit(ctx, w.ID, commit, w.UpdatedAt); err != nil {
		return domain.Workspace{}, err
	}
	if !archive {
		return w, nil
	}
	release()

	return s.archive(ctx, w)
}

func (s Service) archive(ctx context.Context, w domain.Workspace) (domain.Workspace, error) {
	if w.Status == domain.WorkspaceActive {
		if _, err := s.Workspaces.Idle(ctx, w.ID); err != nil {
			return domain.Workspace{}, err
		}
	}

	return s.Workspaces.Archive(ctx, w.ID)
}

func (s Service) load(ctx context.Context, workspaceID string) (domain.Workspace, domain.Project, error) {
	w, err := s.Workspaces.Store.Workspace(ctx, workspaceID)
	if err != nil {
		return domain.Workspace{}, domain.Project{}, err
	}
	p, err := s.Workspaces.Store.Project(ctx, w.ProjectID)

	return w, p, err
}

func (s Service) loadFor(ctx context.Context, workspaceID string, mode domain.MergeMode) (domain.Workspace, domain.Project, error) {
	w, p, err := s.load(ctx, workspaceID)
	switch {
	case err != nil:
		return domain.Workspace{}, domain.Project{}, err
	case p.CodeRemote != domain.CodeRemoteProject:
		return domain.Workspace{}, domain.Project{}, fmt.Errorf("code remote %s: %w", p.CodeRemote, domain.ErrUnsupported)
	case p.MergeMode != mode:
		return domain.Workspace{}, domain.Project{}, fmt.Errorf("project %s merges by %s, not %s: %w", p.ID, p.MergeMode, mode, domain.ErrPrecondition)
	case w.Status != domain.WorkspaceActive && w.Status != domain.WorkspaceIdle:
		return domain.Workspace{}, domain.Project{}, fmt.Errorf("workspace %s is %s: %w", w.ID, w.Status, domain.ErrPrecondition)
	}

	return w, p, nil
}

func (s Service) hold(ctx context.Context, w domain.Workspace) (func(), error) {
	release, err := s.Chats.Hold(ctx, w)
	if err != nil {
		return nil, classify(err)
	}

	return sync.OnceFunc(release), nil
}

func classify(err error) error {
	var conflict *git.ConflictError
	switch {
	case errors.As(err, &conflict):
		return &Error{Reason: ReasonConflict, Paths: conflict.Paths, Err: err}
	case errors.Is(err, chat.ErrBusy):
		return &Error{Reason: ReasonBusy, Err: err}
	case errors.Is(err, git.ErrNothingToMerge):
		return &Error{Reason: ReasonNoChanges, Err: err}
	case errors.Is(err, git.ErrRemoteRejected):
		return &Error{Reason: ReasonRemoteRejected, Err: err}
	case errors.Is(err, git.ErrRemoteAuth):
		return &Error{Reason: ReasonRemoteAuth, Err: err}
	case errors.Is(err, github.ErrMissing):
		return &Error{Reason: ReasonGHMissing, Err: err}
	case errors.Is(err, github.ErrUnauthenticated):
		return &Error{Reason: ReasonGHUnauthenticated, Err: err}
	default:
		return err
	}
}
