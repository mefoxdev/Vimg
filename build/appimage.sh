#!/bin/sh
# Linux AppImages: dist/vimg-<version>-x86_64.AppImage and -aarch64.AppImage.
# Usage: build/appimage.sh [amd64] [arm64]   (default: both)
set -eu
. "$(dirname "$0")/common.sh"
command -v go >/dev/null 2>&1 || die "Go is not installed (https://go.dev/dl/)"
[ $# -gt 0 ] || set -- amd64 arm64
for a in "$@"; do
	case $a in
		amd64|arm64) ;;
		*) die "unknown arch $a" ;;
	esac
	echo "== AppImage linux/$a (version $VERSION)"
	(cd "$ROOT" && VERSION="$VERSION" go run ./cmd/build -t "linux/$a" -format appimage -o "$DIST") ||
		die "AppImage build for linux/$a failed"
done
