package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ww/internal/config"
	"ww/internal/git"
	"ww/internal/state"
	"ww/internal/syncignored"
	"ww/internal/tasknote"
	"ww/internal/ui"
	"ww/internal/worktree"
	"ww/shell"
)

// syncIgnoredFn is the function used by runNewPath to sync ignored files into
// a freshly created worktree. It is a package-level variable so tests can
// replace it with a noop (see run_sync_test.go).
var syncIgnoredFn = func(ctx context.Context, mainRoot, target string, opts syncignored.Options) (syncignored.Result, error) {
	return syncignored.Sync(ctx, git.ExecRunner{}, mainRoot, target, opts)
}

// loadSyncConfigFn returns the user's config. Package-level var for the same
// test-override reason as syncIgnoredFn.
var loadSyncConfigFn = func() (config.Config, error) {
	return config.LoadDefault()
}

type Deps interface {
	CurrentRepoKey(ctx context.Context) (string, error)
	ListWorktrees(ctx context.Context) (string, []worktree.Worktree, git.SkippedWorktrees, error)
	PruneWorktrees(ctx context.Context) error
	SelectWorktreeWithFzf(ctx context.Context, items []worktree.Worktree) (worktree.Worktree, error)
	SelectWorktreeWithTUI(in io.Reader, out io.Writer, items []worktree.Worktree) (worktree.Worktree, error)
	CreateWorktree(ctx context.Context, name string) (string, error)
	LoadWorktreeState(ctx context.Context, repoKey string) (map[string]int64, error)
	LoadWorktreeMetadata(ctx context.Context, repoKey string) (map[string]state.WorktreeMetadata, error)
	TouchWorktreeState(ctx context.Context, repoKey, path string) error
	RecordWorktreeState(ctx context.Context, repoKey, path string, meta state.WorktreeMetadata) error
	WorktreeGitPath(ctx context.Context, worktreePath string, rel string) (string, error)
	DefaultBranch(ctx context.Context) (string, error)
	DefaultStatusBase(ctx context.Context) (git.StatusBase, error)
	AnnotateExtendedStatus(ctx context.Context, items []worktree.Worktree, baseBranch string) error
	PreviewRemoval(ctx context.Context, item worktree.Worktree, baseBranch string) (git.RemovalPreview, error)
	RemoveWorktree(ctx context.Context, item worktree.Worktree, opts git.RemoveOptions) (git.RemoveResult, error)
	LastCommitSubject(ctx context.Context, worktreePath string) (string, error)
	ReviewDetails(ctx context.Context, item worktree.Worktree, baseBranch string) (git.WorktreeReview, error)
	DetachedUniqueCommits(ctx context.Context, worktreePath, baseBranch string) (int, error)
}

type appError struct {
	Code     string
	Message  string
	ExitCode int
}

func (e appError) Error() string {
	return e.Message
}

type RealDeps struct{}

var executablePath = os.Executable
var evalSymlinks = filepath.EvalSymlinks

var defaultStateStore struct {
	once  sync.Once
	store *state.Store
	err   error
}

func ensureStore() (*state.Store, error) {
	defaultStateStore.once.Do(func() {
		defaultStateStore.store, defaultStateStore.err = state.NewStore()
	})
	return defaultStateStore.store, defaultStateStore.err
}

func (d RealDeps) ListWorktrees(ctx context.Context) (string, []worktree.Worktree, git.SkippedWorktrees, error) {
	return git.ListWorktrees(ctx, git.ExecRunner{})
}

func (d RealDeps) PruneWorktrees(ctx context.Context) error {
	return git.PruneWorktrees(ctx, git.ExecRunner{})
}

func (d RealDeps) CurrentRepoKey(ctx context.Context) (string, error) {
	return git.CurrentRepoKey(ctx, git.ExecRunner{})
}

func (d RealDeps) SelectWorktreeWithFzf(ctx context.Context, items []worktree.Worktree) (worktree.Worktree, error) {
	return ui.SelectWorktreeWithFzf(ctx, items, ui.ExecRunner{})
}

func (d RealDeps) SelectWorktreeWithTUI(in io.Reader, out io.Writer, items []worktree.Worktree) (worktree.Worktree, error) {
	return ui.SelectWorktreeWithTUI(in, out, items, ui.OSRawMode{})
}

func (d RealDeps) CreateWorktree(ctx context.Context, name string) (string, error) {
	return git.CreateWorktree(ctx, git.ExecRunner{}, name)
}

func (d RealDeps) LoadWorktreeState(_ context.Context, repoKey string) (map[string]int64, error) {
	store, err := ensureStore()
	if err != nil {
		return nil, err
	}
	return store.Load(repoKey)
}

func (d RealDeps) LoadWorktreeMetadata(_ context.Context, repoKey string) (map[string]state.WorktreeMetadata, error) {
	store, err := ensureStore()
	if err != nil {
		return nil, err
	}
	return store.LoadMetadata(repoKey)
}

func (d RealDeps) TouchWorktreeState(_ context.Context, repoKey, path string) error {
	store, err := ensureStore()
	if err != nil {
		return err
	}
	return store.Touch(repoKey, path)
}

func (d RealDeps) RecordWorktreeState(_ context.Context, repoKey, path string, meta state.WorktreeMetadata) error {
	store, err := ensureStore()
	if err != nil {
		return err
	}
	return store.RecordWorktree(repoKey, path, meta)
}

func (d RealDeps) WorktreeGitPath(ctx context.Context, worktreePath string, rel string) (string, error) {
	return git.WorktreeGitPath(ctx, git.ExecRunner{}, worktreePath, rel)
}

func (d RealDeps) DefaultBranch(ctx context.Context) (string, error) {
	return git.DefaultBranch(ctx, git.ExecRunner{})
}

func (d RealDeps) DefaultStatusBase(ctx context.Context) (git.StatusBase, error) {
	return git.DefaultStatusBase(ctx, git.ExecRunner{})
}

func (d RealDeps) AnnotateExtendedStatus(ctx context.Context, items []worktree.Worktree, baseBranch string) error {
	return git.AnnotateExtendedStatus(ctx, git.ExecRunner{}, items, baseBranch)
}

func (d RealDeps) PreviewRemoval(ctx context.Context, item worktree.Worktree, baseBranch string) (git.RemovalPreview, error) {
	return git.PreviewRemoval(ctx, git.ExecRunner{}, item, baseBranch)
}

func (d RealDeps) RemoveWorktree(ctx context.Context, item worktree.Worktree, opts git.RemoveOptions) (git.RemoveResult, error) {
	return git.RemoveWorktree(ctx, git.ExecRunner{}, item, opts)
}

func (d RealDeps) ReviewDetails(ctx context.Context, item worktree.Worktree, _ string) (git.WorktreeReview, error) {
	return git.ReviewDetails(ctx, git.ExecRunner{}, item.Path, item.BranchRef == "")
}

func (d RealDeps) LastCommitSubject(ctx context.Context, worktreePath string) (string, error) {
	return git.LastCommitSubject(ctx, git.ExecRunner{}, worktreePath)
}

func (d RealDeps) DetachedUniqueCommits(ctx context.Context, worktreePath, baseBranch string) (int, error) {
	return git.DetachedUniqueCommits(ctx, git.ExecRunner{}, worktreePath, baseBranch)
}

func Run(ctx context.Context, args []string, in io.Reader, out io.Writer, errOut io.Writer, deps Deps) int {
	if deps == nil {
		deps = &RealDeps{}
	}

	if len(args) == 0 {
		return runSwitchPath(ctx, args, in, out, errOut, deps)
	}

	switch args[0] {
	case "--help", "-h", "help":
		printHelperHelp(out)
		return 0
	case "init":
		return runInit(args[1:], out, errOut)
	case "switch-path":
		return runSwitchPath(ctx, args[1:], in, out, errOut, deps)
	case "new-path":
		return runNewPath(ctx, args[1:], out, errOut, deps)
	case "list":
		return runList(ctx, args[1:], out, errOut, deps)
	case "gc":
		return runGC(ctx, args[1:], out, errOut, deps)
	case "rm":
		return runRemove(ctx, args[1:], in, out, errOut, deps)
	case "version":
		return runVersion(args[1:], out, errOut)
	case "mcp":
		return runMCP(ctx, args[1:], errOut, deps)
	default:
		return runSwitchPath(ctx, args, in, out, errOut, deps)
	}
}

