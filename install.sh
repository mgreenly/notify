#!/bin/sh
# Install a release of notify from GitHub into ~/.local/bin.
#
#   sh install.sh                          newest stable release
#   INSTALL_VERSION=v1.2.0 sh install.sh   that release exactly
#   BINDIR=/some/dir sh install.sh         another destination
set -eu

REPO=mgreenly/notify
BINARY=notify
INSTALL_VERSION=${INSTALL_VERSION:-}
BINDIR=${BINDIR:-${PREFIX:-$HOME/.local}/bin}

# die <message> [detail-file]: a diagnostic on stderr, then exit 1. Another
# program's output (the detail file) is quoted after one empty line, every
# line prefixed "> ".
die() {
    echo "$BINARY install: $1" >&2
    if [ -n "${2:-}" ] && [ -s "$2" ]; then
        echo >&2
        sed 's/^/> /' "$2" >&2
    fi
    exit 1
}

case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) die "unsupported operating system: $(uname -s)" ;;
esac

case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "unsupported architecture: $(uname -m)" ;;
esac

asset="${BINARY}_${os}_${arch}.tar.gz"

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' 0 HUP INT TERM

if [ -z "$INSTALL_VERSION" ]; then
    # GitHub's latest release is the newest stable one: it never names a
    # prerelease or a draft.
    if ! curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
        -o "$tmpdir/latest.json" 2>"$tmpdir/curl.err"; then
        die "cannot find the latest release of ${REPO}" "$tmpdir/curl.err"
    fi
    INSTALL_VERSION=$(grep -oE '"tag_name": *"v[^"]+"' "$tmpdir/latest.json" | sed -E 's/.*"(v[^"]+)"$/\1/')
    if [ -z "$INSTALL_VERSION" ]; then
        die "the latest release of ${REPO} has no v<semver> tag"
    fi
else
    # A pinned version is installed exactly, a prerelease included. Release
    # tags never carry build metadata, so a version with "+..." names no
    # release.
    if ! printf '%s\n' "$INSTALL_VERSION" \
        | grep -qE '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'; then
        die "invalid INSTALL_VERSION '${INSTALL_VERSION}': expected v<semver> without build metadata, e.g. v1.2.0 or v1.2.0-rc.1"
    fi
fi

url="https://github.com/${REPO}/releases/download/${INSTALL_VERSION}/${asset}"

if ! curl -fsSL "$url" -o "$tmpdir/$asset" 2>"$tmpdir/curl.err"; then
    die "cannot download ${url}" "$tmpdir/curl.err"
fi
tar -xzf "$tmpdir/$asset" -C "$tmpdir" "$BINARY"
mkdir -p "$BINDIR"
install -m 0755 "$tmpdir/$BINARY" "$BINDIR/$BINARY"
echo "Installed $BINARY $INSTALL_VERSION to $BINDIR/$BINARY"

case ":${PATH:-}:" in
    *:"$BINDIR":*) ;;
    *) echo "$BINARY install: warning: $BINDIR is not on PATH" >&2 ;;
esac
