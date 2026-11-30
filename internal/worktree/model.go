package worktree

type Worktree struct {
	Path        string
	BranchRef   string
	BranchLabel string
	StatusLabel string
	IsDetached  bool
	IsCurrent   bool
	IsDirty     bool
	IsPrunable  bool
	CreatedAt   int64
	LastUsedAt  int64
	Index       int

	// Branch-level status
	IsMerged bool
	Ahead    int
	Behind   int

	// Worktree-level file changes
	Staged    int
	Unstaged  int
	Untracked int

	LastCommitAt int64 // unix nanoseconds of HEAD's commit; 0 if unknown
	// LocalOnly counts commits no remote holds; on a detached HEAD, commits no ref holds at all.
	LocalOnly      int
	LocalOnlyKnown bool
	BaseLabel      string // readable merge base for display, e.g. "origin/main"
}
