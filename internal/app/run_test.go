package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"ww/internal/git"
	"ww/internal/state"
	"ww/internal/tasknote"
	"ww/internal/ui"
	"ww/internal/worktree"
)

func TestRunHelperHelpPrintsUsageAndExitsZero(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"--help"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("ww-helper")) {
		t.Fatalf("expected help to mention ww-helper, got %q", got)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("switch-path")) {
		t.Fatalf("expected help to mention switch-path, got %q", got)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("new-path")) {
		t.Fatalf("expected help to mention new-path, got %q", got)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("init")) {
		t.Fatalf("expected help to mention init, got %q", got)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("rm")) {
		t.Fatalf("expected help to mention rm, got %q", got)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("|help|--help")) {
		t.Fatalf("expected help to mention help subcommand, got %q", got)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("create")) {
		t.Fatalf("expected help to describe creation behavior, got %q", got)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("fzf when available")) {
		t.Fatalf("expected help to mention auto fzf routing, got %q", got)
	}
	if got := stdout.String(); !strings.Contains(got, "[IDLE] temporary = clean detached worktree with no commits beyond the status base") {
		t.Fatalf("expected help to explain idle temporary worktrees, got %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunInitPrintsEmbeddedShellFunction(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	helperPath := filepath.Join(t.TempDir(), "bin", "ww-helper")

	restoreExecutablePath := executablePath
	restoreEvalSymlinks := evalSymlinks
	executablePath = func() (string, error) { return helperPath, nil }
	evalSymlinks = func(path string) (string, error) { return path, nil }
	defer func() {
		executablePath = restoreExecutablePath
		evalSymlinks = restoreEvalSymlinks
	}()

	code := Run(context.Background(), []string{"init", "zsh"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", code, stderr.String())
	}
	got := stdout.String()
	if !strings.Contains(got, "WW_HELPER_BIN='"+helperPath+"'") {
		t.Fatalf("expected helper path in init output, got %q", got)
	}
	if !strings.Contains(got, "__ww_main() {") || !strings.Contains(got, "\nww() {") {
		t.Fatalf("expected embedded ww shell function in init output, got %q", got)
	}
	if strings.Contains(got, "source ") {
		t.Fatalf("expected init to stop sourcing ww.sh from disk, got %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunInitRejectsUnsupportedShell(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"init", "fish"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !strings.Contains(stderr.String(), `unsupported shell: "fish"`) {
		t.Fatalf("expected unsupported-shell message, got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunHelpSubcommandPrintsUsageAndExitsZero(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"help"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if got := stdout.String(); !bytes.Contains([]byte(got), []byte("Usage: ww-helper")) {
		t.Fatalf("expected help usage on stdout, got %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunSwitchPathPrintsSelectedPath(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, CreatedAt: 10},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", CreatedAt: 30},
		},
		state: map[string]map[string]int64{
			"/repo/.git": {
				"/repo/.worktrees/alpha": 10,
				"/repo/.worktrees/beta":  20,
			},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "2"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected selected path on stdout, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	if deps.touched.repoKey != "/repo/.git" || deps.touched.path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected state touch after successful switch, got %#v", deps.touched)
	}
}

func TestRunSwitchPathMatchesNameAndPrintsSelectedPath(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta"},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected selected path on stdout, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	if deps.touched.repoKey != "/repo/.git" || deps.touched.path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected state touch after successful named switch, got %#v", deps.touched)
	}
}

func TestRunSwitchPathStaysQuietAboutSkippedWorktrees(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		skipped: git.SkippedWorktrees{Stale: 1, Broken: []string{"/elsewhere/broken"}},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("expected quiet switch, got code=%d stderr=%q", code, stderr.String())
	}
}

func TestRunListPointsSkippedWorktreesAtFixes(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		skipped: git.SkippedWorktrees{Stale: 2, Broken: []string{"/elsewhere/broken"}},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
		},
	}

	Run(context.Background(), []string{"list"}, bytes.NewReader(nil), stdout, stderr, deps)

	got := stderr.String()
	for _, want := range []string{
		"warning: 2 worktree records point to deleted directories; run 'ww rm' to clear them",
		"warning: skipped /elsewhere/broken: its .git link is broken; run 'git -C /repo worktree repair /elsewhere/broken'",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in stderr, got %q", want, got)
		}
	}
}

