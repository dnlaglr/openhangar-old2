package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type FileStatus string

const (
	FileAdded    FileStatus = "added"
	FileModified FileStatus = "modified"
	FileDeleted  FileStatus = "deleted"
	FileRenamed  FileStatus = "renamed"
)

type FileDiff struct {
	Path      string
	OldPath   string
	Status    FileStatus
	Binary    bool
	Additions int
	Deletions int
	Patch     string
}

type Diff struct {
	BaseCommit string
	HeadCommit string
	Files      []FileDiff
}

var diffFlags = []string{"diff", "-M", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/"}

// Diff compares head with its merge-base with base, like a pull request does, so commits that base gained since don't show up.
func (r Repos) Diff(ctx context.Context, projectID, base, head string) (Diff, error) {
	dir := r.Dir(projectID)
	mergeBase, err := Run(ctx, dir, "merge-base", "--end-of-options", base, head)
	if err != nil {
		return Diff{}, err
	}
	headCommit, err := r.Resolve(ctx, projectID, head)
	if err != nil {
		return Diff{}, err
	}

	stats, err := run(ctx, dir, append(diffFlags, "--raw", "--numstat", "-z", mergeBase, headCommit, "--")...)
	if err != nil {
		return Diff{}, err
	}
	files, err := parseStats(stats)
	if err != nil {
		return Diff{}, err
	}

	patch, err := run(ctx, dir, append(diffFlags, mergeBase, headCommit, "--")...)
	if err != nil {
		return Diff{}, err
	}
	patches := splitPatch(patch)
	if len(patches) != len(files) {
		return Diff{}, fmt.Errorf("diff has %d patches for %d files", len(patches), len(files))
	}
	for i := range files {
		files[i].Patch = patches[i]
	}

	return Diff{BaseCommit: mergeBase, HeadCommit: headCommit, Files: files}, nil
}

// parseStats reads `--raw --numstat -z` output: one raw record per file, then one numstat record per file, in the same order.
func parseStats(out string) ([]FileDiff, error) {
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	var files []FileDiff
	i := 0
	for ; i < len(fields) && strings.HasPrefix(fields[i], ":"); i++ {
		meta := strings.Fields(fields[i])
		if len(meta) != 5 {
			return nil, fmt.Errorf("unexpected raw diff record %q", fields[i])
		}
		f := FileDiff{Status: fileStatus(meta[4][0])}
		if f.Status == FileRenamed {
			f.OldPath, i = fields[i+1], i+1
		}
		f.Path, i = fields[i+1], i+1
		files = append(files, f)
	}

	for n := range files {
		if i >= len(fields) {
			return nil, fmt.Errorf("numstat missing for %s", files[n].Path)
		}
		counts := strings.SplitN(fields[i], "\t", 3)
		if len(counts) != 3 {
			return nil, fmt.Errorf("unexpected numstat record %q", fields[i])
		}
		if counts[0] == "-" {
			files[n].Binary = true
		} else {
			files[n].Additions, _ = strconv.Atoi(counts[0])
			files[n].Deletions, _ = strconv.Atoi(counts[1])
		}
		i++
		if counts[2] == "" {
			i += 2
		}
	}

	return files, nil
}

func fileStatus(letter byte) FileStatus {
	switch letter {
	case 'A':
		return FileAdded
	case 'D':
		return FileDeleted
	case 'R':
		return FileRenamed
	default:
		return FileModified
	}
}

func splitPatch(patch string) []string {
	var out []string
	for chunk := range strings.SplitSeq(patch, "\ndiff --git ") {
		if chunk == "" {
			continue
		}
		if len(out) > 0 {
			chunk = "diff --git " + chunk
		}
		out = append(out, ensureNewline(chunk))
	}

	return out
}

func ensureNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}

	return s + "\n"
}
