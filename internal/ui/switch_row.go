package ui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"ww/internal/worktree"
)

// The switcher answers "where do I go next?", so each row says in words what
// needs attention instead of raw counters. `ww list` keeps the detailed symbols.

// SwitchStatus returns one plain-language status for a worktree row.
func SwitchStatus(item worktree.Worktree) string {
	files := item.Staged + item.Unstaged + item.Untracked
	uncommitted := ""
	switch {
	case files > 0:
		uncommitted = plural(files, "file") + " uncommitted"
	case item.IsDirty:
		uncommitted = "uncommitted changes"
	}

	work := ""
	switch {
	case item.IsMerged:
		work = "merged"
	case item.Ahead > 0:
		work = plural(item.Ahead, "commit") + " not merged"
	case item.StatusLabel != "":
		work = item.StatusLabel
	}

	switch {
	case uncommitted != "" && work != "":
		return Yellow(work + " · " + uncommitted)
	case uncommitted != "":
		return Yellow(uncommitted)
	case item.IsMerged:
		return Dim("merged, nothing left")
	case work != "":
		return work
	default:
		return Dim("no new commits")
	}
}

// isFinished reports a worktree whose work is merged and has nothing left on disk.
func isFinished(item worktree.Worktree) bool {
	return item.IsMerged && !item.IsCurrent && !item.IsDirty &&
		item.Staged+item.Unstaged+item.Untracked == 0
}

// switchCandidates hides finished worktrees from the picker, keeping index order.
// They stay reachable by index or name; nothing is hidden if that would leave no choices.
func switchCandidates(items []worktree.Worktree) ([]worktree.Worktree, int) {
	shown := make([]worktree.Worktree, 0, len(items))
	for _, item := range items {
		if !isFinished(item) {
			shown = append(shown, item)
		}
	}
	if len(shown) == 0 {
		return items, 0
	}
	return shown, len(items) - len(shown)
}

func hiddenFinishedNote(hidden int) string {
	if hidden == 0 {
		return ""
	}
	noun := "worktrees"
	if hidden == 1 {
		noun = "worktree"
	}
	return fmt.Sprintf("%d finished %s hidden (merged, nothing uncommitted) · ww rm --cleanup", hidden, noun)
}

type switchLayout struct {
	branch, status, age int
}

func switchLayoutFor(items []worktree.Worktree) switchLayout {
	now := time.Now()
	var l switchLayout
	for _, item := range items {
		l.branch = max(l.branch, len(item.BranchLabel))
		l.status = max(l.status, len(StripAnsi(SwitchStatus(item))))
		l.age = max(l.age, len(relativeAge(item.LastUsedAt, now)))
	}
	return l
}

// formatSwitchRow renders "★ 3  branch  status  last used  ~/path".
func formatSwitchRow(item worktree.Worktree, l switchLayout, now time.Time, home string) string {
	marker := " "
	if item.IsCurrent {
		marker = Bold("★")
	}
	return fmt.Sprintf("%s %-2d  %s  %s  %s  %s",
		marker,
		item.Index,
		PadRight(item.BranchLabel, l.branch),
		PadRight(SwitchStatus(item), l.status),
		PadRight(Dim(relativeAge(item.LastUsedAt, now)), l.age),
		Dim(shortenHome(item.Path, home)),
	)
}

func renderSwitchRows(items []worktree.Worktree) []string {
	l := switchLayoutFor(items)
	now := time.Now()
	home, _ := os.UserHomeDir()
	rows := make([]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, formatSwitchRow(item, l, now, home))
	}
	return rows
}

// relativeAge turns a unix-nanosecond timestamp into "3d ago"; 0 means never used.
func relativeAge(nanos int64, now time.Time) string {
	if nanos == 0 {
		return ""
	}
	d := now.Sub(time.Unix(0, nanos))
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dw ago", int(d.Hours()/(24*7)))
	default:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/(24*30)))
	}
}

func shortenHome(path, home string) string {
	if home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