func TestRunSwitchPathRejectsAmbiguousName(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
			{Path: "/repo/.worktrees/alpine", BranchLabel: "alpine"},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "alp"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("ambiguous worktree match")) {
		t.Fatalf("expected ambiguous-match message, got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunSwitchPathRejectsUnknownName(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "gamma"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte(`no worktree matches "gamma"`)) {
		t.Fatalf("expected no-match message, got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunListPrintsMenuWithoutPrompt(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		touched: &touchRecord{},
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, CreatedAt: 10},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", CreatedAt: 30},
		},
		state: map[string]map[string]int64{
			"/repo/.git": {
				"/repo/.worktrees/alpha": 10,
				"/repo/.worktrees/beta":  20,
			},
		},
	}

	code := Run(context.Background(), []string{"list"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() == "" {
		t.Fatal("expected list output on stdout")
	}
	if !strings.Contains(stdout.String(), "│ INDEX │ STATUS") || !strings.Contains(stdout.String(), "│ PATH") {
		t.Fatalf("expected list header in output, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "┌") || !strings.Contains(stdout.String(), "┼") || !strings.Contains(stdout.String(), "┘") {
		t.Fatalf("expected list divider in output, got %q", stdout.String())
	}
	if strings.Index(stdout.String(), "│ 1     │ [CURRENT]          │ main") > strings.Index(stdout.String(), ".worktrees/alpha") {
		t.Fatalf("expected main before alpha in creation ordering, got %q", stdout.String())
	}
	if strings.Index(stdout.String(), ".worktrees/alpha") > strings.Index(stdout.String(), ".worktrees/beta") {
		t.Fatalf("expected alpha before beta in creation ordering, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "│ 1     │ [CURRENT]          │ main") || !strings.Contains(stdout.String(), "│ .") {
		t.Fatalf("expected CURRENT status in list output, got %q", stdout.String())
	}
	if bytes.Contains(stdout.Bytes(), []byte("Select a worktree")) {
		t.Fatalf("expected no prompt in list output, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListHelpPrintsCommandHelp(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"list", "--help"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	got := stdout.String()
	for _, want := range []string{
		"Usage: ww list [--verbose] [--json]",
		"Shows worktrees without switching.",
		"[CURRENT]  current shell worktree",
		"[MERGED]   branch already merged into the status base",
		"[IDLE]     temporary detached worktree with no local work",
		"temporary  detached worktree with clean files and no commits beyond status base",
		"unbranched detached worktree with commits; review before removing",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected list help to contain %q, got %q", want, got)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListShowsDirtyStatuses(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		touched: &touchRecord{},
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, IsDirty: true, Staged: 2, Unstaged: 1, CreatedAt: 10},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", IsDirty: true, Untracked: 3, CreatedAt: 20},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", CreatedAt: 30},
		},
	}

	code := Run(context.Background(), []string{"list"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "│ INDEX │ STATUS") {
		t.Fatalf("expected list header in output, got %q", stdout.String())
	}
	// Dirty status is now shown via CHANGES column, not STATUS tags
	if !strings.Contains(stdout.String(), "│ 1     │ [CURRENT]          │ main") || !strings.Contains(stdout.String(), "│ .") {
		t.Fatalf("expected current status in list output, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "│ 2     │                    │ alpha") || !strings.Contains(stdout.String(), ".worktrees/alpha") {
		t.Fatalf("expected alpha row in list output, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListOutputsJSONWhenRequested(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, CreatedAt: 10_000_000},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", IsDirty: true, CreatedAt: 20_000_000},
		},
	}

	code := Run(context.Background(), []string{"list", "--json"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if !envelope.OK {
		t.Fatalf("expected ok envelope, got %#v", envelope)
	}
	if envelope.Command != "list" {
		t.Fatalf("expected command list, got %#v", envelope)
	}
	if envelope.Error != nil {
		t.Fatalf("expected no error, got %#v", envelope.Error)
	}

	var items []struct {
		Path      string `json:"path"`
		Branch    string `json:"branch"`
		Dirty     bool   `json:"dirty"`
		Active    bool   `json:"active"`
		CreatedAt int64  `json:"created_at"`
	}
	decodeEnvelopeData(t, envelope, &items)

	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %#v", items)
	}
	if items[0].Path != "/repo" || items[0].Branch != "main" || !items[0].Active || items[0].Dirty || items[0].CreatedAt != 10 {
		t.Fatalf("unexpected first item: %#v", items[0])
	}
	if items[1].Path != "/repo/.worktrees/alpha" || items[1].Branch != "alpha" || items[1].Active || !items[1].Dirty || items[1].CreatedAt != 20 {
		t.Fatalf("unexpected second item: %#v", items[1])
	}
}

func TestRunListOutputsJSONErrorWhenRequested(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"list", "--json"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{
		err: git.ErrNotGitRepository,
	})

	if code != 3 {
		t.Fatalf("expected exit code 3, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if envelope.OK {
		t.Fatalf("expected error envelope, got %#v", envelope)
	}
	if envelope.Command != "list" {
		t.Fatalf("expected command list, got %#v", envelope)
	}
	if envelope.Error == nil {
		t.Fatalf("expected error details, got %#v", envelope)
	}
	if envelope.Error.Code != "git.repo_missing" {
		t.Fatalf("unexpected error payload: %#v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "not a git repository") {
		t.Fatalf("expected non-repo message, got %#v", envelope.Error)
	}
}

func TestRunNewPathPrintsSelectedPath(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		createPath: "/repo/.worktrees/alpha",
		repoKey:    "/repo/.git",
		touched:    &touchRecord{},
	}

	code := Run(context.Background(), []string{"new-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected selected path on stdout, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	if deps.touched.repoKey != "/repo/.git" || deps.touched.path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected state touch after successful create, got %#v", deps.touched)
	}
}

func TestRunNewPathUsesCanonicalRepoKeyForStateTouch(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:    "/repo/.git",
		createPath: "/repo/.worktrees/current/.worktrees/alpha",
		touched:    &touchRecord{},
	}

	code := Run(context.Background(), []string{"new-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if deps.touched.repoKey != "/repo/.git" {
		t.Fatalf("expected canonical repo key /repo/.git, got %#v", deps.touched)
	}
	if deps.touched.path != "/repo/.worktrees/current/.worktrees/alpha" {
		t.Fatalf("expected created path to be touched, got %#v", deps.touched)
	}
}

func TestRunNewPathUsesCanonicalRepoKeyWhenCreatedPathUsesAlias(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:    "/real/repo/.git",
		createPath: "/alias/repo/.worktrees/alpha",
		touched:    &touchRecord{},
	}

	code := Run(context.Background(), []string{"new-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if deps.touched.repoKey != "/real/repo/.git" {
		t.Fatalf("expected canonical repo key /real/repo/.git, got %#v", deps.touched)
	}
	if deps.touched.path != "/alias/repo/.worktrees/alpha" {
		t.Fatalf("expected created path to be touched, got %#v", deps.touched)
	}
}

func TestRunNewPathOutputsJSONWhenRequested(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		createPath: "/repo/.worktrees/alpha",
		repoKey:    "/repo/.git",
		touched:    &touchRecord{},
	}

	code := Run(context.Background(), []string{"new-path", "--json", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if !envelope.OK {
		t.Fatalf("expected ok envelope, got %#v", envelope)
	}
	if envelope.Command != "new-path" {
		t.Fatalf("expected command new-path, got %#v", envelope)
	}
	if envelope.Error != nil {
		t.Fatalf("expected no error, got %#v", envelope.Error)
	}

	var data struct {
		WorktreePath string `json:"worktree_path"`
		Branch       string `json:"branch"`
	}
	decodeEnvelopeData(t, envelope, &data)

	if data.WorktreePath != "/repo/.worktrees/alpha" || data.Branch != "alpha" {
		t.Fatalf("unexpected data payload: %#v", data)
	}
	if deps.touched.repoKey != "/repo/.git" || deps.touched.path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected state touch after successful create, got %#v", deps.touched)
	}
}

func TestRunNewPathJSONIncludesMetadataInputs(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	recorded := &recordWorktreeCall{}
	notePath := filepath.Join(t.TempDir(), "git-private", "ww", "task-note.md")
	deps := fakeDeps{
		createPath:      "/repo/.worktrees/alpha",
		repoKey:         "/repo/.git",
		touched:         &touchRecord{},
		recorded:        recorded,
		worktreeGitPath: notePath,
	}

	code := Run(context.Background(), []string{"new-path", "--json", "--label", "agent:claude", "--ttl", "24h", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	if recorded.repoKey != "/repo/.git" || recorded.path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected metadata record call, got %#v", recorded)
	}
	if recorded.meta.Label != "agent:claude" || recorded.meta.TTL != "24h" || recorded.meta.CreatedAt == 0 {
		t.Fatalf("unexpected recorded metadata: %#v", recorded.meta)
	}
}

func TestRunNewPathLabelCreatesTaskNote(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	recorded := &recordWorktreeCall{}
	gitPath := &gitPathCall{}
	notePath := filepath.Join(t.TempDir(), "git-private", "ww", "task-note.md")
	deps := fakeDeps{
		createPath:          "/repo/.worktrees/alpha",
		repoKey:             "/repo/.git",
		touched:             &touchRecord{},
		recorded:            recorded,
		worktreeGitPath:     notePath,
		worktreeGitPathCall: gitPath,
	}

	code := Run(context.Background(), []string{"new-path", "--label", "task:fix-login", "-m", "Fix the login redirect loop", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	if gitPath.worktreePath != "/repo/.worktrees/alpha" || gitPath.rel != "ww/task-note.md" {
		t.Fatalf("expected worktree git path lookup, got %#v", gitPath)
	}
	if recorded.meta.Label != "task:fix-login" {
		t.Fatalf("expected recorded label, got %#v", recorded.meta)
	}

	note, err := tasknote.ReadFile(notePath)
	if err != nil {
		t.Fatalf("expected task note to be readable: %v", err)
	}
	if note.TaskLabel != "task:fix-login" {
		t.Fatalf("expected task label %q, got %q", "task:fix-login", note.TaskLabel)
	}
	if note.Branch != "alpha" {
		t.Fatalf("expected branch %q, got %q", "alpha", note.Branch)
	}
	if note.CreatedAt.IsZero() {
		t.Fatalf("expected created_at to be set, got %#v", note)
	}
	if note.Intent != "Fix the login redirect loop" {
		t.Fatalf("expected intent %q, got %q", "Fix the login redirect loop", note.Intent)
	}
	if !strings.Contains(note.Body, "Created by ww.") {
		t.Fatalf("expected scaffold body in note, got %q", note.Body)
	}
}

func TestRunNewPathLabelWithoutMessageHasNoIntent(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	gitPath := &gitPathCall{}
	notePath := filepath.Join(t.TempDir(), "git-private", "ww", "task-note.md")
	deps := fakeDeps{
		createPath:          "/repo/.worktrees/alpha",
		repoKey:             "/repo/.git",
		touched:             &touchRecord{},
		recorded:            &recordWorktreeCall{},
		worktreeGitPath:     notePath,
		worktreeGitPathCall: gitPath,
	}

	code := Run(context.Background(), []string{"new-path", "--label", "task:fix-login", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	note, err := tasknote.ReadFile(notePath)
	if err != nil {
		t.Fatalf("expected task note to be readable: %v", err)
	}
	if note.Intent != "" {
		t.Fatalf("expected empty intent without -m flag, got %q", note.Intent)
	}
}

func TestRunNewPathWithoutLabelDoesNotCreateTaskNote(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	gitPath := &gitPathCall{}
	notePath := filepath.Join(t.TempDir(), "git-private", "ww", "task-note.md")
	deps := fakeDeps{
		createPath:          "/repo/.worktrees/alpha",
		repoKey:             "/repo/.git",
		touched:             &touchRecord{},
		worktreeGitPath:     notePath,
		worktreeGitPathCall: gitPath,
	}

	code := Run(context.Background(), []string{"new-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if gitPath.worktreePath != "" || gitPath.rel != "" {
		t.Fatalf("expected no worktree git path lookup, got %#v", gitPath)
	}
	if _, err := os.Stat(notePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected task note to be absent, got err=%v", err)
	}
}

func TestRunNewPathRejectsInvalidTTL(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"new-path", "--json", "--ttl", "later", "alpha"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if envelope.OK {
		t.Fatalf("expected error envelope, got %#v", envelope)
	}
	if envelope.Error == nil || envelope.Error.Code != "input.invalid_duration" {
		t.Fatalf("unexpected error payload: %#v", envelope.Error)
	}
}

func TestRunNewPathRejectsEmptyLabel(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"new-path", "--json", "--label", "", "alpha"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if envelope.OK {
		t.Fatalf("expected error envelope, got %#v", envelope)
	}
	if envelope.Error == nil || envelope.Error.Code != "input.invalid_argument" {
		t.Fatalf("unexpected error payload: %#v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "label") {
		t.Fatalf("expected label validation message, got %#v", envelope.Error)
	}
}

func TestRunNewPathOutputsJSONErrorWhenMissingName(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"new-path", "--json"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if envelope.OK {
		t.Fatalf("expected error envelope, got %#v", envelope)
	}
	if envelope.Command != "new-path" {
		t.Fatalf("expected command new-path, got %#v", envelope)
	}
	if envelope.Error == nil || envelope.Error.Code != "input.invalid_argument" {
		t.Fatalf("unexpected error payload: %#v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "missing worktree name") {
		t.Fatalf("expected missing-name message, got %#v", envelope.Error)
	}
}

func TestRunListJSONIncludesMetadataFields(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20_000_000},
		},
		metadata: map[string]map[string]state.WorktreeMetadata{
			"/repo/.git": {
				"/repo/.worktrees/alpha": {
					LastUsedAt: 30_000_000,
					CreatedAt:  20_000_000,
					Label:      "agent:claude",
					TTL:        "24h",
				},
			},
		},
	}

	code := Run(context.Background(), []string{"list", "--json"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	var items []struct {
		Path       string `json:"path"`
		LastUsedAt int64  `json:"last_used_at"`
		Label      string `json:"label"`
		TTL        string `json:"ttl"`
	}
	decodeEnvelopeData(t, envelope, &items)

	if len(items) != 1 {
		t.Fatalf("expected one item, got %#v", items)
	}
	if items[0].Path != "/repo/.worktrees/alpha" || items[0].LastUsedAt != 30 || items[0].Label != "agent:claude" || items[0].TTL != "24h" {
		t.Fatalf("unexpected metadata payload: %#v", items[0])
	}
}

func TestRunListJSONIncludesStatusBaseRef(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:    "/repo/.git",
		statusBase: git.StatusBase{Ref: "origin/HEAD"},
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
	}

	code := Run(context.Background(), []string{"list", "--json"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	envelope := decodeEnvelope(t, stdout.String())
	if envelope.Protocol != "1.1" {
		t.Fatalf("expected protocol 1.1, got %q", envelope.Protocol)
	}
	var items []struct {
		Branch        string `json:"branch"`
		StatusBaseRef string `json:"status_base_ref"`
	}
	decodeEnvelopeData(t, envelope, &items)

	if len(items) != 1 {
		t.Fatalf("expected one item, got %#v", items)
	}
	if items[0].Branch != "alpha" || items[0].StatusBaseRef != "origin/HEAD" {
		t.Fatalf("unexpected status base payload: %#v", items[0])
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListVerboseShowsLabelAndTTL(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
		},
		metadata: map[string]map[string]state.WorktreeMetadata{
			"/repo/.git": {
				"/repo/.worktrees/alpha": {
					LastUsedAt: time.Unix(200, 0).UnixNano(),
					CreatedAt:  20,
					Label:      "agent:claude",
					TTL:        "24h",
				},
			},
		},
	}

	code := Run(context.Background(), []string{"list", "--verbose"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "agent:claude") || !strings.Contains(stdout.String(), "24h") {
		t.Fatalf("expected verbose output to include metadata, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListVerboseShowsStatusBaseRef(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:    "/repo/.git",
		statusBase: git.StatusBase{Ref: "origin/HEAD"},
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
	}

	code := Run(context.Background(), []string{"list", "--verbose"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "status_base_ref=origin/HEAD") {
		t.Fatalf("expected verbose output to include status base, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListUsesStatusBaseForDisplayAnnotation(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	annotatedBase := ""
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		statusBase:    git.StatusBase{Ref: "origin/HEAD"},
		annotatedBase: &annotatedBase,
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
	}

	code := Run(context.Background(), []string{"list"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if annotatedBase != "origin/HEAD" {
		t.Fatalf("expected display annotation to use origin/HEAD, got %q", annotatedBase)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListVerboseShowsIntent(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	notePath := filepath.Join(t.TempDir(), "git-private", "ww", "task-note.md")
	if err := tasknote.WriteFile(notePath, tasknote.Note{
		TaskLabel: "task:fix-login",
		Branch:    "alpha",
		CreatedAt: time.Date(2026, 3, 24, 12, 34, 56, 0, time.UTC),
		Intent:    "Fix the login redirect loop",
		Body:      "Created by ww.",
	}); err != nil {
		t.Fatalf("write note: %v", err)
	}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
		},
		metadata: map[string]map[string]state.WorktreeMetadata{
			"/repo/.git": {
				"/repo/.worktrees/alpha": {
					Label: "task:fix-login",
				},
			},
		},
		worktreeGitPath: notePath,
	}

	code := Run(context.Background(), []string{"list", "--verbose"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	out := stdout.String()
	if !strings.Contains(out, "intent=Fix the login") {
		t.Fatalf("expected intent in verbose output, got %q", out)
	}
}

func TestRunListKeepsDefaultOutputFocusedOnWorktrees(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", CreatedAt: 30},
		},
		metadata: map[string]map[string]state.WorktreeMetadata{
			"/repo/.git": {
				"/repo/.worktrees/alpha": {
					Label: "task:fix-login",
				},
			},
		},
	}

	code := Run(context.Background(), []string{"list"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "│ INDEX │ STATUS") {
		t.Fatalf("expected list header in output, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "│ 1     │                    │ alpha") ||
		!strings.Contains(stdout.String(), ".worktrees/alpha") ||
		!strings.Contains(stdout.String(), "│ 2     │                    │ beta") ||
		!strings.Contains(stdout.String(), ".worktrees/beta") {
		t.Fatalf("expected worktree rows in list output, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "task=") || strings.Contains(stdout.String(), "label=") {
		t.Fatalf("expected metadata hidden from default list output, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListShortensPathsByDefault(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, CreatedAt: 10},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
		},
	}

	code := Run(context.Background(), []string{"list"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	out := ui.StripAnsi(stdout.String())
	for _, want := range []string{"│ .", ".worktrees/alpha"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected shortened path %q in list output, got %q", want, out)
		}
	}
	for _, unexpected := range []string{"/repo/.worktrees/alpha", "/repo                                            │"} {
		if strings.Contains(out, unexpected) {
			t.Fatalf("expected default list to avoid full path %q, got %q", unexpected, out)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListVerboseKeepsAbsolutePaths(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, CreatedAt: 10},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
		},
	}

	code := Run(context.Background(), []string{"list", "--verbose"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	out := ui.StripAnsi(stdout.String())
	for _, want := range []string{"/repo", "/repo/.worktrees/alpha"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected verbose list to keep full path %q, got %q", want, out)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunListShowsDetachedActionableDetails(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
			{Path: "/repo/.worktrees/idle", BranchLabel: "(detached)", IsDetached: true},
			{Path: "/repo/.worktrees/dirty", BranchLabel: "(detached)", IsDetached: true, IsDirty: true, Unstaged: 1},
			{Path: "/repo/.worktrees/commits", BranchLabel: "(detached)", IsDetached: true},
			{Path: "/repo/.worktrees/mixed", BranchLabel: "(detached)", IsDetached: true, IsDirty: true, Untracked: 1},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		detachedUniqueCommits: map[string]int{
			"/repo/.worktrees/idle":    0,
			"/repo/.worktrees/dirty":   0,
			"/repo/.worktrees/commits": 2,
			"/repo/.worktrees/mixed":   1,
		},
		lastCommitSubjects: map[string]string{
			"/repo/.worktrees/idle":    "Merge pull request #15",
			"/repo/.worktrees/commits": "Fix login fallback",
			"/repo/.worktrees/mixed":   "Repair token refresh",
			"/repo/.worktrees/alpha":   "Alpha branch commit",
		},
	}

	code := Run(context.Background(), []string{"list"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	out := ui.StripAnsi(stdout.String())
	for _, want := range []string{
		"[IDLE]",
		"temporary",
		"local changes",
		"unbranched",
		"2 commits",
		"last commit: Fix login fallback",
		"1 commit + local changes",
		"last commit: Repair token refresh",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected list output to contain %q, got %q", want, out)
		}
	}
	for _, unexpected := range []string{
		"(detached)",
		"idle temporary",
		"has local changes",
		"unbranched commit",
		"Merge pull request #15",
		"Alpha branch commit",
	} {
		if strings.Contains(out, unexpected) {
			t.Fatalf("expected list output not to contain %q, got %q", unexpected, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, ".worktrees/idle") && (!strings.Contains(line, "[IDLE]") || !strings.Contains(line, "temporary")) {
			t.Fatalf("expected idle temporary to stay on one status row, got line %q in %q", line, out)
		}
		if strings.Contains(line, "│ idle") && !strings.Contains(line, "[IDLE]") {
			t.Fatalf("expected idle not to render as branch detail, got line %q in %q", line, out)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunGCRequiresAtLeastOneRule(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"gc", "--json"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if envelope.OK {
		t.Fatalf("expected error envelope, got %#v", envelope)
	}
	if envelope.Command != "gc" {
		t.Fatalf("expected command gc, got %#v", envelope)
	}
	if envelope.Error == nil || envelope.Error.Code != "input.missing_selector" {
		t.Fatalf("unexpected error payload: %#v", envelope.Error)
	}
}

func TestRunGCDryRunJSONSummarizesMatches(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
		},
		metadata: map[string]map[string]state.WorktreeMetadata{
			"/repo/.git": {
				"/repo/.worktrees/alpha": {CreatedAt: 1, TTL: "24h"},
				"/repo/.worktrees/beta":  {LastUsedAt: 1},
			},
		},
	}

	code := Run(context.Background(), []string{"gc", "--json", "--dry-run", "--ttl-expired", "--idle", "7d"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	var data struct {
		Summary struct {
			Matched int `json:"matched"`
			Removed int `json:"removed"`
			Skipped int `json:"skipped"`
		} `json:"summary"`
		Items []struct {
			Path         string   `json:"path"`
			MatchedRules []string `json:"matched_rules"`
			Action       string   `json:"action"`
		} `json:"items"`
	}
	decodeEnvelopeData(t, envelope, &data)

	if data.Summary.Matched != 2 || data.Summary.Removed != 0 || data.Summary.Skipped != 0 {
		t.Fatalf("unexpected summary: %#v", data.Summary)
	}
	if len(data.Items) != 2 {
		t.Fatalf("expected two dry-run items, got %#v", data.Items)
	}
}

func TestRunGCSkipsDirtyAndActiveWorktrees(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		statusBase:    git.StatusBase{Ref: "origin/HEAD"},
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty", IsDirty: true},
			{Path: "/repo/.worktrees/clean", BranchLabel: "clean", BranchRef: "refs/heads/clean"},
		},
		metadata: map[string]map[string]state.WorktreeMetadata{
			"/repo/.git": {
				"/repo":                  {CreatedAt: 1, TTL: "24h"},
				"/repo/.worktrees/dirty": {CreatedAt: 1, TTL: "24h"},
				"/repo/.worktrees/clean": {CreatedAt: 1, TTL: "24h"},
			},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/dirty": {
				Worktree:   worktree.Worktree{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty"},
				BaseBranch: "main",
				Dirty:      true,
			},
			"/repo/.worktrees/clean": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/clean", BranchLabel: "clean", BranchRef: "refs/heads/clean"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
		removeResult: git.RemoveResult{
			WorktreePath:    "/repo/.worktrees/clean",
			Branch:          "clean",
			BaseBranch:      "main",
			RemovedWorktree: true,
			DeletedBranch:   true,
		},
	}

	code := Run(context.Background(), []string{"gc", "--json", "--ttl-expired"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if removed.item.Path != "/repo/.worktrees/clean" {
		t.Fatalf("expected only clean worktree to be removed, got %#v", removed)
	}

	envelope := decodeEnvelope(t, stdout.String())
	var data struct {
		Summary struct {
			Matched int `json:"matched"`
			Removed int `json:"removed"`
			Skipped int `json:"skipped"`
		} `json:"summary"`
		Items []struct {
			Path   string `json:"path"`
			Action string `json:"action"`
			Reason string `json:"reason"`
		} `json:"items"`
	}
	decodeEnvelopeData(t, envelope, &data)

	if data.Summary.Matched != 3 || data.Summary.Removed != 1 || data.Summary.Skipped != 2 {
		t.Fatalf("unexpected summary: %#v", data.Summary)
	}
}

func TestRunGCForceAllowsDirtyRemoval(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		statusBase:    git.StatusBase{Ref: "origin/HEAD"},
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty"},
		},
		metadata: map[string]map[string]state.WorktreeMetadata{
			"/repo/.git": {
				"/repo/.worktrees/dirty": {CreatedAt: 1, TTL: "24h"},
			},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/dirty": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty"},
				BaseBranch:   "main",
				Dirty:        true,
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
		removeResult: git.RemoveResult{
			WorktreePath:    "/repo/.worktrees/dirty",
			Branch:          "dirty",
			BaseBranch:      "main",
			RemovedWorktree: true,
			DeletedBranch:   true,
		},
	}

	code := Run(context.Background(), []string{"gc", "--json", "--ttl-expired", "--force"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if removed.item.Path != "/repo/.worktrees/dirty" || !removed.opts.Force {
		t.Fatalf("expected forced removal call, got %#v", removed)
	}
}

func TestRunGCMergedUsesBaseBranchResolution(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		statusBase:    git.StatusBase{Ref: "origin/HEAD"},
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
		removeResult: git.RemoveResult{
			WorktreePath:    "/repo/.worktrees/alpha",
			Branch:          "alpha",
			BaseBranch:      "main",
			RemovedWorktree: true,
			DeletedBranch:   true,
		},
	}

	code := Run(context.Background(), []string{"gc", "--json", "--merged"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if removed.opts.BaseBranch != "main" {
		t.Fatalf("expected default base branch to be used, got %#v", removed)
	}
}

func TestRunSwitchPathContinuesWhenStateLoadFails(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, CreatedAt: 10},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", CreatedAt: 30},
		},
		loadErr: errors.New("state unavailable"),
		touched: &touchRecord{},
	}

	code := Run(context.Background(), []string{"switch-path", "2"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected fallback ordering path on stdout, got %q", stdout.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("state load unavailable")) {
		t.Fatalf("expected state load warning, got %q", stderr.String())
	}
}

func TestRunSwitchPathContinuesWhenStateTouchFails(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true, CreatedAt: 10},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", CreatedAt: 20},
		},
		touchErr: errors.New("permission denied"),
		touched:  &touchRecord{},
	}

	code := Run(context.Background(), []string{"switch-path", "2"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected path on stdout, got %q", stdout.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("state update skipped")) {
		t.Fatalf("expected state touch warning, got %q", stderr.String())
	}
}

func TestRunNewPathContinuesWhenStateTouchFails(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:    "/repo/.git",
		createPath: "/repo/.worktrees/alpha",
		touchErr:   errors.New("permission denied"),
		touched:    &touchRecord{},
	}

	code := Run(context.Background(), []string{"new-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected path on stdout, got %q", stdout.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("state update skipped")) {
		t.Fatalf("expected state touch warning, got %q", stderr.String())
	}
}

func TestRunNewPathRejectsMissingName(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"new-path"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("missing worktree name")) {
		t.Fatalf("expected missing-name message, got %q", stderr.String())
	}
}

func TestRunNewPathReturnsNonRepoWhenRepoKeyLookupFails(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"new-path", "alpha"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{
		repoKeyErr: git.ErrNotGitRepository,
		createPath: "/repo/.worktrees/alpha",
	})

	if code != 3 {
		t.Fatalf("expected exit code 3, got %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("not a git repository")) {
		t.Fatalf("expected non-repo message, got %q", stderr.String())
	}
}

func TestRunRejectsExtraArgsAfterSwitchPath(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "2", "junk"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("unexpected extra arguments")) {
		t.Fatalf("expected extra-args message, got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunNonRepoReturnsExit3(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"switch-path", "1"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{
		err: git.ErrNotGitRepository,
	})

	if code != 3 {
		t.Fatalf("expected exit code 3, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("not a git repository")) {
		t.Fatalf("expected non-repo message, got %q", stderr.String())
	}
}

func TestRunRejectsInvalidIndex(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"switch-path", "0"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("invalid worktree index")) {
		t.Fatalf("expected invalid index message, got %q", stderr.String())
	}
}

func TestRunRejectsOutOfRangeIndex(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "2"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("out of range")) {
		t.Fatalf("expected out-of-range message, got %q", stderr.String())
	}
}

func TestRunSwitchPathFzfModePrintsSelectedPath(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
		fzfSelected: worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		state: map[string]map[string]int64{
			"/repo/.git": {
				"/repo/.worktrees/alpha": 10,
			},
		},
	}

	code := Run(context.Background(), []string{"switch-path", "--fzf"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected selected path on stdout, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	if deps.touched.repoKey != "/repo/.git" || deps.touched.path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected state touch after successful fzf switch, got %#v", deps.touched)
	}
}

func TestRunSwitchPathFzfModeReturnsExit3WhenFzfMissing(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
		},
		fzfErr: ui.ErrFzfNotInstalled,
	}

	code := Run(context.Background(), []string{"switch-path", "--fzf"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 3 {
		t.Fatalf("expected exit code 3, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("fzf is not installed")) {
		t.Fatalf("expected missing fzf message, got %q", stderr.String())
	}
}

func TestRunSwitchPathFzfModeReturns130WhenCanceled(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
		fzfErr: ui.ErrSelectionCanceled,
	}

	code := Run(context.Background(), []string{"switch-path", "--fzf"}, bytes.NewReader(nil), stdout, stderr, deps)

	if code != 130 {
		t.Fatalf("expected exit code 130, got %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunRejectsExtraArgsAfterSwitchPathFzf(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"switch-path", "--fzf", "junk"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("unexpected extra arguments")) {
		t.Fatalf("expected extra-args message, got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunSwitchPathInteractiveSelectionWritesTUIToStderrAndPathToStdout(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
		fzfErr: ui.ErrFzfNotInstalled,
		state: map[string]map[string]int64{
			"/repo/.git": {
				"/repo/.worktrees/alpha": 10,
			},
		},
	}

	code := Run(context.Background(), nil, strings.NewReader("\x1b[B\r"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected selected path on stdout, got %q", stdout.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("Enter to confirm")) {
		t.Fatalf("expected tui instructions on stderr, got %q", stderr.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("*  1   /repo/.worktrees/alpha")) {
		t.Fatalf("expected active row on stderr, got %q", stderr.String())
	}
	if deps.touched.repoKey != "/repo/.git" || deps.touched.path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected state touch after interactive switch, got %#v", deps.touched)
	}
}

func TestRunSwitchPathInteractiveSelectionPrefersFzfWhenAvailable(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta"},
		},
		fzfSelected: worktree.Worktree{Path: "/repo/.worktrees/beta", BranchLabel: "beta"},
		tuiSelected: worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
	}

	code := Run(context.Background(), nil, strings.NewReader("\x1b[B\r"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/beta\n" {
		t.Fatalf("expected fzf-selected path on stdout, got %q", stdout.String())
	}
	if deps.touched.repoKey != "/repo/.git" || deps.touched.path != "/repo/.worktrees/beta" {
		t.Fatalf("expected state touch after fzf switch, got %#v", deps.touched)
	}
}

func TestRunSwitchPathLabelsItemsWithReadableBase(t *testing.T) {
	var fzfItems []worktree.Worktree
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		touched:       &touchRecord{},
		defaultBranch: "main",
		statusBase:    git.StatusBase{Ref: "origin/HEAD"},
		fzfItems:      &fzfItems,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
		fzfSelected: worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
	}

	Run(context.Background(), nil, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, deps)

	if len(fzfItems) != 2 {
		t.Fatalf("expected fzf items, got %#v", fzfItems)
	}
	for _, item := range fzfItems {
		if item.BaseLabel != "origin/main" {
			t.Fatalf("expected origin/HEAD shown as origin/main, got %q", item.BaseLabel)
		}
	}
}

func TestRunSwitchPathInteractiveSelectionShowsIdleDetachedTemporary(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	var fzfItems []worktree.Worktree
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		touched:       &touchRecord{},
		fzfItems:      &fzfItems,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
			{Path: "/repo/.worktrees/scratch", BranchLabel: "(detached)", IsDetached: true},
		},
		detachedUniqueCommits: map[string]int{
			"/repo/.worktrees/scratch": 0,
		},
		fzfSelected: worktree.Worktree{Path: "/repo/.worktrees/scratch", BranchLabel: "temporary", IsDetached: true},
	}

	code := Run(context.Background(), nil, strings.NewReader(""), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if len(fzfItems) != 2 {
		t.Fatalf("expected fzf items to be captured, got %#v", fzfItems)
	}
	var scratchItem worktree.Worktree
	for _, item := range fzfItems {
		if item.Path == "/repo/.worktrees/scratch" {
			scratchItem = item
			break
		}
	}
	if scratchItem.BranchLabel != "temporary" || scratchItem.StatusLabel != "[IDLE]" {
		t.Fatalf("expected idle detached item to be presented as [IDLE] temporary, got %#v from %#v", scratchItem, fzfItems)
	}
	if stdout.String() != "/repo/.worktrees/scratch\n" {
		t.Fatalf("expected selected path on stdout, got %q", stdout.String())
	}
}

func TestRunSwitchPathInteractiveSelectionFallsBackToTUIWhenFzfMissing(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		touched: &touchRecord{},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
		fzfErr: ui.ErrFzfNotInstalled,
	}

	code := Run(context.Background(), nil, strings.NewReader("\x1b[B\r"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.String() != "/repo/.worktrees/alpha\n" {
		t.Fatalf("expected tui-selected path on stdout, got %q", stdout.String())
	}
}

func TestRunSwitchPathInteractiveSelectionReturns130WhenFzfCanceled(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
		fzfErr: ui.ErrSelectionCanceled,
	}

	code := Run(context.Background(), nil, strings.NewReader("\x1b[B\r"), stdout, stderr, deps)

	if code != 130 {
		t.Fatalf("expected exit code 130, got %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunSwitchPathInteractiveSelectionReturnsNonZeroOnEOFWithoutSelection(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey: "/repo/.git",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha"},
		},
		fzfErr: ui.ErrFzfNotInstalled,
	}

	code := Run(context.Background(), nil, strings.NewReader(""), stdout, stderr, deps)

	if code == 0 {
		t.Fatal("expected non-zero exit code")
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
}

func TestRunRmCleanupShowsSafeNamesReasonAndCommitSubjects(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removedCalls:  &removedCalls,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
			{Path: "/repo/.worktrees/detached", BranchLabel: "(detached)", IsDetached: true},
			{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
			"/repo/.worktrees/beta": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
			"/repo/.worktrees/detached": {
				Worktree:   worktree.Worktree{Path: "/repo/.worktrees/detached", BranchLabel: "(detached)", IsDetached: true},
				BaseBranch: "main",
			},
			"/repo/.worktrees/dirty": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty"},
				BaseBranch:   "main",
				Dirty:        true,
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
		lastCommitSubjects: map[string]string{
			"/repo/.worktrees/alpha": "Add alpha feature",
			"/repo/.worktrees/beta":  "Fix beta behavior",
		},
		detachedUniqueCommits: map[string]int{
			"/repo/.worktrees/detached": 2,
		},
	}

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("y\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	gotPrompt := stderr.String()
	plainPrompt := ui.StripAnsi(gotPrompt)
	for _, want := range []string{
		"2 worktrees are safe to delete.",
		"Safe because: clean files and no work that needs preserving.",
		"1. alpha",
		"   last commit: Add alpha feature",
		"2. beta",
		"   last commit: Fix beta behavior",
		"Then 2 more will be listed for you to decide.",
		"Delete these 2? [y/N]",
	} {
		if !strings.Contains(plainPrompt, want) {
			t.Fatalf("expected cleanup prompt to contain %q, got %q", want, plainPrompt)
		}
	}
	for _, want := range []string{
		ui.Green("2 worktrees are safe to delete."),
		ui.Dim("Safe because: clean files and no work that needs preserving."),
		ui.Bold("alpha"),
		ui.Dim("   last commit: Add alpha feature"),
		ui.Dim("Then 2 more will be listed for you to decide."),
		ui.Bold("Delete these 2? [y/N] "),
	} {
		if !strings.Contains(gotPrompt, want) {
			t.Fatalf("expected cleanup prompt to contain colored segment %q, got %q", want, gotPrompt)
		}
	}
	batchPart := plainPrompt[:strings.Index(plainPrompt, "Delete th")]
	for _, unexpected := range []string{"detached", "/repo/.worktrees", "dirty"} {
		if strings.Contains(batchPart, unexpected) {
			t.Fatalf("expected cleanup prompt to hide %q, got %q", unexpected, plainPrompt)
		}
	}
	if len(removedCalls) != 2 {
		t.Fatalf("expected two removed worktrees, got %#v", removedCalls)
	}
	if removedCalls[0].item.BranchLabel != "alpha" || removedCalls[1].item.BranchLabel != "beta" {
		t.Fatalf("expected alpha and beta removal calls, got %#v", removedCalls)
	}
	if !strings.Contains(stdout.String(), "Removed alpha") || !strings.Contains(stdout.String(), "Removed beta") {
		t.Fatalf("expected removal output for alpha and beta, got %q", stdout.String())
	}
}

func cleanupFixtureDeps(removedCalls *[]removeCall) fakeDeps {
	merged := func(path, branch string) git.RemovalPreview {
		return git.RemovalPreview{
			Worktree:     worktree.Worktree{Path: path, BranchLabel: branch, BranchRef: "refs/heads/" + branch},
			BaseBranch:   "main",
			BranchMerged: true,
			DeleteBranch: true,
		}
	}
	return fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removedCalls:  removedCalls,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
			{Path: "/repo/.worktrees/open-pr", BranchLabel: "open-pr", BranchRef: "refs/heads/open-pr"},
			{Path: "/repo/.worktrees/wip", BranchLabel: "wip", BranchRef: "refs/heads/wip"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": merged("/repo/.worktrees/alpha", "alpha"),
			"/repo/.worktrees/beta":  merged("/repo/.worktrees/beta", "beta"),
			"/repo/.worktrees/open-pr": {
				Worktree:   worktree.Worktree{Path: "/repo/.worktrees/open-pr", BranchLabel: "open-pr", BranchRef: "refs/heads/open-pr"},
				BaseBranch: "main",
			},
			"/repo/.worktrees/wip": {
				Worktree:   worktree.Worktree{Path: "/repo/.worktrees/wip", BranchLabel: "wip", BranchRef: "refs/heads/wip"},
				BaseBranch: "main",
				Dirty:      true,
			},
		},
	}
}

func TestRunRmCleanupContinuesAfterOneRemovalFails(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := cleanupFixtureDeps(&removedCalls)
	deps.removeErrs = map[string]error{"/repo/.worktrees/alpha": errors.New("git worktree remove: boom")}

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("y\n"), stdout, stderr, deps)

	if code != 1 {
		t.Fatalf("expected exit code 1 when a removal fails, got %d", code)
	}
	if len(removedCalls) != 2 {
		t.Fatalf("expected cleanup to try both safe worktrees, got %#v", removedCalls)
	}
	if !strings.Contains(stdout.String(), "Removed beta") {
		t.Fatalf("expected beta to be removed after alpha failed, got %q", stdout.String())
	}
	plain := ui.StripAnsi(stderr.String())
	for _, want := range []string{"Failed to remove alpha: git worktree remove: boom", "Removed 1 of 2 worktrees; 1 failed."} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in stderr, got %q", want, plain)
		}
	}
}

func TestRunRmCleanupExplainsReviewAndBlockedCounts(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := cleanupFixtureDeps(&[]removeCall{})

	Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("n\n"), stdout, stderr, deps)

	plain := ui.StripAnsi(stderr.String())
	for _, want := range []string{
		"Then 2 more will be listed for you to decide.",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in stderr, got %q", want, plain)
		}
	}
}

func TestRunRmCleanupSaysCancelledWhenDeclinedAndNothingToReview(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := cleanupFixtureDeps(&removedCalls)
	deps.worktrees = deps.worktrees[:3] // current, alpha, beta: all safe, nothing left to review

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("\n"), stdout, stderr, deps)

	if code != 130 {
		t.Fatalf("expected exit code 130, got %d", code)
	}
	if len(removedCalls) != 0 {
		t.Fatalf("expected no removals, got %#v", removedCalls)
	}
	if !strings.Contains(ui.StripAnsi(stderr.String()), "Cancelled. Nothing was removed.") {
		t.Fatalf("expected cancel message, got %q", stderr.String())
	}
}

func TestRunRmCleanupOffersAndPrunesStaleRecords(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	pruned := false
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		pruned:        &pruned,
		skipped:       git.SkippedWorktrees{Stale: 1},
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
		},
	}

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("y\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", code, stderr.String())
	}
	plain := ui.StripAnsi(stderr.String())
	if !strings.Contains(plain, "1. stale record: 1 worktree directory already deleted") {
		t.Fatalf("expected stale record offered for cleanup, got %q", plain)
	}
	if strings.Contains(plain, "warning:") {
		t.Fatalf("expected no stale-record warning inside cleanup, got %q", plain)
	}
	if !pruned {
		t.Fatalf("expected cleanup to prune stale records")
	}
	if !strings.Contains(stdout.String(), "Cleared 1 stale worktree record") {
		t.Fatalf("expected prune result on stdout, got %q", stdout.String())
	}
}

func reviewFixtureDeps(removedCalls *[]removeCall) fakeDeps {
	deps := cleanupFixtureDeps(removedCalls)
	deps.reviews = map[string]git.WorktreeReview{
		"/repo/.worktrees/open-pr": {LocalOnly: []string{"1111111 add search api"}},
		"/repo/.worktrees/wip":     {Files: []string{" M main.tf", "?? notes.md"}},
	}
	return deps
}

func TestRunRmCleanupListsRemainingWithWhatRemovalLoses(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)

	// delete the safe batch, pick #2 (wip), confirm
	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("y\n2\ny\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", code, stderr.String())
	}
	var removed []string
	for _, call := range removedCalls {
		removed = append(removed, call.item.BranchLabel)
	}
	if strings.Join(removed, ",") != "alpha,beta,wip" {
		t.Fatalf("expected alpha, beta, then wip removed, got %v", removed)
	}
	if !removedCalls[2].opts.Force {
		t.Fatalf("expected forced removal for a worktree with uncommitted files, got %#v", removedCalls[2].opts)
	}
	plain := ui.StripAnsi(stderr.String())
	for _, want := range []string{
		"These 2 need your decision:",
		"WHY KEPT",
		"ACTIVE",
		"REMOVING LOSES",
		"not merged, 1 commit not pushed",
		"nothing (branch kept)",
		"not merged, all pushed, 2 uncommitted files",
		"1 changed, 1 new file",
		"Remove which? (e.g. 1 2, 3-5 · nothing = the 1 that loses nothing · ?1 details · Enter keeps all) > ",
		"Remove 1 worktree? This loses 1 changed, 1 new file. [y/N] ",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in output, got %q", want, plain)
		}
	}
	if strings.Contains(plain, "one by one") {
		t.Fatalf("expected no one-by-one walk, got %q", plain)
	}
}

func TestRunRmCleanupListShowsDetailsAndKeepsAllOnEnter(t *testing.T) {
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("y\n?2\n?1\n9\n\n"), &bytes.Buffer{}, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if len(removedCalls) != 2 {
		t.Fatalf("expected only the two safe worktrees removed, got %#v", removedCalls)
	}
	plain := ui.StripAnsi(stderr.String())
	for _, want := range []string{"     M main.tf", "    ?? notes.md", "No worktree #9; pick from 1-2.", "commits not pushed anywhere (the branch is kept, so they stay recoverable):"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in output, got %q", want, plain)
		}
	}
}

func TestRunRmCleanupDeletesIdleDetachedTemporaryWorktrees(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removedCalls:  &removedCalls,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
			{Path: "/repo/.worktrees/scratch", BranchLabel: "(detached)", IsDetached: true},
			{Path: "/repo/.worktrees/unbranched", BranchLabel: "(detached)", IsDetached: true},
			{Path: "/repo/.worktrees/dirty", BranchLabel: "(detached)", IsDetached: true},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/scratch": {
				Worktree: worktree.Worktree{Path: "/repo/.worktrees/scratch", BranchLabel: "(detached)", IsDetached: true},
			},
			"/repo/.worktrees/unbranched": {
				Worktree: worktree.Worktree{Path: "/repo/.worktrees/unbranched", BranchLabel: "(detached)", IsDetached: true},
			},
			"/repo/.worktrees/dirty": {
				Worktree: worktree.Worktree{Path: "/repo/.worktrees/dirty", BranchLabel: "(detached)", IsDetached: true},
				Dirty:    true,
			},
		},
		detachedUniqueCommits: map[string]int{
			"/repo/.worktrees/scratch":    0,
			"/repo/.worktrees/unbranched": 2,
			"/repo/.worktrees/dirty":      0,
		},
	}

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("y\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	plainPrompt := ui.StripAnsi(stderr.String())
	for _, want := range []string{
		"1 worktree is safe to delete.",
		"[IDLE] temporary",
		".worktrees/scratch",
		"Then 2 more will be listed for you to decide.",
		"Delete this worktree? [y/N]",
	} {
		if !strings.Contains(plainPrompt, want) {
			t.Fatalf("expected cleanup prompt to contain %q, got %q", want, plainPrompt)
		}
	}
	batchPart := plainPrompt[:strings.Index(plainPrompt, "Delete th")]
	for _, unexpected := range []string{".worktrees/unbranched", ".worktrees/dirty"} {
		if strings.Contains(batchPart, unexpected) {
			t.Fatalf("expected cleanup prompt to hide review/blocked path %q, got %q", unexpected, plainPrompt)
		}
	}
	if len(removedCalls) != 1 {
		t.Fatalf("expected one removed worktree, got %#v", removedCalls)
	}
	if removedCalls[0].item.Path != "/repo/.worktrees/scratch" || removedCalls[0].item.BranchLabel != "temporary" {
		t.Fatalf("expected scratch removal call, got %#v", removedCalls[0])
	}
}

func TestRunRmCleanupWithNoSafeWorktreesDoesNotPrompt(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removedCalls:  &removedCalls,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
			{Path: "/repo/.worktrees/detached", BranchLabel: "(detached)", IsDetached: true},
			{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/detached": {
				Worktree:   worktree.Worktree{Path: "/repo/.worktrees/detached", BranchLabel: "(detached)", IsDetached: true},
				BaseBranch: "main",
			},
			"/repo/.worktrees/dirty": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/dirty", BranchLabel: "dirty", BranchRef: "refs/heads/dirty"},
				BaseBranch:   "main",
				Dirty:        true,
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
		detachedUniqueCommits: map[string]int{
			"/repo/.worktrees/detached": 1,
		},
	}

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader(""), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout, got %q", stdout.String())
	}
	if len(removedCalls) != 0 {
		t.Fatalf("expected no removals, got %#v", removedCalls)
	}
	got := stderr.String()
	for _, want := range []string{
		"No worktrees are clearly safe to delete. These 2 need your decision:",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected no-safe output to contain %q, got %q", want, got)
		}
	}
	if strings.Contains(got, "Delete th") {
		t.Fatalf("expected no batch delete prompt, got %q", got)
	}
	if !strings.Contains(got, "Remove which?") {
		t.Fatalf("expected the decision list prompt, got %q", got)
	}
}

func TestRunRmCleanupDoesNotOfferBaseBranchWorktree(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removedCalls:  &removedCalls,
		worktrees: []worktree.Worktree{
			{Path: "/repo/.worktrees/codex", BranchLabel: "(detached)", IsDetached: true, IsCurrent: true},
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main"},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo": {
				Worktree:     worktree.Worktree{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: false,
			},
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
		lastCommitSubjects: map[string]string{
			"/repo":                  "Merge pull request #15",
			"/repo/.worktrees/alpha": "Add alpha feature",
		},
	}

	code := Run(context.Background(), []string{"rm", "--cleanup"}, strings.NewReader("y\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	gotPrompt := stderr.String()
	plainPrompt := ui.StripAnsi(gotPrompt)
	if strings.Contains(plainPrompt, "  main") || strings.Contains(plainPrompt, "Merge pull request #15") {
		t.Fatalf("expected cleanup prompt not to offer base branch, got %q", plainPrompt)
	}
	if !strings.Contains(plainPrompt, "1. alpha") {
		t.Fatalf("expected cleanup prompt to offer merged non-base branch, got %q", plainPrompt)
	}
	if len(removedCalls) != 1 || removedCalls[0].item.BranchLabel != "alpha" {
		t.Fatalf("expected only alpha to be removed, got %#v", removedCalls)
	}
}

func TestRunRmRejectsBaseFlag(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	code := Run(context.Background(), []string{"rm", "--base", "main"}, strings.NewReader(""), stdout, stderr, fakeDeps{})
	if code != 2 {
		t.Fatalf("expected exit code 2 for unknown flag, got %d", code)
	}
	if !strings.Contains(stderr.String(), "unknown option: --base") {
		t.Fatalf("expected unknown option error, got %q", stderr.String())
	}
}

func TestRunRmRejectsNonInteractiveFlag(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	code := Run(context.Background(), []string{"rm", "--non-interactive", "alpha"}, strings.NewReader(""), stdout, stderr, fakeDeps{})
	if code != 2 {
		t.Fatalf("expected exit code 2 for unknown flag, got %d", code)
	}
	if !strings.Contains(stderr.String(), "unknown option: --non-interactive") {
		t.Fatalf("expected unknown option error, got %q", stderr.String())
	}
}

func TestRunRmHelpPrintsCommandHelp(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"rm", "--help"}, strings.NewReader(""), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	got := stdout.String()
	for _, want := range []string{
		"Usage: ww rm",
		"       ww rm [--force] <name>",
		"Without a name, cleans up: deletes clearly safe worktrees after one",
		"--cleanup is an alias for the no-name form.",
		"clean worktrees whose branch is merged",
		"[IDLE] temporary worktrees",
		"worktrees with uncommitted files",
		"detached worktrees with their own commits",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected rm help to contain %q, got %q", want, got)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
}

func TestRunRmDirtyWithoutForceExitsWithMessage(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/beta": {
				Worktree: worktree.Worktree{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
				Dirty:    true,
			},
		},
	}

	code := Run(context.Background(), []string{"rm", "beta"}, strings.NewReader(""), stdout, stderr, deps)

	if code != 1 {
		t.Fatalf("expected exit code 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "beta has uncommitted changes") ||
		!strings.Contains(stderr.String(), "--force") {
		t.Fatalf("expected dirty block message, got %q", stderr.String())
	}
	if strings.Contains(stderr.String(), "[y/N]") {
		t.Fatalf("expected no confirmation prompt for dirty block, got %q", stderr.String())
	}
	if removed.item.Path != "" {
		t.Fatalf("expected no removal, got %#v", removed)
	}
}

func TestRunRmDirtyWithForceShowsWarningConfirm(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree: worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				Dirty:    true,
			},
		},
		removeResult: git.RemoveResult{
			WorktreePath:     "/repo/.worktrees/alpha",
			Branch:           "alpha",
			BaseBranch:       "main",
			RemovedWorktree:  true,
			KeptBranchReason: "not merged",
		},
	}

	code := Run(context.Background(), []string{"rm", "--force", "alpha"}, strings.NewReader("y\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stderr.String(), "Remove alpha? Uncommitted changes will be lost. [y/N]") {
		t.Fatalf("expected force warning prompt, got %q", stderr.String())
	}
	if !removed.opts.Force {
		t.Fatalf("expected force flag forwarded, got %#v", removed)
	}
}

func TestRunRmWithoutTargetRunsCleanup(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)

	code := Run(context.Background(), []string{"rm"}, strings.NewReader("y\n\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", code, stderr.String())
	}
	plain := ui.StripAnsi(stderr.String())
	if !strings.Contains(plain, "2 worktrees are safe to delete.") || !strings.Contains(plain, "These 2 need your decision:") {
		t.Fatalf("expected bare ww rm to run the cleanup flow, got %q", plain)
	}
	if len(removedCalls) != 2 {
		t.Fatalf("expected the two safe worktrees removed, got %#v", removedCalls)
	}
}

func TestRunRmDecliningBatchStillOffersReview(t *testing.T) {
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)

	// decline the batch, pick #1 (open-pr), confirm
	code := Run(context.Background(), []string{"rm"}, strings.NewReader("n\n1\ny\n"), &bytes.Buffer{}, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", code, stderr.String())
	}
	if len(removedCalls) != 1 || removedCalls[0].item.BranchLabel != "open-pr" {
		t.Fatalf("expected only open-pr removed after skipping the batch, got %#v", removedCalls)
	}
	if !strings.Contains(ui.StripAnsi(stderr.String()), "Skipped the batch.") {
		t.Fatalf("expected skip message, got %q", stderr.String())
	}
}

func TestRunRmForceWithoutTargetIsRejected(t *testing.T) {
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)

	code := Run(context.Background(), []string{"rm", "--force"}, strings.NewReader(""), &bytes.Buffer{}, stderr, deps)

	if code != 2 || len(removedCalls) != 0 {
		t.Fatalf("expected usage error and no removals, got code=%d calls=%#v", code, removedCalls)
	}
	if !strings.Contains(stderr.String(), "--force needs a worktree name") {
		t.Fatalf("expected explanation, got %q", stderr.String())
	}
}

func TestRunRmWithTargetSkipsList(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
			"/repo/.worktrees/beta": {
				Worktree:   worktree.Worktree{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
				BaseBranch: "main",
			},
		},
		removeResult: git.RemoveResult{
			WorktreePath:    "/repo/.worktrees/alpha",
			Branch:          "alpha",
			BaseBranch:      "main",
			RemovedWorktree: true,
			DeletedBranch:   true,
		},
	}

	code := Run(context.Background(), []string{"rm", "alpha"}, strings.NewReader("y\n"), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if strings.Contains(stderr.String(), "Remove which worktree?") {
		t.Fatalf("expected no list when target specified, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "Remove alpha? [y/N]") {
		t.Fatalf("expected direct confirm, got %q", stderr.String())
	}
	if removed.item.Path != "/repo/.worktrees/alpha" {
		t.Fatalf("expected alpha to be removed, got %#v", removed)
	}
}

func TestRunRmCurrentWorktreeTargetShowsProtectionMessage(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", BranchRef: "refs/heads/main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
	}

	code := Run(context.Background(), []string{"rm", "main"}, strings.NewReader(""), stdout, stderr, deps)

	if code != 1 {
		t.Fatalf("expected exit code 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "Cannot remove the current worktree") ||
		!strings.Contains(stderr.String(), "ww go") {
		t.Fatalf("expected current worktree protection message, got %q", stderr.String())
	}
	if removed.item.Path != "" {
		t.Fatalf("expected no removal, got %#v", removed)
	}
}

func TestRunRmNonexistentTargetShowsError(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
	}

	code := Run(context.Background(), []string{"rm", "nonexistent"}, strings.NewReader(""), stdout, stderr, deps)

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
}

func TestRunRmUserDeclinesConfirmation(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	removed := &removeCall{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		removed:       removed,
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
	}

	code := Run(context.Background(), []string{"rm", "alpha"}, strings.NewReader("n\n"), stdout, stderr, deps)

	if code != 130 {
		t.Fatalf("expected exit code 130, got %d", code)
	}
	if removed.item.Path != "" {
		t.Fatalf("expected no removal on decline, got %#v", removed)
	}
}

func TestRunRmJSONModeImpliesNonInteractive(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
		},
		removeResult: git.RemoveResult{
			WorktreePath:    "/repo/.worktrees/alpha",
			Branch:          "alpha",
			BaseBranch:      "main",
			RemovedWorktree: true,
			DeletedBranch:   true,
		},
	}

	code := Run(context.Background(), []string{"rm", "--json", "alpha"}, strings.NewReader(""), stdout, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr, got %q", stderr.String())
	}
}

func TestRunRmJSONDirtyTargetReturnsError(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/beta": {
				Worktree: worktree.Worktree{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
				Dirty:    true,
			},
		},
	}

	code := Run(context.Background(), []string{"rm", "--json", "beta"}, strings.NewReader(""), stdout, stderr, deps)

	if code != 1 {
		t.Fatalf("expected exit code 1, got %d", code)
	}
}

func TestRunRmJSONNoTargetMultipleCandidatesReturnsAmbiguous(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	deps := fakeDeps{
		repoKey:       "/repo/.git",
		defaultBranch: "main",
		worktrees: []worktree.Worktree{
			{Path: "/repo", BranchLabel: "main", IsCurrent: true},
			{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
			{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
		},
		previews: map[string]git.RemovalPreview{
			"/repo/.worktrees/alpha": {
				Worktree:     worktree.Worktree{Path: "/repo/.worktrees/alpha", BranchLabel: "alpha", BranchRef: "refs/heads/alpha"},
				BaseBranch:   "main",
				BranchMerged: true,
				DeleteBranch: true,
			},
			"/repo/.worktrees/beta": {
				Worktree:   worktree.Worktree{Path: "/repo/.worktrees/beta", BranchLabel: "beta", BranchRef: "refs/heads/beta"},
				BaseBranch: "main",
			},
		},
	}

	code := Run(context.Background(), []string{"rm", "--json"}, strings.NewReader(""), stdout, stderr, deps)

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
}

func TestRunRmResultBranchKeptNotMerged(t *testing.T) {
	var buf bytes.Buffer
	writeRemoveHuman(&buf, git.RemoveResult{
		WorktreePath:     "/repo/.worktrees/fix-header",
		Branch:           "fix/header",
		BaseBranch:       "main",
		RemovedWorktree:  true,
		KeptBranchReason: "not merged",
	})
	expected := "Removed fix/header (branch kept, not merged)\n"
	if buf.String() != expected {
		t.Fatalf("expected %q, got %q", expected, buf.String())
	}
}

func TestRunRmResultDetached(t *testing.T) {
	var buf bytes.Buffer
	writeRemoveHuman(&buf, git.RemoveResult{
		WorktreePath:    "/repo/.worktrees/agent-tmp",
		RemovedWorktree: true,
	})
	expected := "Removed agent-tmp\n"
	if buf.String() != expected {
		t.Fatalf("expected %q, got %q", expected, buf.String())
	}
}

func TestRunRmResultBranchDeleted(t *testing.T) {
	var buf bytes.Buffer
	writeRemoveHuman(&buf, git.RemoveResult{
		WorktreePath:    "/repo/.worktrees/alpha",
		Branch:          "alpha",
		BaseBranch:      "main",
		RemovedWorktree: true,
		DeletedBranch:   true,
	})
	expected := "Removed alpha (branch deleted)\n"
	if buf.String() != expected {
		t.Fatalf("expected %q, got %q", expected, buf.String())
	}
}

func TestRunVersionHumanOutput(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"version"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr, got %q", stderr.String())
	}
	if !strings.Contains(stdout.String(), "ww-helper") || !strings.Contains(stdout.String(), "protocol "+protocolVersion) {
		t.Fatalf("expected human version line, got %q", stdout.String())
	}
}

func TestRunVersionHumanOutputIncludesDevCommitWhenAvailable(t *testing.T) {
	oldVersion := binaryVersion
	oldCommit := buildCommit
	oldDirty := buildDirty
	binaryVersion = "dev"
	buildCommit = "abc1234"
	buildDirty = "false"
	defer func() {
		binaryVersion = oldVersion
		buildCommit = oldCommit
		buildDirty = oldDirty
	}()

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"version"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if got := stdout.String(); !strings.Contains(got, "ww-helper dev+abc1234 (protocol "+protocolVersion+")") {
		t.Fatalf("expected dev commit in human version line, got %q", got)
	}
}

func TestRunVersionHumanOutputFallsBackToGoBuildInfo(t *testing.T) {
	oldVersion := binaryVersion
	oldCommit := buildCommit
	oldDirty := buildDirty
	oldReadBuildInfo := readBuildInfo
	binaryVersion = "dev"
	buildCommit = ""
	buildDirty = "false"
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abcdef1234567890"},
			{Key: "vcs.modified", Value: "true"},
		}}, true
	}
	defer func() {
		binaryVersion = oldVersion
		buildCommit = oldCommit
		buildDirty = oldDirty
		readBuildInfo = oldReadBuildInfo
	}()

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"version"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if got := stdout.String(); !strings.Contains(got, "ww-helper dev+abcdef1-dirty (protocol "+protocolVersion+")") {
		t.Fatalf("expected go build info commit in human version line, got %q", got)
	}
}

