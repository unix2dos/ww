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

	baseBranch := strings.TrimPrefix(item.BaseLabel, "origin/")
	isBase := item.BaseLabel != "" && item.BranchLabel == baseBranch
	merged := "merged"
	if item.BaseLabel != "" {
		merged = "merged into " + item.BaseLabel
	}

	work := ""
	warn := false // the work itself is at risk, not just unfinished
	switch {
	case isBase && item.Ahead > 0:
		work = plural(item.Ahead, "commit") + " not pushed"
	case isBase:
	case item.IsMerged:
		work = merged
	case item.IsDetached && item.LocalOnlyKnown && item.LocalOnly > 0:
		work = "no branch · " + plural(item.LocalOnly, "commit") + " only here"
		warn = true
	case item.IsDetached && item.StatusLabel != "":
		work = item.StatusLabel
	case item.IsDetached:
		work = "no branch"
	case item.LocalOnlyKnown && item.LocalOnly > 0:
		work = "not merged · " + plural(item.LocalOnly, "commit") + " not pushed"
	case item.LocalOnlyKnown && item.Ahead > 0:
		// Count against the base would mislead when work integrates through another branch.
		work = "not merged · all pushed"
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
	case warn:
		return Yellow(work)
	case item.IsMerged && !isBase:
		return Dim(work + ", nothing left")
	case work != "":
		return work
	case isBase:
		return Dim("base branch")
	default:
		return Dim("no new commits")
	}
}

// isFinished reports a worktree whose work is merged and has nothing left on disk.
func isFinished(item worktree.Worktree) bool {
	isBase := item.BaseLabel != "" && item.BranchLabel == strings.TrimPrefix(item.BaseLabel, "origin/")
	return item.IsMerged && !isBase && !item.IsCurrent && !item.IsDirty &&
		item.Staged+item.Unstaged+item.Untracked == 0
}

// activeAt is the latest sign of work: a ww visit or the last commit.
func activeAt(item worktree.Worktree) int64 {
	return max(item.LastUsedAt, item.LastCommitAt)
}

// switchCandidates hides finished worktrees from the picker, keeping index order, and returns
// the hidden indices. They stay reachable by index or name; nothing is hidden if that would
// leave no choices.
func switchCandidates(items []worktree.Worktree) ([]worktree.Worktree, []int) {
	shown := make([]worktree.Worktree, 0, len(items))
	var hidden []int
	for _, item := range items {
		if isFinished(item) {
			hidden = append(hidden, item.Index)
		} else {
			shown = append(shown, item)
		}
	}
	if len(shown) == 0 {
		return items, nil
	}
	return shown, hidden
}

const maxNamedHidden = 5

// hiddenFinishedNote names the hidden indices so gaps in the numbering make sense.
func hiddenFinishedNote(hidden []int) string {
	if len(hidden) == 0 {
		return ""
	}
	names := make([]string, 0, maxNamedHidden+1)
	for i, index := range hidden {
		if i == maxNamedHidden {
			names = append(names, "…")
			break
		}
		names = append(names, fmt.Sprintf("#%d", index))
	}
	noun := "worktrees"
	if len(hidden) == 1 {
		noun = "worktree"
	}
	return fmt.Sprintf("%d finished %s hidden (%s: merged, nothing uncommitted) · ww rm", len(hidden), noun, strings.Join(names, ", "))
}

type switchLayout struct {
	dir, status, age int
}

const (
	switchDirHeader    = "DIRECTORY"
	switchStatusHeader = "STATUS"
	switchAgeHeader    = "ACTIVE"
	switchBranchHeader = "BRANCH"
)

func switchLayoutFor(items []worktree.Worktree, now time.Time, home string) switchLayout {
	l := switchLayout{dir: len(switchDirHeader), status: len(switchStatusHeader), age: len(switchAgeHeader)}
	for _, item := range items {
		l.dir = max(l.dir, len(shortenHome(item.Path, home)))
		l.status = max(l.status, len(StripAnsi(SwitchStatus(item))))
		l.age = max(l.age, len(RelativeAge(activeAt(item), now)))
	}
	return l
}

// formatSwitchRow renders "★ 3  ~/dir  status  last used  branch".
func formatSwitchRow(item worktree.Worktree, l switchLayout, now time.Time, home string) string {
	marker := " "
	if item.IsCurrent {
		marker = Bold("★")
	}
	return fmt.Sprintf("%s %-2d  %s  %s  %s  %s",
		marker,
		item.Index,
		PadRight(shortenHome(item.Path, home), l.dir),
		PadRight(SwitchStatus(item), l.status),
		PadRight(Dim(RelativeAge(activeAt(item), now)), l.age),
		item.BranchLabel,
	)
}

// switchHeader titles the columns of formatSwitchRow with the same padding.
func switchHeader(l switchLayout) string {
	return Dim(fmt.Sprintf("  %-2s  %-*s  %-*s  %-*s  %s",
		"#",
		l.dir, switchDirHeader,
		l.status, switchStatusHeader,
		l.age, switchAgeHeader,
		switchBranchHeader,
	))
}

// renderSwitchRows returns the column header and one row per item.
func renderSwitchRows(items []worktree.Worktree) (string, []string) {
	now := time.Now()
	home, _ := os.UserHomeDir()
	l := switchLayoutFor(items, now, home)
	rows := make([]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, formatSwitchRow(item, l, now, home))
	}
	return switchHeader(l), rows
}

// RelativeAge turns a unix-nanosecond timestamp into "3d ago"; 0 means never used.
func RelativeAge(nanos int64, now time.Time) string {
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
