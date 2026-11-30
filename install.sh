#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$SCRIPT_DIR"
OLD_RC_MARKER_BEGIN="# wt shell wrapper begin"
OLD_RC_MARKER_END="# wt shell wrapper end"
RC_MARKER_BEGIN="# ww shell wrapper begin"
RC_MARKER_END="# ww shell wrapper end"
INSTALL_SHELL=""
RC_FILE=""
BIN_DIR="$HOME/.local/bin"

usage() {
  cat <<'EOF'
Usage: bash install.sh [--shell zsh|bash] [--rc-file PATH] [--bin-dir PATH]

Installs `ww-helper` and prints the one line to add to your shell rc file:
  eval "$(ww-helper init zsh)"
Your rc file is not edited, except to remove a block left by older installs.
EOF
}

strip_managed_block() {
  local rc_file="$1"
  local begin="$2"
  local end="$3"
  local tmp

  [ -f "$rc_file" ] || return 0

  tmp="$(mktemp)"
  awk -v begin="$begin" -v end="$end" '
    $0 == begin { skip = 1; next }
    $0 == end { skip = 0; next }
    skip != 1 { print }
  ' "$rc_file" >"$tmp"
  # Write in place: mv would replace a symlinked rc file and reset its permissions.
  cat "$tmp" >"$rc_file"
  rm -f "$tmp"
}

collect_rc_files() {
  local -a rc_files=()
  local candidate existing seen

  for candidate in "$RC_FILE" "$HOME/.zshrc" "$HOME/.bashrc" "${ZDOTDIR:-}/.zshrc"; do
    [ -n "$candidate" ] || continue
    seen=0
    if [ "${#rc_files[@]}" -gt 0 ]; then
      for existing in "${rc_files[@]}"; do
        if [ "$existing" = "$candidate" ]; then
          seen=1
          break
        fi
      done
    fi
    [ "$seen" -eq 1 ] && continue
    rc_files+=("$candidate")
  done

  if [ "${#rc_files[@]}" -gt 0 ]; then
    printf '%s\n' "${rc_files[@]}"
  fi
}

clean_managed_blocks() {
  local rc_file

  while IFS= read -r rc_file; do
    [ -n "$rc_file" ] || continue
    strip_managed_block "$rc_file" "$OLD_RC_MARKER_BEGIN" "$OLD_RC_MARKER_END"
    strip_managed_block "$rc_file" "$RC_MARKER_BEGIN" "$RC_MARKER_END"
  done
}

parse_args() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --shell)
        [ "$#" -ge 2 ] || { echo "missing value for --shell" >&2; exit 2; }
        INSTALL_SHELL="$2"
        shift 2
        ;;
      --rc-file)
        [ "$#" -ge 2 ] || { echo "missing value for --rc-file" >&2; exit 2; }
        RC_FILE="$2"
        shift 2
        ;;
      --bin-dir)
        [ "$#" -ge 2 ] || { echo "missing value for --bin-dir" >&2; exit 2; }
        BIN_DIR="$2"
        shift 2
        ;;
      --help|-h)
        usage
        exit 0
        ;;
      *)
        echo "unknown argument: $1" >&2
        exit 2
        ;;
    esac
  done
}

choose_rc_file() {
  if [ -n "$RC_FILE" ]; then
    printf '%s\n' "$RC_FILE"
    return
  fi

  case "$INSTALL_SHELL" in
    zsh) printf '%s\n' "$HOME/.zshrc"; return ;;
    bash) printf '%s\n' "$HOME/.bashrc"; return ;;
    "") ;;
    *)
      echo "unsupported shell: $INSTALL_SHELL" >&2
      exit 2
      ;;
  esac

  if [ -n "${ZDOTDIR:-}" ] && [ -f "${ZDOTDIR}/.zshrc" ]; then
    printf '%s\n' "${ZDOTDIR}/.zshrc"
    return
  fi

  case "${SHELL:-}" in
    */zsh)
      printf '%s\n' "$HOME/.zshrc"
      return
      ;;
    */bash)
      printf '%s\n' "$HOME/.bashrc"
      return
      ;;
  esac

  if [ -f "$HOME/.zshrc" ]; then
    printf '%s\n' "$HOME/.zshrc"
    return
  fi

  if [ -f "$HOME/.bashrc" ]; then
    printf '%s\n' "$HOME/.bashrc"
    return
  fi

  printf '%s\n' "$HOME/.zshrc"
}

has_legacy_block() {
  local rc_file
  while IFS= read -r rc_file; do
    [ -f "$rc_file" ] || continue
    if grep -qxF "$RC_MARKER_BEGIN" "$rc_file" || grep -qxF "$OLD_RC_MARKER_BEGIN" "$rc_file"; then
      return 0
    fi
  done
  return 1
}

activation_line() {
  local shell_name="$1"
  local helper="$BIN_DIR/ww-helper"
  case ":${PATH:-}:" in
    *":$BIN_DIR:"*) helper="ww-helper" ;;
  esac
  printf 'eval "$(%s init %s)"\n' "$helper" "$shell_name"
}

install_artifacts() {
  local helper_path="$BIN_DIR/ww-helper"
  local commit=""
  local dirty="false"
  local ldflags=""

  mkdir -p "$BIN_DIR"
  if [ -x "$REPO_ROOT/bin/ww-helper" ]; then
    cp "$REPO_ROOT/bin/ww-helper" "$helper_path"
    chmod +x "$helper_path"
  else
    cd "$REPO_ROOT"
    if command -v git >/dev/null 2>&1 && git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
      commit="$(git rev-parse --short HEAD 2>/dev/null || true)"
      if [ -n "$(git status --porcelain 2>/dev/null || true)" ]; then
        dirty="true"
      fi
    fi
    ldflags="-X 'ww/internal/app.buildCommit=$commit' -X 'ww/internal/app.buildDirty=$dirty'"
    go build -buildvcs=false -ldflags "$ldflags" -o "$helper_path" ./cmd/ww-helper
  fi
  # ww.sh is embedded in ww-helper now; drop copies left by older installs.
  rm -f "$BIN_DIR/ww.sh"
  rm -f "$BIN_DIR/wt"
  rm -f "$BIN_DIR/ww"
}

parse_args "$@"
install_artifacts
RC_TARGET="$(choose_rc_file)"
SHELL_NAME="${INSTALL_SHELL:-zsh}"
case "$RC_TARGET" in
  *bashrc|*bash_profile) [ -n "$INSTALL_SHELL" ] || SHELL_NAME="bash" ;;
esac

if has_legacy_block <<EOF
$(collect_rc_files)
EOF
then
  clean_managed_blocks <<EOF
$(collect_rc_files)
EOF
  LEGACY_REMOVED=1
else
  LEGACY_REMOVED=0
fi

printf 'Installed binary: %s\n' "$BIN_DIR/ww-helper"
printf '\n'
if [ "$LEGACY_REMOVED" -eq 1 ]; then
  printf 'Removed the old ww shell block from your shell rc files.\n'
fi
printf 'To activate ww, add this line to %s (once):\n\n' "$RC_TARGET"
printf '  %s\n\n' "$(activation_line "$SHELL_NAME")"
printf 'Then open a new shell and use: ww (switch), ww list (overview), ww new <name> (create)\n'