func TestRunVersionJSONEnvelope(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"version", "--json"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr, got %q", stderr.String())
	}

	envelope := decodeEnvelope(t, stdout.String())
	if !envelope.OK || envelope.Command != "version" || envelope.Protocol != protocolVersion {
		t.Fatalf("unexpected envelope: %#v", envelope)
	}

	var data struct {
		Binary string `json:"binary"`
		Commit string `json:"commit"`
		Dirty  bool   `json:"dirty"`
	}
	decodeEnvelopeData(t, envelope, &data)
	if data.Binary != binaryVersion {
		t.Fatalf("expected binary=%q, got %q", binaryVersion, data.Binary)
	}
}

func TestRunVersionJSONEnvelopeIncludesBuildCommit(t *testing.T) {
	oldVersion := binaryVersion
	oldCommit := buildCommit
	oldDirty := buildDirty
	binaryVersion = "dev"
	buildCommit = "abc1234"
	buildDirty = "true"
	defer func() {
		binaryVersion = oldVersion
		buildCommit = oldCommit
		buildDirty = oldDirty
	}()

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"version", "--json"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}

	envelope := decodeEnvelope(t, stdout.String())
	var data struct {
		Binary string `json:"binary"`
		Commit string `json:"commit"`
		Dirty  bool   `json:"dirty"`
	}
	decodeEnvelopeData(t, envelope, &data)
	if data.Binary != "dev" || data.Commit != "abc1234" || !data.Dirty {
		t.Fatalf("expected dev build metadata, got %#v", data)
	}
}

