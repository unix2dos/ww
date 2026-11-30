package ui

import (
	"bytes"
	"strings"
	"testing"

	"ww/internal/worktree"
)

func TestFormatSummaryShowsSummaryWithSafeToRemove(t *testing.T) {
	items := []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
		{Index: 2, BranchLabel: "fix/typo", Path: "/wt/fix-typo", IsMerged: true},
		{Index: 3, BranchLabel: "feat-a", Path: "/wt/feat-a", Ahead: 5},
	}

	got := FormatSummary(items)

	if !strings.Contains(got, "3 worktrees") {
		t.Fatalf("expected '3 worktrees' in summary, got %q", got)
	}
	if !strings.Contains(got, "safe to remove") {
		t.Fatalf("expected 'safe to remove' in summary, got %q", got)
	}
	if !strings.Contains(got, "ww rm 2") {
		t.Fatalf("expected 'ww rm 2' hint in summary, got %q", got)
	}
}

func TestFormatSummarySummaryOmitsSafeToRemoveWhenNone(t *testing.T) {
	items := []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
		{Index: 2, BranchLabel: "feat-a", Path: "/wt/feat-a", Ahead: 5},
	}

	got := FormatSummary(items)

	if !strings.Contains(got, "2 worktrees") {
		t.Fatalf("expected '2 worktrees' in summary, got %q", got)
	}
	if strings.Contains(got, "safe to remove") {
		t.Fatalf("did not expect 'safe to remove', got %q", got)
	}
}

func TestFormatSummarySingularWorktree(t *testing.T) {
	items := []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
	}

	got := FormatSummary(items)

	if !strings.Contains(got, "1 worktree") {
		t.Fatalf("expected '1 worktree' (singular), got %q", got)
	}
	// Check it's not "worktrees" (plural)
	if strings.Contains(got, "1 worktrees") {
		t.Fatalf("expected singular 'worktree', got %q", got)
	}
}

func TestFormatSummarySummaryRecommendsCleanupForMultipleSafeWorktrees(t *testing.T) {
	items := []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
		{Index: 2, BranchLabel: "fix/typo", Path: "/wt/fix-typo", IsMerged: true},
		{Index: 3, BranchLabel: "fix/other", Path: "/wt/fix-other", IsMerged: true},
	}

	got := FormatSummary(items)

	if !strings.Contains(got, "2 safe to remove") {
		t.Fatalf("expected '2 safe to remove' in summary, got %q", got)
	}
	if !strings.Contains(got, "ww rm --cleanup)") {
		t.Fatalf("expected cleanup hint, got %q", got)
	}
	if strings.Contains(got, "ww rm 2)") || strings.Contains(got, "ww rm 2 3") {
		t.Fatalf("should not recommend one-by-one removal when multiple are safe, got %q", got)
	}
}

func TestFormatSummaryMergedWithDirtyNotSafeToRemove(t *testing.T) {
	items := []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
		{Index: 2, BranchLabel: "fix/typo", Path: "/wt/fix-typo", IsMerged: true, IsDirty: true, Unstaged: 2},
	}

	got := FormatSummary(items)

	if strings.Contains(got, "safe to remove") {
		t.Fatalf("merged+dirty should not be safe to remove, got %q", got)
	}
}

func TestReadSelectionRetriesAfterInvalidInput(t *testing.T) {
	var stderr bytes.Buffer

	index, err := ReadSelection(strings.NewReader("abc\n2\n"), &stderr, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if index != 2 {
		t.Fatalf("expected selection 2, got %d", index)
	}
	if !strings.Contains(stderr.String(), "invalid worktree selection") {
		t.Fatalf("expected invalid selection message, got %q", stderr.String())
	}
}