// runMCP dispatches `ww-helper mcp <subcommand>`. Currently the only
// supported subcommand is `serve`. The whole MCP server lives in package
// internal/mcp; this function is the thin CLI entrypoint.
//
// stdout is reserved for the MCP JSON-RPC transport; only errOut receives
// human-readable diagnostics. We never call writeJSONSuccess/writeCommandError
// here because those write to stdout — and even outside an active server
// session, an MCP-aware caller should still be able to invoke
// `ww-helper mcp` defensively without seeing stray JSON envelopes.
func runMCP(ctx context.Context, args []string, errOut io.Writer, deps Deps) int {
	if len(args) != 1 || args[0] != "serve" {
		fmt.Fprintln(errOut, "usage: ww-helper mcp serve")
		return 2
	}
	if MCPServe == nil {
		fmt.Fprintln(errOut, "mcp serve: server is not wired in this binary")
		return 1
	}
	if err := MCPServe(ctx, deps, binaryVersion, errOut); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

// MCPServe is the entry point for the MCP server. It is set by
// cmd/ww-helper/main.go at startup to break the import cycle:
// internal/mcp depends on internal/app for ListData/NewPathData/etc.,
// so internal/app cannot import internal/mcp directly.
//
// The variable stays nil in test binaries and tools that don't link the
// MCP server; runMCP guards against that case explicitly.
var MCPServe func(ctx context.Context, deps Deps, binaryVersion string, errOut io.Writer) error

func runVersion(args []string, out io.Writer, errOut io.Writer) int {
	jsonMode := false
	for _, arg := range args {
		switch arg {
		case "--json":
			jsonMode = true
		default:
			return writeCommandError("version", out, errOut, jsonMode, appError{
				Code:     "input.invalid_argument",
				Message:  fmt.Sprintf("unknown option: %s", arg),
				ExitCode: 2,
			})
		}
	}

	if jsonMode {
		return writeJSONSuccess(out, "version", VersionData())
	}

	fmt.Fprintf(out, "ww-helper %s (protocol %s)\n", humanVersionLabel(), protocolVersion)
	return 0
}

func humanVersionLabel() string {
	label := binaryVersion
	commit, dirty := buildMetadata()
	if label == "dev" && commit != "" {
		label += "+" + commit
	}
	if dirty {
		label += "-dirty"
	}
	return label
}

func runInit(args []string, out io.Writer, errOut io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(errOut, "usage: ww-helper init <zsh|bash>")
		return 2
	}

	switch args[0] {
	case "zsh", "bash":
	default:
		fmt.Fprintf(errOut, "unsupported shell: %q\n", args[0])
		return 2
	}

	helperPath, err := resolveHelperPath()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}

	fmt.Fprintf(out, "WW_HELPER_BIN=%s\n", shellQuote(helperPath))
	fmt.Fprint(out, shell.Script)
	return 0
}

// annotateExtendedStatusBestEffort calls AnnotateExtendedStatus if DefaultStatusBase
// can be resolved. Errors are swallowed — if git commands fail, the list shows
// with basic info only.
func annotateExtendedStatusBestEffort(ctx context.Context, deps Deps, items []worktree.Worktree) string {
	statusBase, err := deps.DefaultStatusBase(ctx)
	if err != nil || statusBase.Ref == "" {
		return ""
	}
	_ = deps.AnnotateExtendedStatus(ctx, items, statusBase.Ref)
	label := statusBase.Ref
	if label == "origin/HEAD" {
		if branch, err := deps.DefaultBranch(ctx); err == nil && branch != "" {
			label = "origin/" + branch
		}
	}
	for i := range items {
		items[i].BaseLabel = label
	}
	return statusBase.Ref
}

func decorateDetachedWorktreesForSelection(ctx context.Context, deps Deps, items []worktree.Worktree, baseBranch string) {
	for i := range items {
		if detached, ok := listDetachedPresentation(ctx, deps, items[i], baseBranch); ok {
			items[i] = worktreeWithDetachedPresentation(items[i], detached)
		}
	}
}

func runSwitchPath(ctx context.Context, args []string, in io.Reader, out io.Writer, errOut io.Writer, deps Deps) int {
	if len(args) > 0 && args[0] == "--fzf" {
		if len(args) > 1 {
			fmt.Fprintf(errOut, "unexpected extra arguments: %s\n", strings.Join(args[1:], " "))
			return 2
		}

		repoKey, items, _, _, warn, err := orderedWorktrees(ctx, deps)
		if err != nil {
			return writeWorktreeError(errOut, err)
		}
		warnStateIssue(errOut, warn)

		baseBranch := annotateExtendedStatusBestEffort(ctx, deps, items)
		decorateDetachedWorktreesForSelection(ctx, deps, items, baseBranch)

		selected, err := deps.SelectWorktreeWithFzf(ctx, items)
		if err != nil {
			switch {
			case errors.Is(err, ui.ErrFzfNotInstalled):
				fmt.Fprintln(errOut, "fzf is not installed")
				return 3
			case errors.Is(err, ui.ErrSelectionCanceled):
				return 130
			default:
				fmt.Fprintln(errOut, err)
				return 1
			}
		}

		fmt.Fprintln(out, selected.Path)
		warnStateIssue(errOut, touchWorktreeStateBestEffort(ctx, deps, repoKey, selected.Path))
		return 0
	}

	if len(args) == 0 {
		repoKey, items, _, _, warn, err := orderedWorktrees(ctx, deps)
		if err != nil {
			return writeWorktreeError(errOut, err)
		}
		warnStateIssue(errOut, warn)

		baseBranch := annotateExtendedStatusBestEffort(ctx, deps, items)
		decorateDetachedWorktreesForSelection(ctx, deps, items, baseBranch)

		selected, err := selectInteractiveWorktree(ctx, in, errOut, items, deps, false)
		if err != nil {
			return writeSelectionError(errOut, err)
		}
		fmt.Fprintln(out, selected.Path)
		warnStateIssue(errOut, touchWorktreeStateBestEffort(ctx, deps, repoKey, selected.Path))
		return 0
	}

	if len(args) > 1 {
		fmt.Fprintf(errOut, "unexpected extra arguments: %s\n", strings.Join(args[1:], " "))
		return 2
	}

	repoKey, items, _, _, warn, err := orderedWorktrees(ctx, deps)
	if err != nil {
		return writeWorktreeError(errOut, err)
	}
	warnStateIssue(errOut, warn)

	index, err := strconv.Atoi(args[0])
	if err == nil {
		if index <= 0 {
			fmt.Fprintf(errOut, "invalid worktree index: %q\n", args[0])
			return 2
		}
		selected, ok := selectByIndex(items, index)
		if !ok {
			fmt.Fprintf(errOut, "worktree index %d out of range\n", index)
			return 2
		}

		fmt.Fprintln(out, selected.Path)
		warnStateIssue(errOut, touchWorktreeStateBestEffort(ctx, deps, repoKey, selected.Path))
		return 0
	}

	selected, err := worktree.Match(items, args[0])
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}

	fmt.Fprintln(out, selected.Path)
	warnStateIssue(errOut, touchWorktreeStateBestEffort(ctx, deps, repoKey, selected.Path))
	return 0
}

type listConfig struct {
	json    bool
	verbose bool
	help    bool
}

type listEntry struct {
	item worktree.Worktree
	meta state.WorktreeMetadata
}

func runList(ctx context.Context, args []string, out io.Writer, errOut io.Writer, deps Deps) int {
	cfg, err := parseListArgs(args)
	if err != nil {
		return writeCommandError("list", out, errOut, cfg.json, err)
	}
	if cfg.help {
		printListHelp(out)
		return 0
	}

	if cfg.json {
		views, _, err := ListData(ctx, deps, ListOptions{})
		if err != nil {
			return writeCommandError("list", out, errOut, cfg.json, err)
		}
		// `views` may be nil when the empty case fires below; `[]` envelope is
		// preserved exactly, including its protocol shape.
		if views == nil {
			views = []WorktreeView{}
		}
		return writeJSONSuccess(out, "list", views)
	}

	// Human path: keep the existing rendering, including verbose detail and
	// state-load warnings.
	repoKey, items, metadata, skipped, warn, err := orderedWorktrees(ctx, deps)
	if err != nil {
		return writeCommandError("list", out, errOut, cfg.json, err)
	}
	warnSkippedWorktrees(errOut, repoKey, skipped, true)
	warnStateIssue(errOut, warn)

	statusBaseRef := annotateExtendedStatusForList(ctx, deps, items)
	displayRoot := mainWorktreeRootFromRepoKey(repoKey)

	entries := decorateListEntries(items, metadata)
	if len(entries) == 0 {
		return writeCommandError("list", out, errOut, cfg.json, appError{
			Code:     "worktree.not_found",
			Message:  "no worktrees available",
			ExitCode: 1,
		})
	}

	tableEntries := make([]ui.ListTableEntry, 0, len(entries))
	for _, entry := range entries {
		tableEntries = append(tableEntries, listTableEntry(ctx, deps, entry, cfg.verbose, statusBaseRef, displayRoot))
	}
	fmt.Fprintln(out, ui.FormatListTableWithOptions(tableEntries, ui.ListTableOptions{
		ShowEmptyOptionalColumns: cfg.verbose,
	}))

	worktrees := make([]worktree.Worktree, 0, len(entries))
	for _, entry := range entries {
		worktrees = append(worktrees, entry.item)
	}
	fmt.Fprintln(out, ui.FormatSummary(worktrees))
	return 0
}

func annotateExtendedStatusForList(ctx context.Context, deps Deps, items []worktree.Worktree) string {
	statusBase, err := deps.DefaultStatusBase(ctx)
	if err != nil || statusBase.Ref == "" {
		return ""
	}
	_ = deps.AnnotateExtendedStatus(ctx, items, statusBase.Ref)
	return statusBase.Ref
}

func listTableEntry(ctx context.Context, deps Deps, entry listEntry, verbose bool, statusBaseRef string, displayRoot string) ui.ListTableEntry {
	item := entry.item
	if !verbose {
		item.Path = listDisplayPath(item.Path, displayRoot)
	}
	parts := make([]string, 0, 2)
	status := ""
	if detached, ok := listDetachedPresentation(ctx, deps, entry.item, statusBaseRef); ok {
		item = worktreeWithDetachedPresentation(item, detached)
		status = detached.status
		if detached.detail != "" {
			parts = append(parts, detached.detail)
		}
	}
	if verboseDetail := listVerboseDetail(ctx, deps, entry, verbose, statusBaseRef); verboseDetail != "" {
		parts = append(parts, verboseDetail)
	}
	return ui.ListTableEntry{
		Worktree: item,
		Status:   status,
		Detail:   strings.Join(parts, "\n"),
	}
}