func TestRunVersionJSONEnvelopeFallsBackToGoBuildInfo(t *testing.T) {
	oldVersion := binaryVersion
	oldCommit := buildCommit
	oldDirty := buildDirty
	oldReadBuildInfo := readBuildInfo
	binaryVersion = "dev"
	buildCommit = ""
	buildDirty = "false"
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "1234567890abcdef"},
			{Key: "vcs.modified", Value: "false"},
		}}, true
	}
	defer func() {
		binaryVersion = oldVersion
		buildCommit = oldCommit
		buildDirty = oldDirty
		readBuildInfo = oldReadBuildInfo
	}()

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"version", "--json"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}

	envelope := decodeEnvelope(t, stdout.String())
	var data struct {
		Binary string `json:"binary"`
		Commit string `json:"commit"`
		Dirty  bool   `json:"dirty"`
	}
	decodeEnvelopeData(t, envelope, &data)
	if data.Binary != "dev" || data.Commit != "1234567" || data.Dirty {
		t.Fatalf("expected go build info metadata, got %#v", data)
	}
}

func TestRunVersionRejectsUnknownFlag(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := Run(context.Background(), []string{"version", "--json", "--bogus"}, bytes.NewReader(nil), stdout, stderr, fakeDeps{})

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	envelope := decodeEnvelope(t, stdout.String())
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "input.invalid_argument" {
		t.Fatalf("expected input.invalid_argument, got %#v", envelope)
	}
}

