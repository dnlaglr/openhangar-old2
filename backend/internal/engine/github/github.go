package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
)

var (
	ErrMissing         = errors.New("gh is not installed")
	ErrUnauthenticated = errors.New("gh is not logged in")
)

// exitAuthRequired is the exit code gh uses when it has no valid login.
const exitAuthRequired = 4

// CLI opens pull requests through the gh executable. The repository comes from the project's remote URL,
// which gh accepts in place of OWNER/REPO, so no checkout is needed.
type CLI struct {
	Bin string
}

// OpenPullRequest returns the URL of the open pull request for head, or "" when there is none.
func (c CLI) OpenPullRequest(ctx context.Context, repo, head string) (string, error) {
	out, err := c.run(ctx, "pr", "list", "--repo", repo, "--head", head, "--state", "open", "--json", "url", "--limit", "1")
	if err != nil {
		return "", err
	}

	var prs []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return "", fmt.Errorf("gh pr list: %w", err)
	}
	if len(prs) == 0 {
		return "", nil
	}

	return prs[0].URL, nil
}

func (c CLI) CreatePullRequest(ctx context.Context, repo, base, head, title, body string) (string, error) {
	out, err := c.run(ctx, "pr", "create", "--repo", repo, "--base", base, "--head", head, "--title", title, "--body", body)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")

	return lines[len(lines)-1], nil
}

func (c CLI) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return stdout.String(), nil
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("%w: %w", ErrMissing, err)
	case errors.As(err, &exit) && exit.ExitCode() == exitAuthRequired:
		return "", fmt.Errorf("%w: %s", ErrUnauthenticated, strings.TrimSpace(stderr.String()))
	default:
		return "", fmt.Errorf("gh %s %s: %w: %s", args[0], args[1], err, strings.TrimSpace(stderr.String()))
	}
}
