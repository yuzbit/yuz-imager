#!/bin/bash
# Builds Yuz Imager for Windows as one zip per architecture: the app, and wimlib-imagex beside it.
#
#   scripts/package-windows.sh                 → build/dist/Yuz-Imager-<version>-windows-amd64.zip and -arm64.zip
#   ARCHS=amd64 scripts/package-windows.sh     → only x64
#
# Runs on a Mac or Linux (Wails cross-compiles; no cgo is needed on Windows). The version comes from
# info.productVersion in wails.json.
#
# Code signing is optional. Without it Windows SmartScreen warns "Windows protected your PC" on first start and
# the UAC prompt names an "Unknown publisher". To sign, install osslsigncode and set:
#   WINDOWS_CERT       a .pfx code signing certificate (an EV or Azure Trusted Signing certificate builds
#                      SmartScreen reputation fastest)
#   WINDOWS_CERT_PASS  its password
# Publishing is a separate step: see README.md.
set -euo pipefail
cd "$(dirname "$0")/.."

die() { echo "package: $*" >&2; exit 1; }
VERSION=$(jq -r .info.productVersion wails.json)
ARCHS=${ARCHS:-amd64 arm64}

# wimlib's official Windows builds (https://wimlib.net/downloads/). The checksums were taken from files whose
# GPG signatures (.sig, key 9A72 FB14 35CE D45F 89ED 9843 F35C 2978 BE92 8E2B, Eric Biggers) checked out.
WIMLIB_VERSION=1.14.5
wimlib_sha256() {
  case $1 in
    x86_64) echo 2f446d6fa3866582175f1a22a7be198eeee0aec7aba5b4e04ad25c99eae2d265 ;;
    aarch64) echo 2c2e3e50cf21bfdd4ffd693b5052b231aa04a10c85f218ae61eb5a031dfcdd8f ;;
  esac
}

# fetch_wimlib <x86_64|aarch64> → build/wimlib/windows-<arch>/ with wimlib-imagex.exe, libwim-15.dll, COPYING*
fetch_wimlib() {
  local arch=$1 dir=build/wimlib/windows-$1
  [ -f "$dir/wimlib-imagex.exe" ] && [ -f "$dir/libwim-15.dll" ] && return
  local zip work
  work=$(mktemp -d)
  zip="$work/wimlib.zip"
  curl -fsSLo "$zip" "https://wimlib.net/downloads/wimlib-$WIMLIB_VERSION-windows-$arch-bin.zip"
  echo "$(wimlib_sha256 "$arch")  $zip" | shasum -a 256 -c - >/dev/null || die "wimlib $arch: checksum mismatch"
  mkdir -p "$work/x" "$dir"
  unzip -q "$zip" -d "$work/x"
  cp "$work/x/wimlib-imagex.exe" "$work/x/libwim-15.dll" "$work/x"/COPYING*.txt "$dir/"
  rm -rf "$work"
}

sign() {
  [ -n "${WINDOWS_CERT:-}" ] || return 0
  command -v osslsigncode >/dev/null || die "WINDOWS_CERT is set but osslsigncode is not installed"
  osslsigncode sign -pkcs12 "$WINDOWS_CERT" -pass "${WINDOWS_CERT_PASS:-}" -n "Yuz Imager" -i https://yuzbit.com \
    -t http://timestamp.digicert.com -h sha256 -in "$1" -out "$1.signed"
  mv "$1.signed" "$1"
}

mkdir -p build/dist
for arch in $ARCHS; do
  case $arch in
    amd64) warch=x86_64 ;;
    arm64) warch=aarch64 ;;
    *) die "unknown arch $arch" ;;
  esac
  echo "== build $VERSION for windows/$arch"
  # a PC without the WebView2 runtime (Windows 10 before 2021, trimmed Windows builds) gets Wails' prompt to install
  # it; with "embed" Microsoft's 2 MB bootstrapper is inside the exe, so only the runtime itself is downloaded
  wails build -clean -platform "windows/$arch" -webview2 embed
  # wails adds a replace comment with a local path to go.mod; keep it out of the repo
  sed -i.bak '/^\/\/ replace github.com\/wailsapp/d' go.mod && rm -f go.mod.bak
  fetch_wimlib "$warch"

  name="Yuz-Imager-$VERSION-windows-$arch"
  stage="build/dist/$name"
  rm -rf "$stage" "$stage.zip"
  mkdir -p "$stage/licenses/wimlib"
  cp "build/bin/Yuz Imager.exe" "$stage/"
  cp "build/wimlib/windows-$warch/wimlib-imagex.exe" "build/wimlib/windows-$warch/libwim-15.dll" "$stage/"
  cp "build/wimlib/windows-$warch"/COPYING*.txt "$stage/licenses/wimlib/"
  if [ -n "${WINDOWS_CERT:-}" ]; then
    echo "== sign"
    for f in "$stage/Yuz Imager.exe" "$stage/wimlib-imagex.exe" "$stage/libwim-15.dll"; do sign "$f"; done
  else
    echo "== not signed (set WINDOWS_CERT to sign): SmartScreen will warn on first start"
  fi
  (cd build/dist && zip -qr "$name.zip" "$name")
  rm -rf "$stage"
  shasum -a 256 "build/dist/$name.zip"
done
echo "done"
