package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ww/internal/worktree"
)

func TestSwitchStatusSaysWhatNeedsAttention(t *testing.T) {
	cases := []struct {
		name string
		item worktree.Worktree
		want string
	}{
		{"unmerged commits", worktree.Worktree{Ahead: 3, Behind: 223}, "3 commits not merged"},
		{"one unmerged commit", worktree.Worktree{Ahead: 1}, "1 commit not merged"},
		{"merged but files left", worktree.Worktree{IsMerged: true, Staged: 1, Unstaged: 2, Untracked: 3}, "merged · 6 files uncommitted"},
		{"merged with one new file", worktree.Worktree{IsMerged: true, Untracked: 1}, "merged · 1 file uncommitted"},
		{"unmerged and dirty", worktree.Worktree{Ahead: 2, Unstaged: 1}, "2 commits not merged · 1 file uncommitted"},
		{"only uncommitted files", worktree.Worktree{Untracked: 65, Unstaged: 4, Staged: 1}, "70 files uncommitted"},
		{"dirty without counts", worktree.Worktree{IsDirty: true}, "uncommitted changes"},
		{"merged and clean", worktree.Worktree{IsMerged: true}, "merged, nothing left"},
		{"fresh branch", worktree.Worktree{}, "no new commits"},
		{"detached label", worktree.Worktree{StatusLabel: "[IDLE]"}, "[IDLE]"},
		{"merged names the base", worktree.Worktree{IsMerged: true, Untracked: 2, BaseLabel: "origin/main"}, "merged into origin/main · 2 files uncommitted"},
		{"merged clean names the base", worktree.Worktree{IsMerged: true, BaseLabel: "origin/main"}, "merged into origin/main, nothing left"},
		{"base branch ahead is unpushed", worktree.Worktree{BranchLabel: "main", Ahead: 1, BaseLabel: "origin/main"}, "1 commit not pushed"},
		{"base branch in sync", worktree.Worktree{BranchLabel: "main", IsMerged: true, BaseLabel: "origin/main"}, "base branch"},
		{"unmerged but all pushed", worktree.Worktree{BranchLabel: "dev", Ahead: 635, LocalOnlyKnown: true, BaseLabel: "origin/main"}, "not merged · all pushed"},
		{"unmerged with unpushed", worktree.Worktree{Ahead: 3, LocalOnly: 1, LocalOnlyKnown: true}, "not merged · 1 commit not pushed"},
		{"unmerged dirty", worktree.Worktree{Ahead: 3, LocalOnlyKnown: true, Untracked: 1}, "not merged · all pushed · 1 file uncommitted"},
		{"detached with own commits", worktree.Worktree{IsDetached: true, BranchLabel: "unbranched", LocalOnly: 2, LocalOnlyKnown: true}, "no branch · 2 commits only here"},
		{"detached with nothing unique", worktree.Worktree{IsDetached: true, BranchLabel: "unbranched", LocalOnlyKnown: true}, "no branch"},
		{"idle temporary keeps its label", worktree.Worktree{IsDetached: true, StatusLabel: "[IDLE]", LocalOnlyKnown: true}, "[IDLE]"},
	}
	for _, tc := range cases {
		if got := StripAnsi(SwitchStatus(tc.item)); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSwitchCandidatesHidesFinishedWorktrees(t *testing.T) {
	items := []worktree.Worktree{
		{Index: 1, BranchLabel: "main", IsCurrent: true, IsMerged: true},
		{Index: 2, BranchLabel: "done", IsMerged: true},
		{Index: 3, BranchLabel: "done-but-dirty", IsMerged: true, Untracked: 1},
		{Index: 4, BranchLabel: "open", Ahead: 1},
	}

	shown, hidden := switchCandidates(items)

	if len(hidden) != 1 || hidden[0] != 2 {
		t.Fatalf("expected worktree #2 hidden, got %v", hidden)
	}
	var labels []string
	for _, item := range shown {
		labels = append(labels, item.BranchLabel)
	}
	if strings.Join(labels, ",") != "main,done-but-dirty,open" {
		t.Fatalf("expected current, dirty and open worktrees kept in index order, got %v", labels)
	}
}

func TestSwitchCandidatesKeepsEverythingWhenAllAreFinished(t *testing.T) {
	items := []worktree.Worktree{{Index: 1, BranchLabel: "done", IsMerged: true}}

	shown, hidden := switchCandidates(items)

	if len(shown) != 1 || len(hidden) != 0 {
		t.Fatalf("expected nothing hidden when it would leave no choices, got shown=%v hidden=%v", shown, hidden)
	}
}

func TestFormatSwitchRowPutsDirectoryFirstAndBranchLast(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	item := worktree.Worktree{
		Index:       3,
		BranchLabel: "feat/a",
		Path:        "/home/me/.codex/worktrees/runway-a",
		Ahead:       3,
		Behind:      223,
		LastUsedAt:  now.Add(-2 * 24 * time.Hour).UnixNano(),
	}

	got := StripAnsi(formatSwitchRow(item, switchLayoutFor([]worktree.Worktree{item}, now, "/home/me"), now, "/home/me"))

	order := []string{"3", "~/.codex/worktrees/runway-a", "3 commits not merged", "2d ago", "feat/a"}
	pos := -1
	for _, want := range order {
		i := strings.Index(got, want)
		if i <= pos {
			t.Fatalf("expected %q after previous column in %q", want, got)
		}
		pos = i
	}
	for _, noise := range []string{"↑", "↓", "[MERGED]", "?"} {
		if strings.Contains(got, noise) {
			t.Fatalf("expected no %q symbol in default row, got %q", noise, got)
		}
	}
}

func TestSwitchHeaderAlignsWithRows(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	item := worktree.Worktree{Index: 12, BranchLabel: "feat/a", Path: "/home/me/wt/a", Ahead: 1, LastUsedAt: now.UnixNano()}
	l := switchLayoutFor([]worktree.Worktree{item}, now, "/home/me")

	header := StripAnsi(switchHeader(l))
	row := StripAnsi(formatSwitchRow(item, l, now, "/home/me"))

	for _, pair := range [][2]string{{"DIRECTORY", "~/wt/a"}, {"STATUS", "1 commit not merged"}, {"ACTIVE", "just now"}, {"BRANCH", "feat/a"}} {
		if strings.Index(header, pair[0]) != strings.Index(row, pair[1]) {
			t.Fatalf("expected %s column to line up with %q:\n%s\n%s", pair[0], pair[1], header, row)
		}
	}
}

func TestSwitchCandidatesNeverHidesBaseBranch(t *testing.T) {
	items := []worktree.Worktree{
		{Index: 1, BranchLabel: "feat", IsCurrent: true, Ahead: 1, BaseLabel: "origin/main"},
		{Index: 2, BranchLabel: "main", IsMerged: true, BaseLabel: "origin/main"},
	}

	if _, hidden := switchCandidates(items); len(hidden) != 0 {
		t.Fatalf("expected base branch worktree to stay visible, hidden=%v", hidden)
	}
}

func TestActiveUsesLaterOfVisitAndCommit(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	item := worktree.Worktree{
		LastUsedAt:   now.Add(-10 * 24 * time.Hour).UnixNano(),
		LastCommitAt: now.Add(-3 * time.Hour).UnixNano(),
	}
	if got := RelativeAge(activeAt(item), now); got != "3h ago" {
		t.Fatalf("expected latest activity from commit time, got %q", got)
	}
}

func TestHiddenFinishedNoteNamesTheHiddenIndices(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"3":             "1 finished worktree hidden (#3: merged, nothing uncommitted) · ww rm",
		"3 7":           "2 finished worktrees hidden (#3, #7: merged, nothing uncommitted) · ww rm",
		"1 2 3 4 5 6 7": "7 finished worktrees hidden (#1, #2, #3, #4, #5, …: merged, nothing uncommitted) · ww rm",
	}
	for in, want := range cases {
		var indices []int
		for _, f := range strings.Fields(in) {
			n := 0
			fmt.Sscan(f, &n)
			indices = append(indices, n)
		}
		if got := hiddenFinishedNote(indices); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestRelativeAge(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	cases := map[time.Duration]string{
		30 * time.Second:     "just now",
		5 * time.Minute:      "5m ago",
		3 * time.Hour:        "3h ago",
		2 * 24 * time.Hour:   "2d ago",
		15 * 24 * time.Hour:  "2w ago",
		100 * 24 * time.Hour: "3mo ago",
	}
	for ago, want := range cases {
		if got := RelativeAge(now.Add(-ago).UnixNano(), now); got != want {
			t.Errorf("%v: got %q, want %q", ago, got, want)
		}
	}
	if got := RelativeAge(0, now); got != "" {
		t.Errorf("never used: got %q, want empty", got)
	}
}
