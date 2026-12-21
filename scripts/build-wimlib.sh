#!/bin/sh
# Builds wimlib-imagex (https://wimlib.net, GPLv3) as one universal binary for Apple silicon and Intel, with no
# libraries beyond the system's. Yuz Imager runs it to split a Windows install.wim larger than FAT32 allows.
# Output: build/wimlib/wimlib-imagex and its license files.
set -eu
VERSION=1.14.5
SHA256=84221a3abd5b91228f15f8e6065c335a336237b5738197b75bf419eea561a194
cd "$(dirname "$0")/.."
OUT=$PWD/build/wimlib
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
cd "$WORK"
curl -fsSLo wimlib.tar.gz "https://wimlib.net/downloads/wimlib-$VERSION.tar.gz"
echo "$SHA256  wimlib.tar.gz" | shasum -a 256 -c -
tar xzf wimlib.tar.gz
for arch in arm64 x86_64; do
  host=$([ "$arch" = arm64 ] && echo aarch64-apple-darwin || echo x86_64-apple-darwin)
  mkdir "b-$arch"
  (cd "b-$arch" &&
    CFLAGS="-arch $arch -O2 -mmacosx-version-min=11.0" LDFLAGS="-arch $arch -mmacosx-version-min=11.0" \
      "../wimlib-$VERSION/configure" --host="$host" --without-ntfs-3g --without-fuse --disable-shared --enable-static >/dev/null &&
    make -j8 >/dev/null)
done
mkdir -p "$OUT"
lipo -create b-arm64/wimlib-imagex b-x86_64/wimlib-imagex -output "$OUT/wimlib-imagex"
cp "wimlib-$VERSION"/COPYING* "$OUT/"
echo "→ $OUT/wimlib-imagex"
