package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ww/internal/worktree"
)

var ErrNotGitRepository = errors.New("not a git repository")

type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout []byte, stderr []byte, err error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// SkippedWorktrees describes registered worktrees that ListWorktrees could not use.
type SkippedWorktrees struct {
	Stale  int      // directory is gone; `git worktree prune` clears the record
	Broken []string // directory exists but its .git link is broken; needs `git worktree repair`
}

func ListWorktrees(ctx context.Context, runner Runner) (string, []worktree.Worktree, SkippedWorktrees, error) {
	var skipped SkippedWorktrees
	currentPath, repoKey, err := currentRepoContext(ctx, runner)
	if err != nil {
		return "", nil, skipped, err
	}

	worktreeOut, worktreeErr, err := runner.Run(ctx, "git", "-C", currentPath, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		if isNotGitRepository(err, worktreeOut, worktreeErr) {
			return "", nil, skipped, ErrNotGitRepository
		}
		return "", nil, skipped, fmt.Errorf("git worktree list: %w", err)
	}

	allItems, err := worktree.ParsePorcelainZ(string(worktreeOut))
	if err != nil {
		return "", nil, skipped, err
	}

	items := allItems[:0]
	for _, wt := range allItems {
		if wt.IsPrunable {
			skipped.Stale++
		} else {
			items = append(items, wt)
		}
	}

	for i := range items {
		items[i].IsCurrent = filepath.Clean(items[i].Path) == filepath.Clean(currentPath)
	}
	annotateCreationTimes(items)
	// IsDirty is set here as a baseline. AnnotateExtendedStatus (called separately,
	// best-effort) re-derives it from detailed file change counts. The duplication is
	// intentional: if AnnotateExtendedStatus fails or is skipped, IsDirty is still correct.
	usable := items[:0]
	for _, wt := range items {
		dirty, err := worktreeDirty(ctx, runner, wt.Path)
		if errors.Is(err, ErrNotGitRepository) {
			// Broken .git link (e.g. the main repo moved); skip it instead of failing the whole list.
			skipped.Broken = append(skipped.Broken, wt.Path)
			continue
		}
		if err != nil {
			return "", nil, skipped, err
		}
		wt.IsDirty = dirty
		usable = append(usable, wt)
	}

	return repoKey, usable, skipped, nil
}

// PruneWorktrees clears records of worktrees whose directories no longer exist.
func PruneWorktrees(ctx context.Context, runner Runner) error {
	currentPath, repoKey, err := currentRepoContext(ctx, runner)
	if err != nil {
		return err
	}
	_, errOut, err := runner.Run(ctx, "git", "-C", repositoryRoot(currentPath, repoKey), "worktree", "prune")
	if err != nil {
		return commandError("git worktree prune", err, errOut)
	}
	return nil
}

func CurrentRepoKey(ctx context.Context, runner Runner) (string, error) {
	_, repoKey, err := currentRepoContext(ctx, runner)
	if err != nil {
		return "", err
	}
	return repoKey, nil
}

func currentRepoContext(ctx context.Context, runner Runner) (string, string, error) {
	rootOut, rootErr, err := runner.Run(ctx, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		if isNotGitRepository(err, rootOut, rootErr) {
			return "", "", ErrNotGitRepository
		}
		return "", "", fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}

	currentPath := strings.TrimSpace(string(rootOut))
	commonDirOut, commonDirErr, err := runner.Run(ctx, "git", "-C", currentPath, "rev-parse", "--git-common-dir")
	if err != nil {
		if isNotGitRepository(err, commonDirOut, commonDirErr) {
			return "", "", ErrNotGitRepository
		}
		return "", "", fmt.Errorf("git rev-parse --git-common-dir: %w", err)
	}

	return currentPath, cleanPath(currentPath, commonDirOut), nil
}

func isNotGitRepository(err error, stdout []byte, stderr []byte) bool {
	combined := strings.ToLower(string(stdout) + " " + string(stderr) + " " + err.Error())
	return strings.Contains(combined, "not a git repository")
}

func cleanPath(base string, raw []byte) string {
	return cleanPathString(base, strings.TrimSpace(string(raw)))
}

func cleanPathString(base, raw string) string {
	if raw == "" {
		return ""
	}
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw)
	}
	return filepath.Clean(filepath.Join(base, raw))
}

// AnnotateExtendedStatus populates IsMerged, Ahead, Behind, Staged, Unstaged,
// Untracked on each worktree item. Queries run concurrently. baseBranch is the
// default branch name (e.g. "main"). IsDirty is derived from file change counts.
func AnnotateExtendedStatus(ctx context.Context, runner Runner, items []worktree.Worktree, baseBranch string) error {
	type result struct {
		index int
		err   error
	}

	ch := make(chan result, len(items))
	for i := range items {
		go func(idx int) {
			item := &items[idx]

			// File change counts (all worktrees)
			staged, unstaged, untracked, err := FileChangeCounts(ctx, runner, item.Path)
			if err != nil {
				ch <- result{idx, err}
				return
			}
			item.Staged = staged
			item.Unstaged = unstaged
			item.Untracked = untracked
			item.IsDirty = staged+unstaged+untracked > 0
			item.LastCommitAt = lastCommitAt(ctx, runner, item.Path)
			if n, ok := localOnlyCommits(ctx, runner, item.Path, item.IsDetached || item.BranchRef == ""); ok {
				item.LocalOnly, item.LocalOnlyKnown = n, true
			}

			// Branch-level checks: skip for detached HEAD and the base branch itself
			if item.IsDetached || item.BranchLabel == baseBranch || item.BranchRef == "" {
				ch <- result{idx, nil}
				return
			}

			// Ahead/behind (computed first, used by merged check below)
			ahead, behind, err := AheadBehind(ctx, runner, item.Path, item.BranchLabel, baseBranch)
			if err != nil {
				ch <- result{idx, err}
				return
			}
			item.Ahead = ahead
			item.Behind = behind

			// Identical to the base: either just created (not merged) or its work already
			// landed and the base caught up (merged). The reflog tells them apart.
			if ahead == 0 && behind == 0 {
				item.IsMerged = branchHasOwnHistory(ctx, runner, item.Path, item.BranchLabel)
				ch <- result{idx, nil}
				return
			}
			merged, err := BranchMergedIntoBase(ctx, runner, item.Path, item.BranchLabel, baseBranch)
			if err != nil {
				ch <- result{idx, err}
				return
			}
			item.IsMerged = merged

			ch <- result{idx, nil}
		}(i)
	}

	for range items {
		r := <-ch
		if r.err != nil {
			return r.err
		}
	}
	return nil
}

// lastCommitAt returns HEAD's commit time in unix nanoseconds, or 0 when it cannot be read.
func lastCommitAt(ctx context.Context, runner Runner, path string) int64 {
	out, _, err := runner.Run(ctx, "git", "-C", path, "log", "-1", "--format=%ct")
	if err != nil {
		return 0
	}
	secs, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0
	}
	return secs * int64(time.Second)
}

// localOnlyCommits counts commits on HEAD that no remote branch holds. On a detached HEAD
// it counts commits no branch, remote branch or tag holds, i.e. what removal would lose.
func localOnlyCommits(ctx context.Context, runner Runner, path string, detached bool) (int, bool) {
	args := []string{"-C", path, "rev-list", "--count", "HEAD", "--not", "--remotes"}
	if detached {
		args = []string{"-C", path, "rev-list", "--count", "HEAD", "--not", "--branches", "--remotes", "--tags"}
	}
	out, _, err := runner.Run(ctx, "git", args...)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, false
	}
	return n, true
}
