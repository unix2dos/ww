package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ww/internal/worktree"
)

func TestFormatFzfCandidatesPrefixesIndexAndMarksCurrent(t *testing.T) {
	_, candidates := formatFzfCandidates([]worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
		{Index: 4, BranchLabel: "feat-a", Path: "/repo/.worktrees/feat-a", Ahead: 2},
	})
	got := StripAnsi(string(candidates))

	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two candidates, got %q", got)
	}
	if !strings.HasPrefix(lines[0], "1\t★ 1 ") {
		t.Fatalf("expected index field then ★ for current row, got %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "4\t  4 ") || !strings.Contains(lines[1], "2 commits not merged") || !strings.Contains(lines[1], "/repo/.worktrees/feat-a") {
		t.Fatalf("expected plain status and path on second row, got %q", lines[1])
	}
}

func TestSelectWorktreeWithFzfHidesFinishedWorktreesAndSaysSo(t *testing.T) {
	runner := &fakeFzfRunner{lookPath: "/usr/bin/fzf", stdout: []byte("1\tmain\n")}

	_, err := SelectWorktreeWithFzf(context.Background(), []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
		{Index: 2, BranchLabel: "done", Path: "/repo/.worktrees/done", IsMerged: true},
	}, runner)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(runner.gotStdin, "done") {
		t.Fatalf("expected finished worktree hidden from fzf, got %q", runner.gotStdin)
	}
	if !strings.Contains(strings.Join(runner.gotArgs, " "), "1 finished worktree hidden (merged, nothing uncommitted) · ww rm --cleanup") {
		t.Fatalf("expected header explaining hidden worktree, args=%q", runner.gotArgs)
	}
}

func TestSelectWorktreeWithFzfReturnsSelectedWorktree(t *testing.T) {
	runner := &fakeFzfRunner{
		lookPath: "/usr/bin/fzf",
		stdout:   []byte("2\t  \tfeat-a\t\t\t/repo/.worktrees/feat-a\n"),
	}

	got, err := SelectWorktreeWithFzf(context.Background(), []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
		{Index: 2, BranchLabel: "feat-a", Path: "/repo/.worktrees/feat-a", IsDirty: true},
	}, runner)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Path != "/repo/.worktrees/feat-a" {
		t.Fatalf("expected selected worktree, got %#v", got)
	}
	if !strings.Contains(strings.Join(runner.gotArgs, " "), "--with-nth=2..") {
		t.Fatalf("expected fzf to hide the index field it returns, args=%q", runner.gotArgs)
	}
	if !strings.Contains(strings.Join(runner.gotArgs, " "), "--layout=reverse") {
		t.Fatalf("expected header above rows, args=%q", runner.gotArgs)
	}
	if !strings.Contains(strings.Join(runner.gotArgs, "\n"), "DIRECTORY") {
		t.Fatalf("expected column header, args=%q", runner.gotArgs)
	}
	if !strings.Contains(strings.Join(runner.gotArgs, " "), "--pointer=*") {
		t.Fatalf("expected fzf pointer marker to follow active selection, args=%q", runner.gotArgs)
	}
	if !strings.Contains(strings.Join(runner.gotArgs, " "), "--bind=load:pos(1)") {
		t.Fatalf("expected fzf to focus current worktree by default, args=%q", runner.gotArgs)
	}
}

func TestSelectWorktreeWithFzfFocusesCurrentWorktreeByDefault(t *testing.T) {
	runner := &fakeFzfRunner{
		lookPath: "/usr/bin/fzf",
		stdout:   []byte("2\t[CURRENT]          \tmain\t/repo\n"),
	}

	_, err := SelectWorktreeWithFzf(context.Background(), []worktree.Worktree{
		{Index: 1, BranchLabel: "alpha", Path: "/repo/.worktrees/alpha"},
		{Index: 2, BranchLabel: "main", Path: "/repo", IsCurrent: true, IsDirty: true},
	}, runner)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(strings.Join(runner.gotArgs, " "), "--bind=load:pos(2)") {
		t.Fatalf("expected fzf to position cursor on current worktree, args=%q", runner.gotArgs)
	}
}

func TestSelectWorktreeWithFzfReturnsErrFzfNotInstalled(t *testing.T) {
	_, err := SelectWorktreeWithFzf(context.Background(), nil, &fakeFzfRunner{
		lookPathErr: errors.New("missing"),
	})
	if !errors.Is(err, ErrFzfNotInstalled) {
		t.Fatalf("expected ErrFzfNotInstalled, got %v", err)
	}
}

func TestSelectWorktreeWithFzfReturnsErrSelectionCanceled(t *testing.T) {
	_, err := SelectWorktreeWithFzf(context.Background(), []worktree.Worktree{
		{Index: 1, BranchLabel: "main", Path: "/repo", IsCurrent: true},
	}, &fakeFzfRunner{
		lookPath: "/usr/bin/fzf",
		err:      exitError{code: 130},
	})
	if !errors.Is(err, ErrSelectionCanceled) {
		t.Fatalf("expected ErrSelectionCanceled, got %v", err)
	}
}

type fakeFzfRunner struct {
	lookPath    string
	lookPathErr error
	stdout      []byte
	stderr      []byte
	err         error
	gotArgs     []string
	gotStdin    string
}

func (f fakeFzfRunner) LookPath(string) (string, error) {
	return f.lookPath, f.lookPathErr
}

func (f *fakeFzfRunner) Run(_ context.Context, _ string, stdin []byte, args ...string) ([]byte, []byte, error) {
	f.gotArgs = append([]string(nil), args...)
	f.gotStdin = string(stdin)
	return append([]byte(nil), f.stdout...), append([]byte(nil), f.stderr...), f.err
}

type exitError struct {
	code int
}

func (e exitError) Error() string {
	return "exit status"
}

func (e exitError) ExitCode() int {
	return e.code
}
