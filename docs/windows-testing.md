# Testing Yuz Imager on Windows

The Windows code is built and vetted on a Mac, which can't run it, so every item here has to be tried once on a real
PC before a Windows release. Use a PC whose disks hold nothing you would miss, and spare USB drives.

What you need:

- `Yuz-Imager-<version>-windows-amd64.zip` (or `-arm64` on an ARM PC) from `scripts/package-windows.sh`, unzipped to
  a folder. The zip is unsigned: at "Windows protected your PC", choose More info → Run anyway.
- A USB stick of 8 GB or more, a USB drive larger than 32 GB (64 GB or more is best), and, if you have one, a USB
  hard disk or SSD over 256 GB that holds nothing you need.
- Microsoft's Windows 11 ISO from microsoft.com/software-download/windows11 (its `sources\install.wim` is over
  4 GB), and a small Linux ISO or IMG (Debian netinst, Raspberry Pi OS).
- A UEFI PC to boot the drives on (it may be the same one).

If something fails, the logs are `%LOCALAPPDATA%\Yuz Imager\app.log` and `helper.log` next to it.

## 1. Start and list drives

1. Start `Yuz Imager.exe`. No UAC prompt should appear at start.
2. The list of systems loads (or the saved list shows offline).
3. Plug in the USB stick. Choose an image and open the drive list: the stick shows with its model name, size and
   "USB drive". An SD card in a reader shows as "SD card".
4. The internal disk (the one Windows is on) never shows, nor any other internal SATA/NVMe disk.
5. Put an image file on the USB stick and open it with "Open image": that stick must disappear from the list.
6. A card reader with no card in it shows nothing and causes no error.

## 2. Raw write to a USB stick

1. Choose a Linux image (from the list, or a local `.img`/`.iso`), choose the stick, Erase and write.
2. The UAC prompt appears, naming Yuz Imager (publisher unknown while unsigned). Choose Yes.
3. Progress goes through Writing and Verifying to Ejecting, then "USB drive is ready", and Windows' "Safe to remove"
   or the drive disappearing from Explorer.
4. With Explorer open on the stick before writing: writing still works (the volume is dismounted), or fails with
   "The drive is in use" if a program keeps a file open on it — try with a file opened in Notepad from the stick.
5. Boot a PC from the stick: the Linux image starts.
6. Stop in the middle of writing: the app says it stopped, and the stick can be written again afterwards.

## 3. Declining UAC

1. Start a write and choose No at the UAC prompt.
2. The app shows "Permission to write to the drive was not given." and the drive is untouched (its files are still
   there in Explorer).
3. Log in as a standard (non-administrator) user, start a write: UAC asks for an administrator's password. Cancel
   gives the same message; typing it writes the drive.

## 4. Windows installer: install.wim over 4 GB on a drive over 32 GB

1. Open Microsoft's Windows 11 ISO with "Open image". It is tagged "Windows installer".
   If it isn't, the UDF reader didn't recognise the ISO: stop here and send app.log.
2. Choose the USB drive over 32 GB and write. Phases: Checking (hash), Erasing the drive, Copying files (a long
   pause near the end is the split of install.wim), Verifying, Ejecting.
3. In Explorer the drive is FAT32, labelled WININSTALL, its full size (Properties → File system: FAT32).
   `sources` holds `install.swm`, `install2.swm` (each under 4 GB) and no `install.wim`.
4. Boot a UEFI PC from it (Secure Boot on): Windows Setup starts and gets past "Select the operating system" /
   edition choice, which reads the split image. Installing to a spare disk or a VM is the full proof.
5. Do the same with an ISO whose install.wim is under 4 GB if you have one (no split, no .swm files).
6. An ISO with `install.esd` over 4 GB (some Media Creation Tool ISOs) is refused with "too large to split".

## 5. A large drive

1. Plug in the USB disk over 256 GB. It shows with "Large drive — may be a backup or data disk".
2. Selecting it shows the warning, and Erase and write stays disabled until "Erase this … drive anyway" is ticked.
3. Writing the Windows ISO to it works too: FAT32 is limited to 2 TB by MBR, so a 4 TB disk gets a 2 TB partition.

## 6. Odds and ends

- Unplug the stick while writing: the app says the drive was removed.
- Drag an `.iso` from Explorer onto the window: it is opened.
- Sleep: leave a long write running with a short sleep timeout; the PC must not sleep while writing.
- With the imagetest build (`wails build -tags imagetest -platform windows/amd64`), an attached VHD (Disk
  Management → Action → Create VHD, then Attach) is listed as "Image" and can be written without a USB drive.
- On an ARM PC, repeat 2 and 4 with the arm64 zip.
- The app's update link: once a `windows-amd64` release is published at the release center, an older copy shows
  "Version … is available".