type envelope struct {
	Protocol string          `json:"protocol"`
	OK       bool            `json:"ok"`
	Command  string          `json:"command"`
	Data     json.RawMessage `json:"data"`
	Warnings []any           `json:"warnings"`
	Error    *envelopeError  `json:"error"`
}

type envelopeError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Context map[string]any `json:"context"`
}

type fakeDeps struct {
	repoKey               string
	repoKeyErr            error
	worktrees             []worktree.Worktree
	err                   error
	fzfSelected           worktree.Worktree
	fzfItems              *[]worktree.Worktree
	fzfErr                error
	tuiSelected           worktree.Worktree
	tuiErr                error
	createPath            string
	createErr             error
	loadErr               error
	touchErr              error
	state                 map[string]map[string]int64
	metadata              map[string]map[string]state.WorktreeMetadata
	touched               *touchRecord
	recorded              *recordWorktreeCall
	worktreeGitPath       string
	worktreeGitPathErr    error
	worktreeGitPathCall   *gitPathCall
	defaultBranch         string
	defaultBranchErr      error
	statusBase            git.StatusBase
	statusBaseErr         error
	annotatedBase         *string
	previews              map[string]git.RemovalPreview
	previewErr            error
	removeResult          git.RemoveResult
	removeErr             error
	removeErrs            map[string]error
	reviews               map[string]git.WorktreeReview
	skipped               git.SkippedWorktrees
	pruned                *bool
	pruneErr              error
	removed               *removeCall
	removedCalls          *[]removeCall
	lastCommitSubjects    map[string]string
	detachedUniqueCommits map[string]int
}