func listDisplayPath(path string, displayRoot string) string {
	if path == "" {
		return ""
	}

	cleanPath := filepath.Clean(path)
	if displayRoot != "" {
		if rel, ok := relativePathWithin(filepath.Clean(displayRoot), cleanPath); ok {
			return rel
		}
	}

	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if rel, ok := relativePathWithin(filepath.Clean(home), cleanPath); ok {
			if rel == "." {
				return "~"
			}
			return filepath.Join("~", rel)
		}
	}

	return path
}

func relativePathWithin(root string, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", false
	}
	if rel == "." {
		return ".", true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", false
	}
	return rel, true
}

func worktreeWithDetachedPresentation(item worktree.Worktree, detached detachedListPresentation) worktree.Worktree {
	item.BranchLabel = detached.branch
	item.StatusLabel = detached.status
	return item
}

type detachedListPresentation struct {
	branch string
	status string
	detail string
}

func listDetachedPresentation(ctx context.Context, deps Deps, item worktree.Worktree, baseBranch string) (detachedListPresentation, bool) {
	if !item.IsDetached || baseBranch == "" {
		return detachedListPresentation{}, false
	}

	uniqueCommits, err := deps.DetachedUniqueCommits(ctx, item.Path, baseBranch)
	if err != nil {
		return detachedListPresentation{}, false
	}

	hasLocalChanges := item.IsDirty || item.Staged+item.Unstaged+item.Untracked > 0
	if uniqueCommits == 0 {
		presentation := detachedListPresentation{branch: "temporary", status: "[IDLE]"}
		if hasLocalChanges {
			presentation.status = ""
			presentation.detail = "local changes"
		}
		return presentation, true
	}

	summary := fmt.Sprintf("%d commits", uniqueCommits)
	if uniqueCommits == 1 {
		summary = "1 commit"
	}
	if hasLocalChanges {
		summary += " + local changes"
	}

	subject, err := deps.LastCommitSubject(ctx, item.Path)
	if err != nil || subject == "" {
		return detachedListPresentation{branch: "unbranched", detail: summary}, true
	}
	return detachedListPresentation{branch: "unbranched", detail: summary + "\nlast commit: " + subject}, true
}

func listVerboseDetail(ctx context.Context, deps Deps, entry listEntry, verbose bool, statusBaseRef string) string {
	if !verbose {
		return ""
	}

	parts := make([]string, 0, 5)
	if statusBaseRef != "" {
		parts = append(parts, "status_base_ref="+statusBaseRef)
	}
	if entry.meta.Label != "" {
		parts = append(parts, "label="+entry.meta.Label)
		note, err := readTaskNote(ctx, deps, entry.item.Path, entry.meta.Label)
		if err == nil && note.Intent != "" {
			parts = append(parts, "intent="+note.Intent)
		}
	}
	if entry.meta.TTL != "" {
		parts = append(parts, "ttl="+entry.meta.TTL)
	}
	if entry.meta.LastUsedAt != 0 {
		parts = append(parts, fmt.Sprintf("last_used_at=%d", entry.meta.LastUsedAt))
	}
	return strings.Join(parts, "  ")
}

type newPathConfig struct {
	json       bool
	name       string
	label      string
	ttl        string
	message    string
	noSync     bool
	syncDryRun bool
}

func runNewPath(ctx context.Context, args []string, out io.Writer, errOut io.Writer, deps Deps) int {
	cfg, err := parseNewPathArgs(args)
	if err != nil {
		return writeCommandError("new-path", out, errOut, cfg.json, err)
	}

	if cfg.json {
		result, warnings, err := NewPathData(ctx, deps, NewPathOptions{
			Name:       cfg.name,
			Label:      cfg.label,
			TTL:        cfg.ttl,
			Message:    cfg.message,
			Sync:       !cfg.noSync,
			SyncDryRun: cfg.syncDryRun,
		})
		if err != nil {
			return writeCommandError("new-path", out, errOut, cfg.json, err)
		}
		return writeJSONSuccess(out, "new-path", result, warnings...)
	}

	repoKey, err := deps.CurrentRepoKey(ctx)
	if err != nil {
		return writeCommandError("new-path", out, errOut, cfg.json, err)
	}

	path, err := deps.CreateWorktree(ctx, cfg.name)
	if err != nil {
		return writeCommandError("new-path", out, errOut, cfg.json, err)
	}

	meta := state.WorktreeMetadata{
		CreatedAt: time.Now().UnixNano(),
		Label:     cfg.label,
		TTL:       cfg.ttl,
	}
	createdAt := time.Unix(0, meta.CreatedAt).UTC()

	fmt.Fprintln(out, path)
	warnStateIssue(errOut, recordWorktreeStateBestEffort(ctx, deps, repoKey, path, meta))
	warnStateIssue(errOut, createTaskNoteIfLabeled(ctx, deps, path, cfg.name, cfg.label, cfg.message, createdAt))
	warnStateIssue(errOut, touchWorktreeStateBestEffort(ctx, deps, repoKey, path))
	runSyncIgnored(ctx, errOut, repoKey, path, cfg)
	return 0
}

// runSyncIgnored copies git-ignored files from the main worktree into the
// freshly created one. It is best-effort: every error is downgraded to a
// warning on stderr so `ww new` always reports success if the worktree itself
// was created.
//
// Called only on the non-JSON success path; JSON callers (machines) don't
// need this implicit behaviour and can manage sync themselves.
func runSyncIgnored(ctx context.Context, errOut io.Writer, repoKey, newPath string, cfg newPathConfig) {
	if cfg.noSync {
		return
	}

	mainRoot := mainWorktreeRootFromRepoKey(repoKey)
	if mainRoot == "" || mainRoot == newPath {
		return
	}

	userCfg, cfgErr := loadSyncConfigFn()
	if cfgErr != nil {
		fmt.Fprintf(errOut, "warning: sync: %v\n", cfgErr)
		// Fall through with defaults.
	}

	if !userCfg.Sync.SyncEnabled() {
		return
	}

	opts := syncignored.Options{
		Enabled:   true,
		Blacklist: userCfg.Sync.EffectiveBlacklist(syncignored.DefaultBlacklist),
		DryRun:    cfg.syncDryRun,
	}
	if v := userCfg.Sync.EffectiveMaxFileSize(); v > 0 {
		opts.MaxFileSize = v
	}

	res, err := syncIgnoredFn(ctx, mainRoot, newPath, opts)
	if err != nil {
		fmt.Fprintf(errOut, "warning: sync: %v\n", err)
		return
	}

	printSyncResult(errOut, res)
}

// mainWorktreeRootFromRepoKey extracts the main worktree's root directory
// from a git "repo key" (which is the absolute path to the .git directory or
// gitfile). Returns "" if the shape is unexpected.
func mainWorktreeRootFromRepoKey(repoKey string) string {
	if repoKey == "" {
		return ""
	}
	if filepath.Base(repoKey) == ".git" {
		return filepath.Dir(repoKey)
	}
	return ""
}

// printSyncResult writes a short human-readable summary of what was (or would
// be) copied. Silent when nothing interesting happened.
func printSyncResult(errOut io.Writer, res syncignored.Result) {
	if len(res.Copied) == 0 && len(res.Skipped) == 0 {
		return
	}
	prefix := "synced"
	if res.DryRun {
		prefix = "[dry-run] would sync"
	}
	if len(res.Copied) > 0 {
		preview := res.Copied
		const maxPreview = 5
		if len(preview) > maxPreview {
			preview = preview[:maxPreview]
			fmt.Fprintf(errOut, "%s %d ignored files (%s, ...)\n",
				prefix, len(res.Copied), strings.Join(preview, ", "))
		} else {
			fmt.Fprintf(errOut, "%s %d ignored files (%s)\n",
				prefix, len(res.Copied), strings.Join(preview, ", "))
		}
	}
	if res.DryRun {
		for _, s := range res.Skipped {
			switch s.Reason {
			case syncignored.SkipTooLarge:
				fmt.Fprintf(errOut, "[dry-run] skip %s (%d bytes, exceeds max_file_size)\n", s.Path, s.Size)
			case syncignored.SkipBlacklisted:
				fmt.Fprintf(errOut, "[dry-run] skip %s (blacklisted)\n", s.Path)
			}
		}
	}
}

func createTaskNoteIfLabeled(ctx context.Context, deps Deps, worktreePath, branch, label, message string, createdAt time.Time) error {
	if label == "" {
		return nil
	}

	notePath, err := deps.WorktreeGitPath(ctx, worktreePath, "ww/task-note.md")
	if err != nil {
		return fmt.Errorf("task note skipped: %w", err)
	}

	note := tasknote.Note{
		TaskLabel: label,
		Branch:    branch,
		CreatedAt: createdAt,
		Intent:    message,
		Body:      "Created by ww.",
	}
	if err := tasknote.WriteFile(notePath, note); err != nil {
		return fmt.Errorf("task note skipped: %w", err)
	}
	return nil
}

func readTaskNote(ctx context.Context, deps Deps, worktreePath, label string) (tasknote.Note, error) {
	if label == "" {
		return tasknote.Note{}, fmt.Errorf("task label is required")
	}
	notePath, err := deps.WorktreeGitPath(ctx, worktreePath, "ww/task-note.md")
	if err != nil {
		return tasknote.Note{}, err
	}
	return tasknote.ReadFile(notePath)
}

