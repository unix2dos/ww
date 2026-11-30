package git

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"ww/internal/worktree"
)

type RemovalPreview struct {
	Worktree     worktree.Worktree
	BaseBranch   string
	Dirty        bool
	BranchMerged bool
	DeleteBranch bool
	// Fresh marks a branch that is identical to the base and has never had a commit or merge
	// of its own: just created, not finished, so cleanup should not batch-delete it.
	Fresh bool
}

type RemoveOptions struct {
	BaseBranch string
	Force      bool
}

type RemoveResult struct {
	WorktreePath     string
	Branch           string
	BaseBranch       string
	RemovedWorktree  bool
	DeletedBranch    bool
	KeptBranchReason string
}

func PreviewRemoval(ctx context.Context, runner Runner, item worktree.Worktree, baseBranch string) (RemovalPreview, error) {
	if baseBranch == "" && item.BranchRef != "" {
		return RemovalPreview{}, fmt.Errorf("base branch is required for removal preview")
	}

	dirty, err := worktreeDirty(ctx, runner, item.Path)
	if err != nil {
		return RemovalPreview{}, err
	}

	preview := RemovalPreview{
		Worktree:   item,
		BaseBranch: baseBranch,
		Dirty:      dirty,
	}
	if item.BranchRef == "" {
		return preview, nil
	}

	merged, err := branchMergedInto(ctx, runner, item.Path, item.BranchLabel, baseBranch)
	if err != nil {
		return RemovalPreview{}, err
	}
	preview.BranchMerged = merged
	preview.DeleteBranch = merged && item.BranchLabel != baseBranch
	preview.Fresh = merged && identicalToBase(ctx, runner, item.Path, item.BranchLabel, baseBranch) &&
		!branchHasOwnHistory(ctx, runner, item.Path, item.BranchLabel)
	return preview, nil
}

func RemoveWorktree(ctx context.Context, runner Runner, item worktree.Worktree, opts RemoveOptions) (RemoveResult, error) {
	if item.IsCurrent {
		return RemoveResult{}, fmt.Errorf("cannot remove the active worktree")
	}
	if opts.BaseBranch == "" && item.BranchRef != "" {
		return RemoveResult{}, fmt.Errorf("base branch is required for removal")
	}

	preview, err := PreviewRemoval(ctx, runner, item, opts.BaseBranch)
	if err != nil {
		return RemoveResult{}, err
	}
	if preview.Dirty && !opts.Force {
		return RemoveResult{}, fmt.Errorf("worktree has uncommitted changes; rerun with --force")
	}

	currentPath, repoKey, err := currentRepoContext(ctx, runner)
	if err != nil {
		return RemoveResult{}, err
	}
	root := repositoryRoot(currentPath, repoKey)

	args := []string{"-C", root, "worktree", "remove"}
	if opts.Force {
		args = append(args, "-f")
	}
	args = append(args, item.Path)

	removeOut, removeErr, err := runner.Run(ctx, "git", args...)
	if err != nil {
		if isNotGitRepository(err, removeOut, removeErr) {
			return RemoveResult{}, ErrNotGitRepository
		}
		return RemoveResult{}, commandError("git worktree remove", err, removeErr)
	}

	result := RemoveResult{
		WorktreePath:    item.Path,
		Branch:          item.BranchLabel,
		BaseBranch:      opts.BaseBranch,
		RemovedWorktree: true,
	}

	if item.BranchRef == "" {
		result.KeptBranchReason = "detached"
		return result, nil
	}
	if !preview.DeleteBranch {
		if item.BranchLabel == opts.BaseBranch {
			result.KeptBranchReason = "base branch"
			return result, nil
		}
	}
	if !preview.BranchMerged {
		result.KeptBranchReason = "not merged"
		return result, nil
	}

	// -D: ww already verified the branch is merged into the base (local or origin); git's own -d
	// check compares against the upstream or HEAD instead and would refuse here.
	deleteOut, deleteErr, err := runner.Run(ctx, "git", "-C", root, "branch", "-D", item.BranchLabel)
	if err != nil {
		if isNotGitRepository(err, deleteOut, deleteErr) {
			return result, ErrNotGitRepository
		}
		return result, commandError("git branch -D", err, deleteErr)
	}

	result.DeletedBranch = true
	return result, nil
}