type touchRecord struct {
	repoKey string
	path    string
}

type recordWorktreeCall struct {
	repoKey string
	path    string
	meta    state.WorktreeMetadata
}

type gitPathCall struct {
	worktreePath string
	rel          string
}

type removeCall struct {
	item worktree.Worktree
	opts git.RemoveOptions
}

func decodeEnvelope(t *testing.T, raw string) envelope {
	t.Helper()

	var got envelope
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("expected valid JSON envelope, got %q: %v", raw, err)
	}
	return got
}

func decodeEnvelopeData(t *testing.T, env envelope, target any) {
	t.Helper()

	if len(env.Data) == 0 {
		t.Fatalf("expected data payload, got %#v", env)
	}
	if err := json.Unmarshal(env.Data, target); err != nil {
		t.Fatalf("expected decodable data payload %q: %v", string(env.Data), err)
	}
}

func (f fakeDeps) CurrentRepoKey(context.Context) (string, error) {
	if f.repoKeyErr != nil {
		return "", f.repoKeyErr
	}
	return f.repoKey, nil
}

func (f fakeDeps) ListWorktrees(context.Context) (string, []worktree.Worktree, git.SkippedWorktrees, error) {
	if f.err != nil {
		return "", nil, git.SkippedWorktrees{}, f.err
	}
	return f.repoKey, append([]worktree.Worktree(nil), f.worktrees...), f.skipped, nil
}

