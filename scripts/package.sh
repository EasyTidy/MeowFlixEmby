#!/usr/bin/env bash
# Build the installers this host can build, for local testing. CI builds all
# of them in .github/workflows/release.yml.
#
#   scripts/package.sh            # version from git describe
#   VERSION=v1.2.3 scripts/package.sh
#
# - .deb / .rpm (linux amd64+arm64): always; uses `nfpm` from PATH or
#   `go run` of the pinned nfpm version.
# - Windows setup.exe (amd64): when `makensis` is on PATH.
# - macOS .pkg (universal): on macOS only (pkgbuild/productbuild/lipo).
#
# Output lands in dist/installers/.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

NFPM_VERSION="v2.49.0"
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo v0.0.0)}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
OUT="dist/installers"
mkdir -p "$OUT"

build() { # goos goarch output
  GOOS="$1" GOARCH="$2" CGO_ENABLED=0 go build -trimpath -ldflags "$LDFLAGS" -o "$3" ./cmd/meowflix
}

nfpm_cmd() {
  if command -v nfpm >/dev/null 2>&1; then
    nfpm "$@"
  else
    go run "github.com/goreleaser/nfpm/v2/cmd/nfpm@${NFPM_VERSION}" "$@"
  fi
}

# ---- Linux .deb / .rpm --------------------------------------------------------
for arch in amd64 arm64; do
  bin="$WORK/linux-$arch/meowflix"
  mkdir -p "$(dirname "$bin")"
  echo "==> linux/$arch binary"
  build linux "$arch" "$bin"
  mkdir -p dist/nfpm && cp "$bin" dist/nfpm/meowflix
  export PKG_ARCH="$arch"
  PKG_VERSION="$(echo "${VERSION#v}" | tr '-' '~')"
  export PKG_VERSION
  for fmt in deb rpm; do
    echo "==> meowflix_${VERSION}_linux_${arch}.${fmt}"
    nfpm_cmd pkg --config packaging/linux/nfpm.yaml --packager "$fmt" \
      --target "$OUT/meowflix_${VERSION}_linux_${arch}.${fmt}"
  done
done

# ---- Windows setup.exe ----------------------------------------------------------
if command -v makensis >/dev/null 2>&1; then
  arch=amd64
  src="$WORK/windows/meowflix_${VERSION}_windows_${arch}"
  mkdir -p "$src/deploy"
  echo "==> windows/$arch binary"
  build windows "$arch" "$src/meowflix.exe"
  cp configs/meowflix.example.yaml README.md CHANGELOG.md "$src/"
  cp -r deploy/windows "$src/deploy/"
  cp deploy/windows/*.bat "$src/"
  cp docs/zh-CN/Getting-Started-Windows.md "$src/新手入门指南.md"
  cp docs/Getting-Started-Windows.md "$src/Getting-Started-Windows.md"
  cp internal/tray/icons/classic.ico "$src/meowflix.ico"
  numver="$(echo "${VERSION#v}" | sed 's/[-+].*//' | awk -F. '{for(i=1;i<=4;i++) printf "%s%d", (i>1?".":""), $i+0}')"
  echo "==> meowflix_${VERSION}_windows_${arch}_setup.exe"
  makensis -INPUTCHARSET UTF8 -DVERSION="$VERSION" -DNUMVERSION="$numver" -DARCH="$arch" \
    -DSRCDIR="$src" -DOUTFILE="$ROOT/$OUT/meowflix_${VERSION}_windows_${arch}_setup.exe" \
    packaging/windows/meowflix.nsi
else
  echo "==> skipping Windows setup.exe (makensis not found)"
fi

# ---- macOS .pkg -------------------------------------------------------------------
if [ "$(uname -s)" = "Darwin" ]; then
  root="$WORK/macos/root"
  mkdir -p "$root/usr/local/bin" "$root/usr/local/share/meowflix" "$WORK/macos/build"
  build darwin amd64 "$WORK/macos/meowflix-amd64"
  build darwin arm64 "$WORK/macos/meowflix-arm64"
  lipo -create -output "$root/usr/local/bin/meowflix" "$WORK/macos/meowflix-amd64" "$WORK/macos/meowflix-arm64"
  cp configs/meowflix.example.yaml README.md CHANGELOG.md LICENSE \
    deploy/launchd/com.easytidy.meowflix.plist packaging/macos/README-macOS.txt \
    "$root/usr/local/share/meowflix/"
  chmod 0755 packaging/macos/scripts/postinstall
  pkgver="${VERSION#v}"
  pkgbuild --root "$root" --install-location / --identifier com.easytidy.meowflix \
    --version "$pkgver" --scripts packaging/macos/scripts "$WORK/macos/build/meowflix-component.pkg"
  sed "s/@VERSION@/${pkgver}/" packaging/macos/distribution.xml > "$WORK/macos/build/distribution.xml"
  productbuild --distribution "$WORK/macos/build/distribution.xml" --resources packaging/macos/resources \
    --package-path "$WORK/macos/build" "$OUT/meowflix_${VERSION}_darwin_universal.pkg"
else
  echo "==> skipping macOS .pkg (needs macOS)"
fi

echo "==> done:"
ls -la "$OUT"
