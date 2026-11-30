package ui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"ww/internal/worktree"
)

const humanStatusWidth = len("[CURRENT] [MERGED]")
const humanIndexHeader = "INDEX"
const humanStatusHeader = "STATUS"
const humanBranchHeader = "BRANCH"
const humanPathHeader = "PATH"

func normalizedBranchWidth(branchWidth int) int {
	if branchWidth < len(humanBranchHeader) {
		return len(humanBranchHeader)
	}
	return branchWidth
}

// HumanBranchWidth returns the max branch label length across items.
func HumanBranchWidth(items []worktree.Worktree) int {
	width := 0
	for _, item := range items {
		if len(item.BranchLabel) > width {
			width = len(item.BranchLabel)
		}
	}
	return width
}

// isSafeToRemove returns true if the worktree can be safely removed.
func isSafeToRemove(item worktree.Worktree) bool {
	return item.IsMerged && !item.IsCurrent && !item.IsDirty
}

// FormatSummary builds the summary line shown below the menu.
func FormatSummary(items []worktree.Worktree) string {
	n := len(items)
	var noun string
	if n == 1 {
		noun = "worktree"
	} else {
		noun = "worktrees"
	}

	// Collect safe-to-remove indices
	safeIndices := make([]string, 0)
	for _, item := range items {
		if isSafeToRemove(item) {
			safeIndices = append(safeIndices, strconv.Itoa(item.Index))
		}
	}

	base := fmt.Sprintf("%d %s", n, noun)
	if len(safeIndices) == 0 {
		return base
	}

	k := len(safeIndices)
	hint := fmt.Sprintf("ww rm %s", safeIndices[0])
	if k > 1 {
		hint = "ww rm --cleanup"
	}
	return fmt.Sprintf("%s · %d safe to remove (%s)", base, k, hint)
}

// ReadSelection reads a number in [1,max] from in, retrying on invalid input.
func ReadSelection(in io.Reader, errOut io.Writer, max int) (int, error) {
	reader := bufio.NewReader(in)

	for {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if errors.Is(err, io.EOF) {
				return 0, io.EOF
			}
			fmt.Fprintln(errOut, "empty selection")
			continue
		}

		index, convErr := strconv.Atoi(trimmed)
		if convErr != nil || index <= 0 || index > max {
			fmt.Fprintf(errOut, "invalid worktree selection: %q\n", trimmed)
			if errors.Is(err, io.EOF) {
				return 0, io.EOF
			}
			continue
		}

		return index, nil
	}
}
