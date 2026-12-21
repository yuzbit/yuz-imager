#!/bin/sh
# A test build (imagetest: RAM disks are offered, YUZ_CATALOG may name a local list) with wimlib inside.
set -eu
cd "$(dirname "$0")/.."
wails build -tags imagetest
[ -x build/wimlib/wimlib-imagex ] || scripts/build-wimlib.sh
cp build/wimlib/wimlib-imagex "build/bin/Yuz Imager.app/Contents/MacOS/"
