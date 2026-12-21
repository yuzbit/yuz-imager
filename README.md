# Yuz Imager

A Mac and Windows app that downloads an operating system image and writes it to a USB drive. The list of systems comes from the
release center (up.yuzbit.com), so it can change without a new version of the app.

## How it stays safe

- The list is published under the release center app `yuz-imager`, platform `catalog`, in a release of its own. Its release notes must carry a valid
  ed25519 signature, and the list file must match the size and sha256 in them. The last good list is kept and checked
  again before it is used offline.
- Every image in the list has its size and sha256 from the project's official checksums; a download only counts when
  both match. Downloads resume, and a connection that sends nothing for 30 seconds is given up.
- Only removable USB and SD drives are offered; the system disk and the disk holding the image are never listed, and
  the drive is checked again right before writing. Writing goes through `authopen` (the Mac asks for a password), then
  the drive is read back and compared with the image before it is ejected. On Windows the app runs without
  administrator rights and starts an elevated copy of itself through UAC for each write (see Windows below).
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

The app is `yuz-imager` at up.yuzbit.com, platform `macos`, `windows-amd64` or `windows-arm64`. On launch it reports once that it started (random device
id, version, system version, language, time zone) and shows a link when a newer version is published.

```
scripts/package-mac.sh               # build, sign with Developer ID, notarize, staple → build/dist/Yuz-Imager-<version>.dmg
scripts/release yuz-imager <version> <build> macos=build/dist/Yuz-Imager-<version>.dmg   # from the releases repo
scripts/package-windows.sh           # → build/dist/Yuz-Imager-<version>-windows-amd64.zip and -arm64.zip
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

## Windows

The same app, built with `scripts/package-windows.sh` (on a Mac: Wails cross-compiles) as a zip per architecture
holding `Yuz Imager.exe`, `wimlib-imagex.exe` and `libwim-15.dll`. It needs the WebView2 runtime, which Windows 11
and current Windows 10 have; where it is missing (older Windows 10, trimmed Windows builds) the app offers to
install it, with Microsoft's bootstrapper embedded in the exe, which then downloads the runtime (about 150 MB). What differs from the Mac:

- **Permission.** The app runs as the user (`asInvoker` manifest), so drag and drop from Explorer works. Erasing a
  drive starts `Yuz Imager.exe --yuz-helper <pipe>` through UAC (`elevate_windows.go`); the helper lists the drives
  again, refuses any drive the app wouldn't offer, does the write and reports progress over a named pipe only this
  user, SYSTEM and administrators can open. Declining UAC is the same "permission was not given" as cancelling the
  Mac's password prompt.
- **Drives** (`internal/disk/disk_windows.go`) are `\\.\PhysicalDriveN` on the USB or SD bus, read with storage
  IOCTLs. The disks holding the Windows folder, the chosen image and the download cache are never listed; if the
  system disk can't be found, no drive is.
- **Raw writes** (`internal/flash/open_windows.go`) lock and dismount every volume on the drive and keep them
  locked until it is closed. Writes are whole sectors from sector-aligned buffers; the first megabyte (the partition
  table) is written last, so Windows can't mount a half-written partition.
- **Windows installers** (`internal/windows/windows_windows.go`): the ISO is inspected by reading its UDF file
  system directly (`internal/udf`), without mounting, and mounted read-only (as Explorer's Mount does) only to copy.
  The drive gets a new MBR with one FAT32 partition labelled WININSTALL, formatted by `internal/fat32`, since
  Windows' own format refuses FAT32 over 32 GB (the same approach as Rufus and fat32format). The volume is dismounted
  before the check, so files are read back from the drive.
- **Logs** go to `%LOCALAPPDATA%\Yuz Imager\app.log` and, for the helper, `helper.log` in the same folder (of the
  administrator account, if a standard user typed an administrator's password).

The zip isn't code-signed yet: SmartScreen warns on first start, and the UAC prompt names an unknown publisher. To
sign, set `WINDOWS_CERT` and `WINDOWS_CERT_PASS` for `scripts/package-windows.sh` (needs `osslsigncode`). The
`imagetest` build lists attached VHDs, for trying writes without a USB drive. What to try on a real PC before a
release is in [docs/windows-testing.md](docs/windows-testing.md).