func worktreeDirty(ctx context.Context, runner Runner, path string) (bool, error) {
	out, errOut, err := runner.Run(ctx, "git", "-C", path, "status", "--porcelain", "--", ".", ":(exclude).worktrees")
	if err != nil {
		if isNotGitRepository(err, out, errOut) {
			return false, ErrNotGitRepository
		}
		return false, commandError("git status --porcelain -- . :(exclude).worktrees", err, errOut)
	}
	return len(bytes.TrimSpace(out)) > 0, nil
}

func branchMergedInto(ctx context.Context, runner Runner, path, branch, baseBranch string) (bool, error) {
	merged, err := branchListedAsMerged(ctx, runner, path, branch, baseBranch)
	if err != nil || merged {
		return merged, err
	}
	// A stale local base must not hide branches that already landed on the remote base.
	remoteRef := "refs/remotes/origin/" + baseBranch
	if _, _, err := runner.Run(ctx, "git", "-C", path, "rev-parse", "--verify", "--quiet", remoteRef); err != nil {
		return false, nil
	}
	return branchListedAsMerged(ctx, runner, path, branch, remoteRef)
}

func branchListedAsMerged(ctx context.Context, runner Runner, path, branch, base string) (bool, error) {
	out, errOut, err := runner.Run(ctx, "git", "-C", path, "branch", "--format=%(refname:short)", "--merged", base)
	if err != nil {
		if isNotGitRepository(err, out, errOut) {
			return false, ErrNotGitRepository
		}
		return false, commandError("git branch --merged", err, errOut)
	}

	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == branch {
			return true, nil
		}
	}
	return false, nil
}

// WorktreeReview is what a person needs to decide whether to remove a worktree anyway.
type WorktreeReview struct {
	Files []string // `git status --porcelain` lines; these are lost on removal
	// LocalOnly lists commits no remote holds. For a detached HEAD it lists commits no branch,
	// remote branch or tag holds either, which are lost on removal.
	LocalOnly    []string
	LastCommitAt int64 // unix nanoseconds; 0 if unknown
}

// ReviewDetails compares against every ref rather than the base branch alone, so repos that
// integrate through another branch (e.g. dev before main) do not report inflated counts.
func ReviewDetails(ctx context.Context, runner Runner, path string, detached bool) (WorktreeReview, error) {
	var review WorktreeReview
	out, errOut, err := runner.Run(ctx, "git", "-C", path, "status", "--porcelain", "--", ".", ":(exclude).worktrees")
	if err != nil {
		return review, commandError("git status --porcelain", err, errOut)
	}
	review.Files = nonEmptyLines(out)

	args := []string{"-C", path, "log", "--oneline", "HEAD", "--not", "--remotes"}
	if detached {
		args = []string{"-C", path, "log", "--oneline", "HEAD", "--not", "--branches", "--remotes", "--tags"}
	}
	out, errOut, err = runner.Run(ctx, "git", args...)
	if err != nil {
		return review, commandError("git log --oneline", err, errOut)
	}
	review.LocalOnly = nonEmptyLines(out)
	review.LastCommitAt = lastCommitAt(ctx, runner, path)
	return review, nil
}

func nonEmptyLines(out []byte) []string {
	var lines []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// identicalToBase reports whether the branch tip equals the local or origin base tip.
func identicalToBase(ctx context.Context, runner Runner, path, branch, baseBranch string) bool {
	tip := revParse(ctx, runner, path, "refs/heads/"+branch)
	if tip == "" {
		return false
	}
	for _, base := range []string{baseBranch, "refs/remotes/origin/" + baseBranch} {
		if revParse(ctx, runner, path, base) == tip {
			return true
		}
	}
	return false
}

func revParse(ctx context.Context, runner Runner, path, ref string) string {
	out, _, err := runner.Run(ctx, "git", "-C", path, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// branchHasOwnHistory reports whether the branch reflog shows anything beyond its creation,
// such as a commit or merge. It tells "work finished and landed" from "just created" when the
// branch tip equals the base. A missing reflog counts as no history.
func branchHasOwnHistory(ctx context.Context, runner Runner, path, branch string) bool {
	out, _, err := runner.Run(ctx, "git", "-C", path, "reflog", "show", "--format=%gs", "refs/heads/"+branch)
	if err != nil {
		return false
	}
	return len(nonEmptyLines(out)) > 1
}