type gcConfig struct {
	ttlExpired bool
	idle       state.DurationSpec
	idleSet    bool
	merged     bool
	dryRun     bool
	force      bool
	json       bool
	base       string
}

type gcCandidate struct {
	entry        listEntry
	matchedRules []string
	preview      git.RemovalPreview
	hasPreview   bool
}

func runGC(ctx context.Context, args []string, out io.Writer, errOut io.Writer, deps Deps) int {
	cfg, err := parseGCArgs(args)
	if err != nil {
		return writeCommandError("gc", out, errOut, cfg.json, err)
	}

	if !cfg.json {
		// Surface state-load warnings to the human path; the data layer
		// silently handles them otherwise.
		_, _, _, _, warn, _ := orderedWorktrees(ctx, deps)
		warnStateIssue(errOut, warn)
	}

	result, err := GCData(ctx, deps, GCOptions{
		TTLExpired: cfg.ttlExpired,
		IdleSet:    cfg.idleSet,
		Idle:       cfg.idle,
		Merged:     cfg.merged,
		DryRun:     cfg.dryRun,
		Force:      cfg.force,
		Base:       cfg.base,
	})
	if err != nil {
		return writeCommandError("gc", out, errOut, cfg.json, err)
	}

	if cfg.json || cfg.dryRun {
		return writeJSONSuccess(out, "gc", result)
	}
	writeGCHuman(out, result.Items)
	return 0
}

type removeConfig struct {
	force   bool
	json    bool
	cleanup bool
	help    bool
	target  string
}

type removalCandidate struct {
	item          worktree.Worktree
	displayItem   worktree.Worktree
	preview       git.RemovalPreview
	idleTemporary bool
}

func newRemovalCandidate(ctx context.Context, deps Deps, item worktree.Worktree, preview git.RemovalPreview, baseBranch string) removalCandidate {
	candidate := removalCandidate{
		item:        item,
		displayItem: item,
		preview:     preview,
	}
	if detached, ok := listDetachedPresentation(ctx, deps, item, baseBranch); ok {
		candidate.displayItem = worktreeWithDetachedPresentation(item, detached)
		candidate.idleTemporary = detached.branch == "temporary" && detached.status == "[IDLE]" && !preview.Dirty
		if preview.Dirty {
			candidate.displayItem.StatusLabel = ""
		}
	}
	return candidate
}

func runRemove(ctx context.Context, args []string, in io.Reader, out io.Writer, errOut io.Writer, deps Deps) int {
	cfg, err := parseRemoveArgs(args)
	if err != nil {
		return writeCommandError("rm", out, errOut, cfg.json, err)
	}
	if cfg.help {
		printRemoveHelp(out)
		return 0
	}

	if cfg.json {
		result, err := RemoveData(ctx, deps, RemoveOptions{Target: cfg.target, Force: cfg.force})
		if err != nil {
			return writeCommandError("rm", out, errOut, true, err)
		}
		return writeJSONSuccess(out, "rm", result)
	}

	// Without a name, rm cleans up: batch-delete the clearly safe ones, then let the user pick from the rest.
	if cfg.cleanup || cfg.target == "" {
		return runRemoveCleanup(ctx, in, out, errOut, deps)
	}

	// With a name, remove that one worktree after confirmation.
	repoKey, items, _, skipped, warn, err := orderedWorktrees(ctx, deps)
	if err != nil {
		return writeCommandError("rm", out, errOut, cfg.json, err)
	}
	warnSkippedWorktrees(errOut, repoKey, skipped, true)
	warnStateIssue(errOut, warn)

	if selected, matchErr := worktree.Match(items, cfg.target); matchErr == nil && selected.IsCurrent {
		fmt.Fprintln(errOut, "Cannot remove the current worktree. Switch first: ww go <name>")
		return 1
	}

	candidates := filterNonCurrent(items)
	if len(candidates) == 0 {
		return writeCommandError("rm", out, errOut, cfg.json, appError{
			Code:     "worktree.not_found",
			Message:  "no removable worktrees available",
			ExitCode: 1,
		})
	}

	baseBranch, err := deps.DefaultBranch(ctx)
	if err != nil {
		return writeCommandError("rm", out, errOut, cfg.json, err)
	}

	previewed := make([]removalCandidate, 0, len(candidates))
	for _, item := range candidates {
		preview, err := deps.PreviewRemoval(ctx, item, baseBranch)
		if err != nil {
			return writeCommandError("rm", out, errOut, cfg.json, err)
		}
		previewed = append(previewed, newRemovalCandidate(ctx, deps, item, preview, baseBranch))
	}

	reader := bufio.NewReader(in)
	var selected removalCandidate

	selected, err = matchRemovalCandidate(previewed, cfg.target)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}

	label := removalCandidateLabel(selected.displayItem)
	if selected.preview.Dirty && !cfg.force {
		fmt.Fprintf(errOut, "%s has uncommitted changes. Use --force to remove.\n", label)
		return 1
	}

	var prompt string
	if selected.preview.Dirty && cfg.force {
		prompt = fmt.Sprintf("Remove %s? Uncommitted changes will be lost. [y/N] ", label)
	} else {
		prompt = fmt.Sprintf("Remove %s? [y/N] ", label)
	}
	confirmed, err := confirmPrompt(reader, errOut, prompt)
	if err != nil {
		return writeSelectionError(errOut, err)
	}
	if !confirmed {
		return 130
	}

	result, err := deps.RemoveWorktree(ctx, selected.displayItem, git.RemoveOptions{
		BaseBranch: baseBranch,
		Force:      cfg.force,
	})
	if err != nil {
		return writeCommandError("rm", out, errOut, cfg.json, err)
	}

	writeRemoveHuman(out, result)
	return 0
}

// orderedWorktrees returns usable worktrees plus the ones git still lists but ww had to skip.
// Callers decide whether to mention skipped ones: switching stays quiet, list and rm point at fixes.
func orderedWorktrees(ctx context.Context, deps Deps) (string, []worktree.Worktree, map[string]state.WorktreeMetadata, git.SkippedWorktrees, error, error) {
	repoKey, items, skipped, err := deps.ListWorktrees(ctx)
	if err != nil {
		return "", nil, nil, skipped, nil, err
	}
	metadata, err := deps.LoadWorktreeMetadata(ctx, repoKey)
	if err != nil {
		normalized := worktree.Normalize(items)
		return repoKey, normalized, map[string]state.WorktreeMetadata{}, skipped, fmt.Errorf("state load unavailable: %w", err), nil
	}
	for i := range items {
		meta := metadata[items[i].Path]
		items[i].LastUsedAt = meta.LastUsedAt
		if meta.CreatedAt != 0 {
			items[i].CreatedAt = meta.CreatedAt
		}
	}
	return repoKey, worktree.Normalize(items), metadata, skipped, nil, nil
}

// warnSkippedWorktrees tells the user how to fix worktrees ww skipped. Stale records are only
// mentioned when cleanup is not already offering to clear them.
func warnSkippedWorktrees(errOut io.Writer, repoKey string, skipped git.SkippedWorktrees, mentionStale bool) {
	if mentionStale && skipped.Stale > 0 {
		phrase := fmt.Sprintf("%d worktree records point to deleted directories; run 'ww rm --cleanup' to clear them", skipped.Stale)
		if skipped.Stale == 1 {
			phrase = "1 worktree record points to a deleted directory; run 'ww rm --cleanup' to clear it"
		}
		fmt.Fprintln(errOut, "warning: "+phrase)
	}
	root := mainWorktreeRootFromRepoKey(repoKey)
	for _, path := range skipped.Broken {
		fmt.Fprintf(errOut, "warning: skipped %s: its .git link is broken; run 'git -C %s worktree repair %s'\n", path, root, path)
	}
}

func parseRemoveArgs(args []string) (removeConfig, error) {
	var cfg removeConfig
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--force":
			cfg.force = true
		case arg == "--json":
			cfg.json = true
		case arg == "--cleanup":
			cfg.cleanup = true
		case arg == "--help" || arg == "-h" || arg == "help":
			cfg.help = true
		case strings.HasPrefix(arg, "-"):
			return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unknown option: %s", arg), ExitCode: 2}
		default:
			if cfg.target != "" {
				return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unexpected extra arguments: %s", strings.Join(args[i:], " ")), ExitCode: 2}
			}
			cfg.target = arg
		}
	}
	if cfg.cleanup {
		switch {
		case cfg.json:
			return cfg, appError{Code: "input.invalid_argument", Message: "--cleanup is only available for human-readable rm", ExitCode: 2}
		case cfg.force:
			return cfg, appError{Code: "input.invalid_argument", Message: "--cleanup cannot be combined with --force", ExitCode: 2}
		case cfg.target != "":
			return cfg, appError{Code: "input.invalid_argument", Message: "--cleanup cannot be combined with a target", ExitCode: 2}
		}
	}
	if cfg.force && cfg.target == "" && !cfg.json && !cfg.help {
		return cfg, appError{Code: "input.invalid_argument", Message: "--force needs a worktree name: ww rm --force <name>", ExitCode: 2}
	}
	if cfg.help && (cfg.json || cfg.force || cfg.cleanup || cfg.target != "") {
		return cfg, appError{Code: "input.invalid_argument", Message: "rm help cannot be combined with other arguments", ExitCode: 2}
	}
	return cfg, nil
}

func filterNonCurrent(items []worktree.Worktree) []worktree.Worktree {
	out := make([]worktree.Worktree, 0, len(items))
	for _, item := range items {
		if item.IsCurrent {
			continue
		}
		out = append(out, item)
	}
	return out
}