func (f fakeDeps) PruneWorktrees(context.Context) error {
	if f.pruned != nil {
		*f.pruned = true
	}
	return f.pruneErr
}

func (f fakeDeps) SelectWorktreeWithFzf(_ context.Context, items []worktree.Worktree) (worktree.Worktree, error) {
	if f.fzfItems != nil {
		*f.fzfItems = append([]worktree.Worktree(nil), items...)
	}
	if f.fzfErr != nil {
		return worktree.Worktree{}, f.fzfErr
	}
	if f.fzfSelected.Path != "" || f.fzfSelected.Index != 0 {
		return f.fzfSelected, nil
	}
	if len(f.worktrees) > 0 {
		return f.worktrees[0], nil
	}
	return worktree.Worktree{}, nil
}

func (f fakeDeps) SelectWorktreeWithTUI(in io.Reader, out io.Writer, items []worktree.Worktree) (worktree.Worktree, error) {
	if f.tuiErr != nil {
		return worktree.Worktree{}, f.tuiErr
	}
	if f.tuiSelected.Path != "" || f.tuiSelected.Index != 0 {
		return f.tuiSelected, nil
	}
	return ui.SelectWorktreeWithTUI(in, out, items, ui.OSRawMode{})
}

func (f fakeDeps) CreateWorktree(context.Context, string) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	if f.createPath != "" {
		return f.createPath, nil
	}
	return "", nil
}

func (f fakeDeps) LoadWorktreeState(_ context.Context, repoKey string) (map[string]int64, error) {
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	if got, ok := f.metadata[repoKey]; ok {
		out := make(map[string]int64, len(got))
		for path, meta := range got {
			out[path] = meta.LastUsedAt
		}
		return out, nil
	}
	if f.state == nil {
		return map[string]int64{}, nil
	}
	if got, ok := f.state[repoKey]; ok {
		out := make(map[string]int64, len(got))
		for k, v := range got {
			out[k] = v
		}
		return out, nil
	}
	return map[string]int64{}, nil
}

