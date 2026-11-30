#!/bin/sh
# WrongTrace installer for Linux and macOS.
#
#   curl -fsSL https://raw.githubusercontent.com/WrongStack/WrongTrace/master/install.sh | sh
#
# Environment overrides:
#   WRONGTRACE_VERSION      release tag to install (default: latest), e.g. v0.3.21
#   WRONGTRACE_INSTALL_DIR  target directory (default: $HOME/.local/bin)
#   WRONGTRACE_NO_MODIFY_PATH=1  never touch shell profile files
#
# Flags: --version <tag>, --dir <path>, --no-modify-path, --uninstall
set -eu

REPO_URL="https://github.com/WrongStack/WrongTrace"
VERSION="${WRONGTRACE_VERSION:-}"
INSTALL_DIR="${WRONGTRACE_INSTALL_DIR:-$HOME/.local/bin}"
NO_MODIFY_PATH="${WRONGTRACE_NO_MODIFY_PATH:-0}"
UNINSTALL=0

info() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mwarning:\033[0m %s\n' "$*" >&2; }
die() { printf '\033[1;31merror:\033[0m %s\n' "$*" >&2; exit 1; }

add_profile_line() {
	profile=$1
	line=$2
	if [ -f "$profile" ] && grep -Fxq -- "$line" "$profile"; then
		return
	fi
	printf '\n# Added by the WrongTrace installer\n%s\n' "$line" >>"$profile"
	info "Added $INSTALL_DIR to PATH in $profile"
}

while [ $# -gt 0 ]; do
	case "$1" in
		--version) [ $# -ge 2 ] || die "--version needs a value"; VERSION="$2"; shift 2 ;;
		--dir) [ $# -ge 2 ] || die "--dir needs a value"; INSTALL_DIR="$2"; shift 2 ;;
		--no-modify-path) NO_MODIFY_PATH=1; shift ;;
		--uninstall) UNINSTALL=1; shift ;;
		-h|--help) sed -n '2,13p' "$0" 2>/dev/null || true; exit 0 ;;
		*) die "unknown argument: $1" ;;
	esac
done

case "$INSTALL_DIR" in /*) ;; *) INSTALL_DIR="$(pwd -P)/$INSTALL_DIR" ;; esac
BIN="$INSTALL_DIR/wrongtrace"

if [ "$UNINSTALL" = 1 ]; then
	if [ -e "$BIN" ]; then
		rm -f "$BIN"
		info "Removed $BIN"
	else
		info "Nothing to remove at $BIN"
	fi
	info "Data in \${WRONGTRACE_HOME:-~/.wrongtrace} was left in place; delete it manually if unwanted."
	exit 0
fi

# --- HTTP helpers ------------------------------------------------------------
if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL --retry 3 --connect-timeout 15 --max-time 300 -o "$2" "$1"; }
	resolve_latest() { curl -fsSLI --connect-timeout 15 --max-time 30 -o /dev/null -w '%{url_effective}' "$REPO_URL/releases/latest"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -q -T 30 -t 3 -O "$2" "$1"; }
	resolve_latest() {
		wget -S -T 30 -t 3 --spider "$REPO_URL/releases/latest" 2>&1 \
			| sed -n 's/^ *[Ll]ocation: *//p' | tail -n 1 | tr -d '\r'
	}
else
	die "curl or wget is required"
fi

# --- Platform ------------------------------------------------------------------
case "$(uname -s)" in
	Linux) OS=linux ;;
	Darwin) OS=darwin ;;
	*) die "unsupported OS $(uname -s); on Windows use install.ps1" ;;
esac
case "$(uname -m)" in
	x86_64|amd64) ARCH=amd64 ;;
	arm64|aarch64) ARCH=arm64 ;;
	*) die "unsupported architecture $(uname -m)" ;;
esac
# Rosetta: an x86_64 shell on Apple Silicon should still get the native build.
if [ "$OS" = darwin ] && [ "$ARCH" = amd64 ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = 1 ]; then
	ARCH=arm64
fi
case "$OS-$ARCH" in
	linux-amd64|linux-arm64|darwin-amd64|darwin-arm64) ;;
	*) die "no prebuilt binary for $OS-$ARCH; build from source: $REPO_URL#building-from-source" ;;
esac

# --- Version -------------------------------------------------------------------
if [ -z "$VERSION" ]; then
	info "Resolving latest release"
	LATEST_URL="$(resolve_latest)" || die "could not reach $REPO_URL"
	VERSION="${LATEST_URL##*/tag/}"
	[ -n "$VERSION" ] && [ "$VERSION" != "$LATEST_URL" ] || die "could not determine the latest release (got $LATEST_URL)"
fi
case "$VERSION" in v*) ;; *) VERSION="v$VERSION" ;; esac

ASSET="wrongtrace-$VERSION-$OS-$ARCH"
BASE="$REPO_URL/releases/download/$VERSION"