func parseListArgs(args []string) (listConfig, error) {
	var cfg listConfig
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--json":
			cfg.json = true
		case arg == "--verbose":
			cfg.verbose = true
		case arg == "--help" || arg == "-h" || arg == "help":
			cfg.help = true
		case strings.HasPrefix(arg, "-"):
			return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unknown option: %s", arg), ExitCode: 2}
		default:
			return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unexpected extra arguments: %s", strings.Join(args[i:], " ")), ExitCode: 2}
		}
	}
	if cfg.help && (cfg.json || cfg.verbose) {
		return cfg, appError{Code: "input.invalid_argument", Message: "list help cannot be combined with other arguments", ExitCode: 2}
	}
	return cfg, nil
}

func parseNewPathArgs(args []string) (newPathConfig, error) {
	var cfg newPathConfig
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--json":
			cfg.json = true
		case arg == "--label":
			if i+1 >= len(args) {
				return cfg, appError{Code: "input.invalid_argument", Message: "missing value for --label", ExitCode: 2}
			}
			i++
			cfg.label = strings.TrimSpace(args[i])
			if cfg.label == "" {
				return cfg, appError{Code: "input.invalid_argument", Message: "label cannot be empty", ExitCode: 2}
			}
		case strings.HasPrefix(arg, "--label="):
			cfg.label = strings.TrimSpace(strings.TrimPrefix(arg, "--label="))
			if cfg.label == "" {
				return cfg, appError{Code: "input.invalid_argument", Message: "label cannot be empty", ExitCode: 2}
			}
		case arg == "--message" || arg == "-m":
			if i+1 >= len(args) {
				return cfg, appError{Code: "input.invalid_argument", Message: "missing value for --message", ExitCode: 2}
			}
			i++
			cfg.message = strings.TrimSpace(args[i])
		case strings.HasPrefix(arg, "--message="):
			cfg.message = strings.TrimSpace(strings.TrimPrefix(arg, "--message="))
		case arg == "--ttl":
			if i+1 >= len(args) {
				return cfg, appError{Code: "input.invalid_argument", Message: "missing value for --ttl", ExitCode: 2}
			}
			i++
			spec, err := state.ParseHumanDuration(args[i])
			if err != nil {
				return cfg, appError{Code: "input.invalid_duration", Message: err.Error(), ExitCode: 2}
			}
			cfg.ttl = spec.String()
		case strings.HasPrefix(arg, "--ttl="):
			spec, err := state.ParseHumanDuration(strings.TrimPrefix(arg, "--ttl="))
			if err != nil {
				return cfg, appError{Code: "input.invalid_duration", Message: err.Error(), ExitCode: 2}
			}
			cfg.ttl = spec.String()
		case arg == "--no-sync":
			cfg.noSync = true
		case arg == "--sync-dry-run":
			cfg.syncDryRun = true
		case strings.HasPrefix(arg, "-"):
			return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unknown option: %s", arg), ExitCode: 2}
		default:
			if cfg.name != "" {
				return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unexpected extra arguments: %s", strings.Join(args[i:], " ")), ExitCode: 2}
			}
			cfg.name = arg
		}
	}
	if cfg.name == "" {
		return cfg, appError{Code: "input.invalid_argument", Message: "missing worktree name", ExitCode: 2}
	}
	return cfg, nil
}

func parseGCArgs(args []string) (gcConfig, error) {
	var cfg gcConfig
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--ttl-expired":
			cfg.ttlExpired = true
		case arg == "--merged":
			cfg.merged = true
		case arg == "--dry-run":
			cfg.dryRun = true
		case arg == "--force":
			cfg.force = true
		case arg == "--json":
			cfg.json = true
		case arg == "--idle":
			if i+1 >= len(args) {
				return cfg, appError{Code: "input.invalid_argument", Message: "missing value for --idle", ExitCode: 2}
			}
			i++
			spec, err := state.ParseHumanDuration(args[i])
			if err != nil {
				return cfg, appError{Code: "input.invalid_duration", Message: err.Error(), ExitCode: 2}
			}
			cfg.idle = spec
			cfg.idleSet = true
		case strings.HasPrefix(arg, "--idle="):
			spec, err := state.ParseHumanDuration(strings.TrimPrefix(arg, "--idle="))
			if err != nil {
				return cfg, appError{Code: "input.invalid_duration", Message: err.Error(), ExitCode: 2}
			}
			cfg.idle = spec
			cfg.idleSet = true
		case arg == "--base":
			if i+1 >= len(args) {
				return cfg, appError{Code: "input.invalid_argument", Message: "missing value for --base", ExitCode: 2}
			}
			i++
			cfg.base = args[i]
		case strings.HasPrefix(arg, "--base="):
			cfg.base = strings.TrimPrefix(arg, "--base=")
		case strings.HasPrefix(arg, "-"):
			return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unknown option: %s", arg), ExitCode: 2}
		default:
			return cfg, appError{Code: "input.invalid_argument", Message: fmt.Sprintf("unexpected extra arguments: %s", strings.Join(args[i:], " ")), ExitCode: 2}
		}
	}

	if !cfg.ttlExpired && !cfg.idleSet && !cfg.merged {
		return cfg, appError{Code: "input.missing_selector", Message: "at least one gc rule is required", ExitCode: 2}
	}
	return cfg, nil
}

func ttlExpired(meta state.WorktreeMetadata, now time.Time) bool {
	if meta.CreatedAt == 0 || meta.TTL == "" {
		return false
	}
	spec, err := state.ParseHumanDuration(meta.TTL)
	if err != nil {
		return false
	}
	return !time.Unix(0, meta.CreatedAt).Add(spec.Value).After(now)
}

func idleExpired(meta state.WorktreeMetadata, spec state.DurationSpec, now time.Time) bool {
	if meta.LastUsedAt == 0 {
		return false
	}
	return now.Sub(time.Unix(0, meta.LastUsedAt)) >= spec.Value
}

func decorateListEntries(items []worktree.Worktree, metadata map[string]state.WorktreeMetadata) []listEntry {
	entries := make([]listEntry, 0, len(items))
	for _, item := range items {
		meta := metadata[item.Path]
		if meta.CreatedAt == 0 {
			meta.CreatedAt = item.CreatedAt
		}
		if meta.LastUsedAt == 0 {
			meta.LastUsedAt = item.LastUsedAt
		}
		entries = append(entries, listEntry{item: item, meta: meta})
	}
	return entries
}

func writeGCHuman(out io.Writer, results []GCItem) {
	for _, item := range results {
		switch item.Action {
		case "removed":
			fmt.Fprintf(out, "removed %s\n", item.Path)
		case "skipped":
			fmt.Fprintf(out, "skipped %s (%s)\n", item.Path, item.Reason)
		}
	}
}

func selectRemovalCandidateNonInteractive(allItems []worktree.Worktree, candidates []removalCandidate, target string) (removalCandidate, error) {
	if target == "" {
		if len(candidates) == 1 {
			return candidates[0], nil
		}
		return removalCandidate{}, appError{
			Code:     "worktree.ambiguous_match",
			Message:  "must specify a target when multiple removable worktrees exist",
			ExitCode: 2,
		}
	}

	if selected, err := worktree.Match(allItems, target); err == nil && selected.IsCurrent {
		return removalCandidate{}, appError{
			Code:     "worktree.remove_current",
			Message:  "cannot remove the active worktree",
			ExitCode: 1,
		}
	}

	return matchRemovalCandidate(candidates, target)
}

func matchRemovalCandidate(candidates []removalCandidate, target string) (removalCandidate, error) {
	items := make([]worktree.Worktree, 0, len(candidates))
	byPath := make(map[string]removalCandidate, len(candidates))
	for _, candidate := range candidates {
		items = append(items, candidate.item)
		byPath[candidate.item.Path] = candidate
	}
	selected, err := worktree.Match(items, target)
	if err != nil {
		return removalCandidate{}, err
	}
	return byPath[selected.Path], nil
}