func (f fakeDeps) TouchWorktreeState(_ context.Context, repoKey, path string) error {
	if f.touchErr != nil {
		return f.touchErr
	}
	if f.touched != nil {
		f.touched.repoKey = repoKey
		f.touched.path = path
	}
	return nil
}

func (f fakeDeps) LoadWorktreeMetadata(_ context.Context, repoKey string) (map[string]state.WorktreeMetadata, error) {
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	if got, ok := f.metadata[repoKey]; ok {
		out := make(map[string]state.WorktreeMetadata, len(got))
		for path, meta := range got {
			out[path] = meta
		}
		return out, nil
	}
	if got, ok := f.state[repoKey]; ok {
		out := make(map[string]state.WorktreeMetadata, len(got))
		for path, lastUsedAt := range got {
			out[path] = state.WorktreeMetadata{LastUsedAt: lastUsedAt}
		}
		return out, nil
	}
	return map[string]state.WorktreeMetadata{}, nil
}

func (f fakeDeps) RecordWorktreeState(_ context.Context, repoKey, path string, meta state.WorktreeMetadata) error {
	if f.touchErr != nil {
		return f.touchErr
	}
	if f.recorded != nil {
		f.recorded.repoKey = repoKey
		f.recorded.path = path
		f.recorded.meta = meta
	}
	return nil
}

func (f fakeDeps) WorktreeGitPath(_ context.Context, worktreePath string, rel string) (string, error) {
	if f.worktreeGitPathCall != nil {
		f.worktreeGitPathCall.worktreePath = worktreePath
		f.worktreeGitPathCall.rel = rel
	}
	if f.worktreeGitPathErr != nil {
		return "", f.worktreeGitPathErr
	}
	return f.worktreeGitPath, nil
}

func (f fakeDeps) DefaultBranch(context.Context) (string, error) {
	if f.defaultBranchErr != nil {
		return "", f.defaultBranchErr
	}
	return f.defaultBranch, nil
}

func (f fakeDeps) DefaultStatusBase(context.Context) (git.StatusBase, error) {
	if f.statusBaseErr != nil {
		return git.StatusBase{}, f.statusBaseErr
	}
	if f.statusBase.Ref == "" && f.defaultBranch != "" {
		return git.StatusBase{Ref: f.defaultBranch}, nil
	}
	return f.statusBase, nil
}

func (f fakeDeps) AnnotateExtendedStatus(_ context.Context, items []worktree.Worktree, baseBranch string) error {
	if f.annotatedBase != nil {
		*f.annotatedBase = baseBranch
	}
	// Tests set fields directly on worktree items, so this is a no-op
	return nil
}

func (f fakeDeps) PreviewRemoval(_ context.Context, item worktree.Worktree, _ string) (git.RemovalPreview, error) {
	if f.previewErr != nil {
		return git.RemovalPreview{}, f.previewErr
	}
	if got, ok := f.previews[item.Path]; ok {
		return got, nil
	}
	return git.RemovalPreview{}, nil
}

func (f fakeDeps) RemoveWorktree(_ context.Context, item worktree.Worktree, opts git.RemoveOptions) (git.RemoveResult, error) {
	if f.removed != nil {
		f.removed.item = item
		f.removed.opts = opts
	}
	if f.removedCalls != nil {
		*f.removedCalls = append(*f.removedCalls, removeCall{item: item, opts: opts})
	}
	if f.removeErr != nil {
		return git.RemoveResult{}, f.removeErr
	}
	if err := f.removeErrs[item.Path]; err != nil {
		return git.RemoveResult{}, err
	}
	if f.removeResult.WorktreePath != "" || f.removeResult.Branch != "" {
		return f.removeResult, nil
	}
	return git.RemoveResult{
		WorktreePath:    item.Path,
		Branch:          item.BranchLabel,
		BaseBranch:      opts.BaseBranch,
		RemovedWorktree: true,
		DeletedBranch:   item.BranchRef != "",
	}, nil
}

func (f fakeDeps) ReviewDetails(_ context.Context, item worktree.Worktree, _ string) (git.WorktreeReview, error) {
	return f.reviews[item.Path], nil
}

func (f fakeDeps) LastCommitSubject(_ context.Context, worktreePath string) (string, error) {
	if f.lastCommitSubjects == nil {
		return "", nil
	}
	return f.lastCommitSubjects[worktreePath], nil
}

func (f fakeDeps) DetachedUniqueCommits(_ context.Context, worktreePath, _ string) (int, error) {
	if f.detachedUniqueCommits == nil {
		return 0, nil
	}
	return f.detachedUniqueCommits[worktreePath], nil
}

func TestRunRmCleanupNeverSaysNothingLostForDirtyWorktreeWithoutDetails(t *testing.T) {
	stderr := &bytes.Buffer{}
	deps := cleanupFixtureDeps(&[]removeCall{}) // wip is dirty, but no ReviewDetails are available

	Run(context.Background(), []string{"rm"}, strings.NewReader("n\n2\n\n"), &bytes.Buffer{}, stderr, deps)

	plain := ui.StripAnsi(stderr.String())
	for _, line := range strings.Split(plain, "\n") {
		if strings.Contains(line, ".worktrees/wip") && !strings.Contains(line, "uncommitted changes") {
			t.Fatalf("expected dirty row to warn about uncommitted changes, got %q", line)
		}
	}
	if !strings.Contains(plain, "This loses uncommitted changes.") {
		t.Fatalf("expected confirmation to warn about uncommitted changes, got %q", plain)
	}
}

func TestRunRmCleanupNothingPicksZeroLossRowsButSkipsRecentOnes(t *testing.T) {
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)
	now := time.Now()
	deps.worktrees = append(deps.worktrees,
		worktree.Worktree{Path: "/repo/.worktrees/hot", BranchLabel: "hot", BranchRef: "refs/heads/hot"},
		worktree.Worktree{Path: "/repo/.worktrees/scratch", BranchLabel: "(detached)", IsDetached: true},
	)
	deps.metadata = map[string]map[string]state.WorktreeMetadata{
		"/repo/.git": {"/repo/.worktrees/hot": {LastUsedAt: now.Add(-time.Hour).UnixNano()}},
	}
	deps.previews["/repo/.worktrees/hot"] = git.RemovalPreview{BaseBranch: "main"}
	deps.previews["/repo/.worktrees/scratch"] = git.RemovalPreview{BaseBranch: "main"}
	deps.detachedUniqueCommits = map[string]int{"/repo/.worktrees/scratch": 1}
	deps.reviews["/repo/.worktrees/hot"] = git.WorktreeReview{}
	deps.reviews["/repo/.worktrees/scratch"] = git.WorktreeReview{LocalOnly: []string{"3333333 experiment"}}

	// delete the safe batch, then pick every row that loses nothing
	code := Run(context.Background(), []string{"rm"}, strings.NewReader("y\nnothing\ny\n"), &bytes.Buffer{}, stderr, deps)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", code, stderr.String())
	}
	var removed []string
	for _, call := range removedCalls {
		removed = append(removed, call.item.BranchLabel)
	}
	if strings.Join(removed, ",") != "alpha,beta,open-pr" {
		t.Fatalf("expected only the stale zero-loss row besides the batch, got %v", removed)
	}
	plain := ui.StripAnsi(stderr.String())
	for _, want := range []string{
		"nothing = the 2 that lose nothing",
		"1h ago",
		"Left out 1 active in the last 24h.",
		"Remove 1 worktree? Nothing uncommitted is lost; branches are kept. [y/N] ",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in output, got %q", want, plain)
		}
	}
}

func TestParsePicksAcceptsRanges(t *testing.T) {
	got, problem := parsePicks("1-3, 5 2", 6)
	if problem != "" || fmt.Sprint(got) != "[0 1 2 4]" {
		t.Fatalf("expected [0 1 2 4], got %v (%q)", got, problem)
	}
	if _, problem := parsePicks("4-2", 6); problem == "" {
		t.Fatalf("expected a backwards range to be rejected")
	}
	if _, problem := parsePicks("5-9", 6); problem == "" {
		t.Fatalf("expected an out-of-range end to be rejected")
	}
}

func TestRunRmCleanupNeverOffersTheMainCheckout(t *testing.T) {
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)
	// Shell is in a linked worktree; the main checkout at /repo is not current.
	deps.worktrees[0].IsCurrent = false
	deps.worktrees = append(deps.worktrees, worktree.Worktree{Path: "/repo/.worktrees/here", BranchLabel: "here", BranchRef: "refs/heads/here", IsCurrent: true})
	deps.previews["/repo"] = git.RemovalPreview{BaseBranch: "main", Dirty: true}

	Run(context.Background(), []string{"rm"}, strings.NewReader("n\n\n"), &bytes.Buffer{}, stderr, deps)

	plain := ui.StripAnsi(stderr.String())
	if !strings.Contains(plain, "These 2 need your decision:") {
		t.Fatalf("expected the main checkout left out of the decision list, got %q", plain)
	}
}

func TestRunRmCleanupKeepsFreshBranchOutOfTheBatch(t *testing.T) {
	stderr := &bytes.Buffer{}
	removedCalls := []removeCall{}
	deps := reviewFixtureDeps(&removedCalls)
	deps.worktrees = append(deps.worktrees, worktree.Worktree{Path: "/repo/.worktrees/new", BranchLabel: "new", BranchRef: "refs/heads/new"})
	deps.previews["/repo/.worktrees/new"] = git.RemovalPreview{BaseBranch: "main", BranchMerged: true, DeleteBranch: true, Fresh: true}
	deps.reviews["/repo/.worktrees/new"] = git.WorktreeReview{}

	Run(context.Background(), []string{"rm"}, strings.NewReader("n\n\n"), &bytes.Buffer{}, stderr, deps)

	plain := ui.StripAnsi(stderr.String())
	if !strings.Contains(plain, "2 worktrees are safe to delete.") {
		t.Fatalf("expected the fresh branch left out of the safe batch, got %q", plain)
	}
	var newRow string
	for _, line := range strings.Split(plain, "\n") {
		if strings.Contains(line, ".worktrees/new") {
			newRow = line
		}
	}
	if !strings.Contains(newRow, "no new commits") || !strings.HasSuffix(strings.TrimSpace(newRow), "nothing") {
		t.Fatalf("expected fresh branch listed as 'no new commits' losing nothing, got %q", newRow)
	}
}

func TestDecisionIntroUsesSingularForOne(t *testing.T) {
	if got := decisionIntro(1); got != "This one needs your decision:" {
		t.Fatalf("got %q", got)
	}
	if got := decisionIntro(3); got != "These 3 need your decision:" {
		t.Fatalf("got %q", got)
	}
}