TMP="$(mktemp -d 2>/dev/null || mktemp -d -t wrongtrace)"
STAGED=''
trap 'rm -rf "$TMP"; if [ -n "$STAGED" ]; then rm -f "$STAGED"; fi' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

info "Downloading WrongTrace $VERSION ($OS-$ARCH)"
fetch "$BASE/$ASSET" "$TMP/wrongtrace" || die "download failed: $BASE/$ASSET"

# --- Checksum --------------------------------------------------------------------
fetch "$BASE/checksums.txt" "$TMP/checksums.txt" || die "could not download checksums.txt for $VERSION"
EXPECTED="$(awk -v a="$ASSET" '{ f=$2; sub(/^\*/, "", f); if (f == a) print tolower($1) }' "$TMP/checksums.txt")"
[ -n "$EXPECTED" ] || die "$ASSET is not listed in checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
	ACTUAL="$(sha256sum "$TMP/wrongtrace")" || die "could not hash the downloaded binary"
elif command -v shasum >/dev/null 2>&1; then
	ACTUAL="$(shasum -a 256 "$TMP/wrongtrace")" || die "could not hash the downloaded binary"
else
	die "sha256sum or shasum is required to verify the downloaded binary"
fi
ACTUAL=${ACTUAL%% *}
[ "$ACTUAL" = "$EXPECTED" ] || die "checksum mismatch (expected $EXPECTED, got $ACTUAL)"
info "Checksum verified"

# --- Install ---------------------------------------------------------------------
mkdir -p "$INSTALL_DIR" 2>/dev/null || die "cannot create $INSTALL_DIR (try --dir or sudo)"
[ -w "$INSTALL_DIR" ] || die "$INSTALL_DIR is not writable (try --dir <path> or run with sudo)"
# Stage on the target filesystem, with a distinct file for each installer.
STAGED=$(mktemp "$INSTALL_DIR/.wrongtrace.new.XXXXXXXX") || die "cannot stage binary in $INSTALL_DIR"
cp "$TMP/wrongtrace" "$STAGED"
chmod 0755 "$STAGED"
# Downloaded files are quarantined on macOS; strip it so Gatekeeper does not block the first run.
if [ "$OS" = darwin ]; then
	xattr -d com.apple.quarantine "$STAGED" 2>/dev/null || true
fi
REPORTED=$("$STAGED" --version) || die "downloaded binary does not run on this system"
[ "$REPORTED" = "wrongtrace version $VERSION" ] || die "expected WrongTrace $VERSION, got '$REPORTED'"
[ ! -d "$BIN" ] || die "$BIN is a directory"
# mv over the old file is atomic and safe even while a daemon is running.
mv -f "$STAGED" "$BIN"
STAGED=''
info "Installed $REPORTED to $BIN"

# --- PATH ------------------------------------------------------------------------
case ":$PATH:" in
	*":$INSTALL_DIR:"*) ON_PATH=1 ;;
	*) ON_PATH=0 ;;
esac

if [ "$ON_PATH" = 0 ]; then
	if [ "$NO_MODIFY_PATH" = 1 ]; then
		warn "$INSTALL_DIR is not on your PATH; add it manually."
	else
		QUOTED_DIR=$(printf '%s' "$INSTALL_DIR" | sed "s/'/'\\\\''/g")
		LINE="export PATH='$QUOTED_DIR':\$PATH"
		case "$(basename "${SHELL:-sh}")" in
			zsh) add_profile_line "${ZDOTDIR:-$HOME}/.zshrc" "$LINE" ;;
			bash)
				add_profile_line "$HOME/.bashrc" "$LINE"
				if [ -f "$HOME/.bash_profile" ]; then
					add_profile_line "$HOME/.bash_profile" "$LINE"
				elif [ -f "$HOME/.bash_login" ]; then
					add_profile_line "$HOME/.bash_login" "$LINE"
				else
					add_profile_line "$HOME/.profile" "$LINE"
				fi
				;;
			fish)
				FISH_CONF="${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/wrongtrace.fish"
				mkdir -p "$(dirname "$FISH_CONF")"
				FISH_DIR=$(printf '%s' "$INSTALL_DIR" | sed -e 's/\\/\\\\/g' -e "s/'/\\\\'/g")
				LINE="fish_add_path -g '$FISH_DIR'"
				add_profile_line "$FISH_CONF" "$LINE"
				;;
			*) add_profile_line "$HOME/.profile" "$LINE" ;;
		esac
		echo
		info "Open a new terminal, or run this to use wrongtrace right away:"
		echo "    $LINE"
	fi
fi

echo
info "Done. Get started with:"
echo "    wrongtrace init     # agent rules, .mcp.json, git hooks"
echo "    wrongtrace start    # daemon + dashboard on http://localhost:3444"
echo "    wrongtrace update   # upgrade to the latest release later"