func runRemoveCleanup(ctx context.Context, in io.Reader, out io.Writer, errOut io.Writer, deps Deps) int {
	repoKey, items, _, skipped, warn, err := orderedWorktrees(ctx, deps)
	if err != nil {
		return writeCommandError("rm", out, errOut, false, err)
	}
	warnStateIssue(errOut, warn)
	warnSkippedWorktrees(errOut, repoKey, skipped, false)

	baseBranch, err := deps.DefaultBranch(ctx)
	if err != nil {
		return writeCommandError("rm", out, errOut, false, err)
	}
	displayRoot := mainWorktreeRootFromRepoKey(repoKey)

	type cleanupCandidate struct {
		removalCandidate
		commitSubject string
	}

	var safe []cleanupCandidate
	var pending []pendingReview
	var review, blocked reasonCounts
	for _, item := range filterNonCurrent(items) {
		if displayRoot != "" && filepath.Clean(item.Path) == filepath.Clean(displayRoot) {
			continue // the main checkout cannot be removed as a worktree
		}
		preview, err := deps.PreviewRemoval(ctx, item, baseBranch)
		if err != nil {
			return writeCommandError("rm", out, errOut, false, err)
		}
		candidate := newRemovalCandidate(ctx, deps, item, preview, baseBranch)
		reason := ""
		switch {
		case preview.Dirty:
			blocked.add("uncommitted changes")
			reason = "has uncommitted changes"
			if preview.BranchMerged && item.BranchRef != "" {
				reason = "merged into " + baseBranch + ", but has uncommitted changes"
			}
		case candidate.idleTemporary:
			safe = append(safe, cleanupCandidate{removalCandidate: candidate})
		case item.BranchRef != "" && item.BranchLabel != baseBranch && preview.BranchMerged:
			subject, _ := deps.LastCommitSubject(ctx, item.Path)
			safe = append(safe, cleanupCandidate{removalCandidate: candidate, commitSubject: subject})
		case item.BranchRef == "":
			reason = "no branch, has own commits"
			review.add(reason)
		case item.BranchLabel == baseBranch:
			reason = "is the base branch"
			review.add(reason)
		default:
			reason = "not merged into " + baseBranch
			review.add(reason)
		}
		if reason != "" {
			pending = append(pending, pendingReview{removalCandidate: candidate, reason: reason})
		}
	}
	reviewCount, blockedCount := review.total(), blocked.total()
	stale := skipped.Stale
	total := len(safe) + stale
	reader := bufio.NewReader(in)

	printLeftovers := func() {
		if reviewCount > 0 {
			fmt.Fprintln(errOut, ui.Yellow(cleanupNeedsReview(reviewCount)+": "+review.String()+"."))
		}
		if blockedCount > 0 {
			fmt.Fprintln(errOut, ui.Red(cleanupBlocked(blockedCount)+": "+blocked.String()+"."))
		}
	}

	failed := 0
	if total == 0 {
		if len(pending) == 0 {
			fmt.Fprintln(errOut, "Nothing to clean up.")
			return 0
		}
		fmt.Fprintln(errOut, ui.Yellow(fmt.Sprintf("No worktrees are clearly safe to delete. These %d need your decision:", len(pending))))
	} else {
		fmt.Fprintln(errOut, ui.Green(cleanupSafeToDelete(total)+"."))
		fmt.Fprintln(errOut, ui.Dim("Safe because: clean files and no work that needs preserving."))
		fmt.Fprintln(errOut)
		for i, candidate := range safe {
			fmt.Fprintf(errOut, "%d. %s", i+1, ui.Bold(removalCandidateLabel(candidate.displayItem)))
			if candidate.idleTemporary {
				fmt.Fprintf(errOut, "  %s", ui.Dim(listDisplayPath(candidate.displayItem.Path, displayRoot)))
			}
			fmt.Fprintln(errOut)
			if candidate.commitSubject != "" {
				fmt.Fprintln(errOut, ui.Dim(fmt.Sprintf("   last commit: %s", candidate.commitSubject)))
			}
			if i != len(safe)-1 {
				fmt.Fprintln(errOut)
			}
		}
		if stale > 0 {
			if len(safe) > 0 {
				fmt.Fprintln(errOut)
			}
			label := "stale record: 1 worktree directory already deleted"
			if stale > 1 {
				label = fmt.Sprintf("stale records: %d worktree directories already deleted", stale)
			}
			fmt.Fprintf(errOut, "%d. %s\n", len(safe)+1, ui.Bold(label))
		}
		if reviewCount > 0 || blockedCount > 0 {
			fmt.Fprintln(errOut)
		}
		printLeftovers()
		fmt.Fprintln(errOut)

		confirmed, err := confirmPrompt(reader, errOut, ui.Bold(cleanupDeletePrompt(total)))
		if err != nil {
			return writeSelectionError(errOut, err)
		}
		if !confirmed && len(pending) == 0 {
			fmt.Fprintln(errOut, "Cancelled. Nothing was removed.")
			return 130
		}
		if !confirmed {
			fmt.Fprintln(errOut, "Skipped the batch.")
			safe, stale = nil, 0
		}

		// Keep going past a failure so one stuck worktree does not block the rest of the batch.
		for _, candidate := range safe {
			result, err := deps.RemoveWorktree(ctx, candidate.displayItem, git.RemoveOptions{BaseBranch: baseBranch})
			if err != nil {
				failed++
				fmt.Fprintln(errOut, ui.Red(fmt.Sprintf("Failed to remove %s: %v", removalCandidateLabel(candidate.displayItem), err)))
				continue
			}
			writeRemoveHuman(out, result)
		}
		if stale > 0 {
			if err := deps.PruneWorktrees(ctx); err != nil {
				failed += stale
				fmt.Fprintln(errOut, ui.Red(fmt.Sprintf("Failed to clear stale worktree records: %v", err)))
			} else if stale == 1 {
				fmt.Fprintln(out, "Cleared 1 stale worktree record")
			} else {
				fmt.Fprintf(out, "Cleared %d stale worktree records\n", stale)
			}
		}
		if failed > 0 {
			fmt.Fprintln(errOut, ui.Red(fmt.Sprintf("Removed %d of %d worktrees; %d failed.", total-failed, total, failed)))
		}
	}

	if total > 0 && len(pending) > 0 {
		fmt.Fprintln(errOut)
		fmt.Fprintln(errOut, ui.Yellow(fmt.Sprintf("These %d need your decision:", len(pending))))
	}
	if reviewCleanupLeftovers(ctx, reader, out, errOut, deps, pending, baseBranch, displayRoot) > 0 {
		failed++
	}
	if failed > 0 {
		return 1
	}
	return 0
}

type pendingReview struct {
	removalCandidate
	reason string
}

const (
	reviewMaxFiles   = 10
	reviewMaxCommits = 5
)

type leftoverRow struct {
	pendingReview
	details git.WorktreeReview
}

// reviewCleanupLeftovers lists the worktrees cleanup would not delete on its own, with what
// removing each would lose, and removes the ones the user picks. It returns the failure count.
func reviewCleanupLeftovers(ctx context.Context, reader *bufio.Reader, out, errOut io.Writer, deps Deps, pending []pendingReview, baseBranch, displayRoot string) int {
	if len(pending) == 0 {
		return 0
	}
	rows := make([]leftoverRow, 0, len(pending))
	for _, p := range pending {
		details, err := deps.ReviewDetails(ctx, p.item, baseBranch)
		if err != nil {
			fmt.Fprintln(errOut, ui.Red(fmt.Sprintf("could not read details for %s: %v", removalCandidateLabel(p.displayItem), err)))
		}
		rows = append(rows, leftoverRow{pendingReview: p, details: details})
	}
	now := time.Now()
	writeLeftoverTable(errOut, rows, baseBranch, displayRoot, now)

	var zeroLoss []int
	for i, row := range rows {
		if leftoverLossText(row) == "" {
			zeroLoss = append(zeroLoss, i)
		}
	}
	hint := "e.g. 1 2, 3-5"
	if n := len(zeroLoss); n == 1 {
		hint += " · nothing = the 1 that loses nothing"
	} else if n > 1 {
		hint += fmt.Sprintf(" · nothing = the %d that lose nothing", n)
	}
	var picks []int
	for {
		answer, err := readAnswer(reader, errOut, ui.Bold(fmt.Sprintf("Remove which? (%s · ?1 details · Enter keeps all) > ", hint)))
		if err != nil || answer == "" || answer == "q" {
			return 0
		}
		if answer == "nothing" && len(zeroLoss) > 0 {
			// Leave out anything touched in the last day: it may still be open in a shell or agent.
			picks = picks[:0]
			recent := 0
			for _, i := range zeroLoss {
				if leftoverActiveAt(rows[i]) > now.Add(-24*time.Hour).UnixNano() {
					recent++
					continue
				}
				picks = append(picks, i)
			}
			if recent > 0 {
				fmt.Fprintf(errOut, "Left out %d active in the last 24h.\n", recent)
			}
			if len(picks) == 0 {
				fmt.Fprintln(errOut, "Nothing left to pick; pick by number instead.")
				continue
			}
			break
		}
		if strings.HasPrefix(answer, "?") {
			n, convErr := strconv.Atoi(strings.TrimSpace(answer[1:]))
			if convErr != nil || n < 1 || n > len(rows) {
				fmt.Fprintf(errOut, "No worktree #%s; pick from 1-%d.\n", strings.TrimSpace(answer[1:]), len(rows))
				continue
			}
			writeLeftoverDetails(errOut, rows[n-1])
			continue
		}
		var problem string
		picks, problem = parsePicks(answer, len(rows))
		if problem != "" {
			fmt.Fprintln(errOut, problem)
			continue
		}
		break
	}

	var changed, added, lostCommits int
	unknownDirty := false
	for _, i := range picks {
		c, a, lc := leftoverLosses(rows[i])
		changed, added, lostCommits = changed+c, added+a, lostCommits+lc
		unknownDirty = unknownDirty || (rows[i].preview.Dirty && c+a == 0)
	}
	text := lossText(changed, added, lostCommits)
	if unknownDirty {
		text = strings.TrimPrefix(text+", uncommitted changes", ", ")
	}
	loss := "Nothing uncommitted is lost."
	for _, i := range picks {
		if rows[i].item.BranchRef != "" {
			loss = "Nothing uncommitted is lost; branches are kept."
			break
		}
	}
	if text != "" {
		loss = "This loses " + text + "."
	}
	noun := "worktrees"
	if len(picks) == 1 {
		noun = "worktree"
	}
	confirmed, err := confirmPrompt(reader, errOut, ui.Bold(fmt.Sprintf("Remove %d %s? %s [y/N] ", len(picks), noun, loss)))
	if err != nil || !confirmed {
		fmt.Fprintln(errOut, "Kept them all.")
		return 0
	}

	failed := 0
	for _, i := range picks {
		row := rows[i]
		force := row.preview.Dirty || len(row.details.Files) > 0
		result, err := deps.RemoveWorktree(ctx, row.displayItem, git.RemoveOptions{BaseBranch: baseBranch, Force: force})
		if err != nil {
			failed++
			fmt.Fprintln(errOut, ui.Red(fmt.Sprintf("Failed to remove %s: %v", removalCandidateLabel(row.displayItem), err)))
			continue
		}
		writeRemoveHuman(out, result)
	}
	return failed
}

