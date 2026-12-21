# Yuz Imager

A Mac app that downloads an operating system image and writes it to a USB drive. The list of systems comes from the
release center (up.yuzbit.com), so it can change without a new version of the app.

## How it stays safe

- The list is published under the release center app `yuz-imager`, platform `catalog`, in a release of its own. Its release notes must carry a valid
  ed25519 signature, and the list file must match the size and sha256 in them. The last good list is kept and checked
  again before it is used offline.
- Every image in the list has its size and sha256 from the project's official checksums; a download only counts when
  both match. Downloads resume, and a connection that sends nothing for 30 seconds is given up.
- Only removable USB and SD drives are offered; the system disk and the disk holding the image are never listed, and
  the drive is checked again right before writing. Writing goes through `authopen` (the Mac asks for a password), then
  the drive is read back and compared with the image before it is ejected.
- The window never waits on the network: it shows the saved list at once, or a loading state, then the newest list.

## Build

```
wails build                          # build/bin/Yuz Imager.app
wails build -tags imagetest          # also lists RAM disks and disk images, and reads YUZ_CATALOG (a local, unsigned list)
go test ./internal/...
```

## The list of systems

```
scripts/catalog.py                   # → build/catalog/catalog.json, from each project's own download site
# a list release: version yyyy.mm.dd, build yyyymmddNN (NN counts that day's lists from 01), from the releases repo
scripts/release yuz-imager 2026.12.20 2026122001 catalog=build/catalog/catalog.json
```

Each system has a `category` (nas, desktop, server, virtualization, router, windows), the sidebar of More; the ones
marked `featured` (at most six) are the tiles on the main screen. A system marked `soon` is listed as coming later
(Windows 11, whose installer can't be written byte for byte). An image published only gzipped (OpenWrt) carries
`"compression": "gzip"` and `imageSize`: the download's sha256 is checked, then it is decompressed. Each system may carry
an `icon` (SVG); without one the tile shows its initial on its `color`.

## Updates and releases

The app is `yuz-imager` at up.yuzbit.com, platform `macos`. On launch it reports once that it started (random device
id, version, macOS version, language, time zone) and shows a link when a newer version is published.

```
scripts/package-mac.sh               # build, sign with Developer ID, notarize, staple → build/dist/Yuz-Imager-<version>.dmg
scripts/release yuz-imager <version> <build> macos=build/dist/Yuz-Imager-<version>.dmg   # from the releases repo
```

The build number is major·1000000 + minor·1000 + patch.

## Windows installers

Microsoft's Windows ISO doesn't boot when written to a drive byte for byte. When an opened ISO holds
`efi/boot/bootx64.efi` and `sources/install.wim` (or `install.esd`), Yuz Imager erases the drive as FAT32 (MBR),
copies the ISO's files onto it, and splits an `install.wim` over 4 GiB into `.swm` parts, which Windows Setup reads
as one image. Everything is read back and compared, and the parts are checked with `wimlib-imagex verify`. The drive
starts UEFI PCs (every PC that runs Windows 11); legacy BIOS boot is not supported.

The catalog doesn't host Windows: a system with `page` links to Microsoft's download page instead of listing images.

Splitting uses [wimlib](https://wimlib.net) 1.14.5 (`wimlib-imagex` is GPLv3, its library LGPLv3), built by
`scripts/build-wimlib.sh` and placed next to the app's executable, with its license files in
`Contents/Resources/wimlib`. `scripts/dev-build.sh` makes a test build that includes it. To test without a Windows
ISO, `go test -tags imagetest ./internal/windows` with `YUZ_WIN_TEST_ISO`, `YUZ_WIN_TEST_DISK` (a RAM disk) and
`YUZ_WIN_SPLIT_MB` (a lower limit, so a small image is split) writes a test ISO to a RAM disk.