func writeLeftoverTable(errOut io.Writer, rows []leftoverRow, baseBranch, displayRoot string, now time.Time) {
	dirs := make([]string, len(rows))
	whys := make([]string, len(rows))
	ages := make([]string, len(rows))
	dirW, whyW, ageW := len("DIRECTORY"), len("WHY KEPT"), len("ACTIVE")
	for i, row := range rows {
		dirs[i] = listDisplayPath(row.displayItem.Path, displayRoot)
		whys[i] = leftoverWhy(row, baseBranch)
		ages[i] = ui.RelativeAge(leftoverActiveAt(row), now)
		dirW, whyW, ageW = max(dirW, len(dirs[i])), max(whyW, len(whys[i])), max(ageW, len(ages[i]))
	}
	fmt.Fprintln(errOut)
	fmt.Fprintln(errOut, ui.Dim(fmt.Sprintf("  %-2s  %-*s  %-*s  %-*s  %s", "#", dirW, "DIRECTORY", whyW, "WHY KEPT", ageW, "ACTIVE", "REMOVING LOSES")))
	for i, row := range rows {
		loss := ui.Green("nothing")
		if text := leftoverLossText(row); text != "" {
			loss = ui.Yellow(text)
		} else if row.item.BranchRef != "" {
			loss = ui.Green("nothing (branch kept)")
		}
		fmt.Fprintf(errOut, "  %-2d  %-*s  %-*s  %s  %s\n", i+1, dirW, dirs[i], whyW, whys[i], ui.PadRight(ui.Dim(ages[i]), ageW), loss)
	}
	fmt.Fprintln(errOut)
}

// leftoverActiveAt is the latest sign of work: a ww visit or the last commit.
func leftoverActiveAt(row leftoverRow) int64 {
	return max(row.item.LastUsedAt, row.details.LastCommitAt)
}

func leftoverWhy(row leftoverRow, baseBranch string) string {
	localOnly, files := len(row.details.LocalOnly), len(row.details.Files)
	var parts []string
	switch {
	case row.item.BranchRef == "" && localOnly > 0:
		parts = append(parts, "no branch, "+pluralize(localOnly, "commit")+" only here")
	case row.item.BranchRef == "":
		parts = append(parts, "no branch")
	case row.item.BranchLabel == baseBranch && localOnly > 0:
		parts = append(parts, "base branch, "+pluralize(localOnly, "commit")+" not pushed")
	case row.item.BranchLabel == baseBranch:
		parts = append(parts, "base branch")
	case row.preview.BranchMerged:
		parts = append(parts, "merged")
	case localOnly > 0:
		parts = append(parts, "not merged, "+pluralize(localOnly, "commit")+" not pushed")
	default:
		parts = append(parts, "not merged, all pushed")
	}
	switch {
	case files > 0:
		parts = append(parts, pluralize(files, "uncommitted file"))
	case row.preview.Dirty:
		parts = append(parts, "uncommitted changes")
	}
	return strings.Join(parts, ", ")
}

// leftoverLosses counts what removal destroys: changed and new files, plus commits on a
// detached HEAD. Commits on a branch survive because removal keeps unmerged branches.
func leftoverLosses(row leftoverRow) (changed, added, commits int) {
	for _, line := range row.details.Files {
		if strings.HasPrefix(line, "??") {
			added++
		} else {
			changed++
		}
	}
	if row.item.BranchRef == "" {
		commits = len(row.details.LocalOnly)
	}
	return changed, added, commits
}

// leftoverLossText describes one row's loss; when git reported dirt but no file list, it says so
// rather than claiming nothing is lost.
func leftoverLossText(row leftoverRow) string {
	text := lossText(leftoverLosses(row))
	if text == "" && row.preview.Dirty {
		return "uncommitted changes"
	}
	return text
}

func lossText(changed, added, commits int) string {
	var parts []string
	switch {
	case changed > 0 && added > 0:
		parts = append(parts, fmt.Sprintf("%d changed, %s", changed, pluralize(added, "new file")))
	case added > 0:
		parts = append(parts, pluralize(added, "new file"))
	case changed > 0:
		parts = append(parts, pluralize(changed, "changed file"))
	}
	if commits > 0 {
		parts = append(parts, pluralize(commits, "commit"))
	}
	return strings.Join(parts, ", ")
}

func writeLeftoverDetails(errOut io.Writer, row leftoverRow) {
	fmt.Fprintln(errOut)
	fmt.Fprintln(errOut, ui.Bold(removalCandidateLabel(row.displayItem)))
	if len(row.details.LocalOnly) > 0 {
		header := "commits not pushed anywhere (the branch is kept, so they stay recoverable):"
		if row.item.BranchRef == "" {
			header = "commits on no other branch (lost on removal):"
		}
		writeReviewLines(errOut, header, row.details.LocalOnly, reviewMaxCommits)
	}
	if len(row.details.Files) > 0 {
		writeReviewLines(errOut, "uncommitted files (lost on removal):", row.details.Files, reviewMaxFiles)
	}
	if len(row.details.LocalOnly) == 0 && len(row.details.Files) == 0 {
		fmt.Fprintln(errOut, "  nothing uncommitted, and every commit is also on a remote or another branch")
	}
	fmt.Fprintln(errOut)
}

// parsePicks reads "1 3,5 7-9" into zero-based row indexes, keeping order and dropping repeats.
func parsePicks(answer string, n int) ([]int, string) {
	seen := map[int]bool{}
	var picks []int
	for _, field := range strings.FieldsFunc(answer, func(r rune) bool { return r == ' ' || r == ',' }) {
		lo, hi, isRange := strings.Cut(field, "-")
		a, errA := strconv.Atoi(lo)
		b := a
		var errB error
		if isRange {
			b, errB = strconv.Atoi(hi)
		}
		if errA != nil || errB != nil || a < 1 || b > n || a > b {
			return nil, fmt.Sprintf("No worktree #%s; pick from 1-%d.", field, n)
		}
		for k := a; k <= b; k++ {
			if !seen[k] {
				seen[k] = true
				picks = append(picks, k-1)
			}
		}
	}
	return picks, ""
}

func pluralize(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func writeReviewLines(errOut io.Writer, header string, lines []string, limit int) {
	fmt.Fprintln(errOut, "  "+header)
	for i, line := range lines {
		if i == limit {
			fmt.Fprintln(errOut, ui.Dim(fmt.Sprintf("    … and %d more", len(lines)-limit)))
			break
		}
		fmt.Fprintln(errOut, "    "+line)
	}
}

func readAnswer(reader *bufio.Reader, errOut io.Writer, prompt string) (string, error) {
	fmt.Fprint(errOut, prompt)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if errors.Is(err, io.EOF) && line == "" {
		return "", io.EOF
	}
	return strings.ToLower(strings.TrimSpace(line)), nil
}

// reasonCounts tallies why worktrees were not offered for cleanup, keeping first-seen order.
type reasonCounts struct {
	reasons []string
	counts  map[string]int
}

func (r *reasonCounts) add(reason string) {
	if r.counts == nil {
		r.counts = map[string]int{}
	}
	if r.counts[reason] == 0 {
		r.reasons = append(r.reasons, reason)
	}
	r.counts[reason]++
}

func (r reasonCounts) total() int {
	n := 0
	for _, c := range r.counts {
		n += c
	}
	return n
}

func (r reasonCounts) String() string {
	parts := make([]string, 0, len(r.reasons))
	for _, reason := range r.reasons {
		n := r.counts[reason]
		if reason == "uncommitted changes" {
			verb := "have"
			if n == 1 {
				verb = "has"
			}
			reason = verb + " " + reason
		}
		parts = append(parts, fmt.Sprintf("%d %s", n, reason))
	}
	return strings.Join(parts, ", ")
}

func cleanupSafeToDelete(n int) string {
	if n == 1 {
		return "1 worktree is safe to delete"
	}
	return fmt.Sprintf("%d worktrees are safe to delete", n)
}

func cleanupNeedsReview(n int) string {
	if n == 1 {
		return "1 worktree needs review"
	}
	return fmt.Sprintf("%d worktrees need review", n)
}

func cleanupBlocked(n int) string {
	if n == 1 {
		return "1 worktree is blocked"
	}
	return fmt.Sprintf("%d worktrees are blocked", n)
}

func cleanupDeletePrompt(n int) string {
	if n == 1 {
		return "Delete this worktree? [y/N] "
	}
	return fmt.Sprintf("Delete these %d? [y/N] ", n)
}

func removalCandidateJudgement(candidate removalCandidate) (string, string) {
	preview := candidate.preview
	switch {
	case preview.Dirty:
		return ui.Yellow("! review"), ui.Dim("local changes")
	case candidate.idleTemporary:
		return ui.Green("✓ safe  "), ui.Dim("clean + idle")
	case candidate.item.BranchRef == "":
		return ui.Yellow("! review"), ui.Dim("no branch")
	case preview.DeleteBranch:
		return ui.Green("✓ safe  "), ui.Dim("clean + merged")
	case !preview.BranchMerged:
		return ui.Yellow("! review"), ui.Dim("not merged")
	default:
		return ui.Yellow("! review"), ui.Dim("branch kept")
	}
}

func removalCandidateLabel(item worktree.Worktree) string {
	label := strings.TrimSpace(item.BranchLabel)
	if label != "" {
		if item.StatusLabel != "" {
			return item.StatusLabel + " " + label
		}
		return label
	}
	return filepath.Base(item.Path)
}

func confirmPrompt(reader *bufio.Reader, errOut io.Writer, prompt string) (bool, error) {
	fmt.Fprint(errOut, prompt)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", nil
}

func writeRemoveHuman(out io.Writer, result git.RemoveResult) {
	label := result.Branch
	if label == "" {
		label = filepath.Base(result.WorktreePath)
	}
	switch {
	case result.DeletedBranch:
		fmt.Fprintf(out, "Removed %s (branch deleted)\n", label)
	case result.Branch != "" && result.KeptBranchReason != "":
		fmt.Fprintf(out, "Removed %s (branch kept, %s)\n", label, result.KeptBranchReason)
	default:
		fmt.Fprintf(out, "Removed %s\n", label)
	}
}

// protocolVersion is the wire-format version reported in every JSON envelope.
// See docs/protocol.md for the contract.
const protocolVersion = "1.1"

// binaryVersion is the build version of the ww-helper binary. Defaults to
// "dev"; release builds inject the tag via:
//
//	go build -ldflags "-X 'ww/internal/app.binaryVersion=v0.4.0'" ./cmd/ww-helper
var binaryVersion = "dev"

// buildCommit and buildDirty are injected by local/release builds when Git
// metadata is available. They are intentionally separate from binaryVersion
// so unreleased local builds can still say "dev+<commit>".
var buildCommit = ""
var buildDirty = "false"

// nanosToMillis converts an internal unix-nanosecond timestamp to the
// unix-millisecond form documented in protocol §4.1. A zero input (no value)
// is preserved as zero.
func nanosToMillis(nanos int64) int64 {
	if nanos == 0 {
		return 0
	}
	return nanos / 1_000_000
}

func writeJSONSuccess(out io.Writer, command string, data any, warnings ...Warning) int {
	ws := warnings
	if ws == nil {
		ws = []Warning{}
	}
	payload := map[string]any{
		"protocol": protocolVersion,
		"ok":       true,
		"command":  command,
		"data":     data,
		"warnings": ws,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return 1
	}
	fmt.Fprintln(out, string(encoded))
	return 0
}

func writeJSONError(out io.Writer, command string, err appError) int {
	payload := map[string]any{
		"protocol": protocolVersion,
		"ok":       false,
		"command":  command,
		"error": map[string]any{
			"code":    err.Code,
			"message": err.Message,
			"context": map[string]any{},
		},
	}
	encoded, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
		return 1
	}
	fmt.Fprintln(out, string(encoded))
	return err.ExitCode
}

func writeCommandError(command string, out io.Writer, errOut io.Writer, jsonMode bool, err error) int {
	appErr := classifyError(err)
	if jsonMode {
		return writeJSONError(out, command, appErr)
	}
	if appErr.Message != "" {
		fmt.Fprintln(errOut, appErr.Message)
	}
	return appErr.ExitCode
}

func classifyError(err error) appError {
	var appErr appError
	if errors.As(err, &appErr) {
		return appErr
	}

	switch {
	case errors.Is(err, git.ErrNotGitRepository):
		return appError{Code: "git.repo_missing", Message: "not a git repository", ExitCode: 3}
	case errors.Is(err, ui.ErrSelectionCanceled):
		return appError{Code: "selector.cancelled", Message: "selection canceled", ExitCode: 130}
	case errors.Is(err, ui.ErrFzfNotInstalled):
		return appError{Code: "selector.fzf_not_installed", Message: "fzf is not installed", ExitCode: 3}
	}

	message := err.Error()
	switch {
	case strings.HasPrefix(message, "ambiguous worktree match"):
		return appError{Code: "worktree.ambiguous_match", Message: message, ExitCode: 2}
	case strings.HasPrefix(message, "no worktree matches"):
		return appError{Code: "worktree.not_found", Message: message, ExitCode: 2}
	case strings.Contains(message, "uncommitted changes"):
		return appError{Code: "worktree.dirty", Message: message, ExitCode: 1}
	default:
		return appError{Code: "git.command_failed", Message: message, ExitCode: 1}
	}
}

func selectInteractiveWorktree(ctx context.Context, in io.Reader, errOut io.Writer, items []worktree.Worktree, deps Deps, forceFzf bool) (worktree.Worktree, error) {
	if forceFzf {
		return deps.SelectWorktreeWithFzf(ctx, items)
	}

	selected, err := deps.SelectWorktreeWithFzf(ctx, items)
	switch {
	case err == nil:
		return selected, nil
	case errors.Is(err, ui.ErrFzfNotInstalled):
		return deps.SelectWorktreeWithTUI(in, errOut, items)
	default:
		return worktree.Worktree{}, err
	}
}

func selectByIndex(items []worktree.Worktree, index int) (worktree.Worktree, bool) {
	for i := range items {
		if items[i].Index == index {
			return items[i], true
		}
	}
	return worktree.Worktree{}, false
}

func writeWorktreeError(errOut io.Writer, err error) int {
	if errors.Is(err, git.ErrNotGitRepository) {
		fmt.Fprintln(errOut, "not a git repository")
		return 3
	}
	fmt.Fprintln(errOut, err)
	return 1
}

func writeSelectionError(errOut io.Writer, err error) int {
	switch {
	case errors.Is(err, ui.ErrFzfNotInstalled):
		fmt.Fprintln(errOut, "fzf is not installed")
		return 3
	case errors.Is(err, ui.ErrSelectionCanceled):
		return 130
	case errors.Is(err, io.EOF):
		return 1
	default:
		fmt.Fprintln(errOut, err)
		return 1
	}
}

func touchWorktreeStateBestEffort(ctx context.Context, deps Deps, repoKey, path string) error {
	if err := deps.TouchWorktreeState(ctx, repoKey, path); err != nil {
		return fmt.Errorf("state update skipped: %w", err)
	}
	return nil
}

func recordWorktreeStateBestEffort(ctx context.Context, deps Deps, repoKey, path string, meta state.WorktreeMetadata) error {
	if err := deps.RecordWorktreeState(ctx, repoKey, path, meta); err != nil {
		return fmt.Errorf("state update skipped: %w", err)
	}
	return nil
}

func warnStateIssue(errOut io.Writer, err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(errOut, err)
}

func resolveHelperPath() (string, error) {
	execPath, err := executablePath()
	if err != nil {
		return "", fmt.Errorf("resolve ww-helper path: %w", err)
	}
	resolvedExecPath, err := evalSymlinks(execPath)
	if err != nil {
		resolvedExecPath = execPath
	}
	return filepath.Clean(resolvedExecPath), nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func printHelperHelp(out io.Writer) {
	fmt.Fprintln(out, "Usage: ww-helper [switch-path|list|new-path|init|gc|rm|version|help|--help]")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "switch-path prints the selected git worktree path.")
	fmt.Fprintln(out, "Interactive switch uses fzf when available, otherwise the built-in selector.")
	fmt.Fprintln(out, "list prints the current worktree table.")
	fmt.Fprintln(out, "new-path creates a worktree and prints its path.")
	fmt.Fprintln(out, "init prints shell code that activates ww for zsh or bash.")
	fmt.Fprintln(out, "gc evaluates explicit cleanup rules and prints matched worktrees.")
	fmt.Fprintln(out, "rm removes one worktree.")
	fmt.Fprintln(out, "rm without a name cleans up safe worktrees, then lists the rest to pick from.")
	fmt.Fprintln(out, "[IDLE] temporary = clean detached worktree with no commits beyond the status base.")
	fmt.Fprintln(out, "version prints the binary and protocol version. Pass --json for the envelope form.")
	fmt.Fprintln(out, "help prints this command summary.")
}

func printListHelp(out io.Writer) {
	fmt.Fprintln(out, "Usage: ww list [--verbose] [--json]")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Shows worktrees without switching.")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Status:")
	fmt.Fprintln(out, "  [CURRENT]  current shell worktree")
	fmt.Fprintln(out, "  [MERGED]   branch already merged into the status base")
	fmt.Fprintln(out, "  [IDLE]     temporary detached worktree with no local work")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Branch:")
	fmt.Fprintln(out, "  temporary  detached worktree with clean files and no commits beyond status base")
	fmt.Fprintln(out, "  unbranched detached worktree with commits; review before removing")
}

func printRemoveHelp(out io.Writer) {
	fmt.Fprintln(out, "Usage: ww rm")
	fmt.Fprintln(out, "       ww rm [--force] <name>")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Without a name, cleans up: deletes clearly safe worktrees after one")
	fmt.Fprintln(out, "confirmation, then lists the rest so you can pick which to remove.")
	fmt.Fprintln(out, "With a name, removes that worktree after confirmation.")
	fmt.Fprintln(out, "--cleanup is an alias for the no-name form.")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Safe:")
	fmt.Fprintln(out, "  - clean worktrees whose branch is merged")
	fmt.Fprintln(out, "  - [IDLE] temporary worktrees")
	fmt.Fprintln(out, "  - records of worktrees whose directory is gone")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Listed for you to decide:")
	fmt.Fprintln(out, "  - worktrees with uncommitted files")
	fmt.Fprintln(out, "  - unmerged branches (the branch is kept on removal)")
	fmt.Fprintln(out, "  - detached worktrees with their own commits")
}
