#!/usr/bin/env python3
"""Builds the list of systems Yuz Imager offers, from each project's own download site.

  scripts/catalog.py [out.json]        → build/catalog/catalog.json by default

Every image gets its size from the server and its sha256 from the project's official checksum list, so the app
can check what it downloads. Publish the file under the app `yuz-imager`, platform `catalog`, with
version yyyy.mm.dd and build yyyymmddNN (far above the app's own builds, which are a*1000000+b*1000+c):

  scripts/release yuz-imager 2026.12.20 2026122001 catalog=build/catalog/catalog.json   (from the releases repo)

Systems are grouped by category (the sidebar of More); the ones marked featured are the tiles on the main screen.
An image published only compressed (.img.gz, .img.bz2) is marked "compression": "gzip" or "bzip2" and also
carries "imageSize", its size once decompressed: the app checks the download's sha256, then decompresses it.
Logos come from Simple Icons (CC0, simpleicons.org), fetched from jsDelivr at a pinned version.
Every category holds an even number of systems, so the two columns of More have no gap.
"""
import json
import re
import sys
import bz2
import subprocess
import urllib.request
import zlib
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

UA = {"User-Agent": "yuz-imager-catalog-builder"}


def curl(*args):
    # Python's OpenSSL can't complete the chain of some mirrors that send no intermediate certificate;
    # curl on macOS verifies with the system's trust settings, like the app itself does.
    return subprocess.run(["curl", "-fsSL", "--max-time", "120", "-A", UA["User-Agent"], *args],
                          check=True, capture_output=True).stdout


def ssl_failure(e):
    return "CERTIFICATE_VERIFY_FAILED" in str(e)


def get(url, tries=3):
    for i in range(tries):
        try:
            with urllib.request.urlopen(urllib.request.Request(url, headers=UA), timeout=60) as r:
                return r.read().decode("utf-8", "replace")
        except Exception as e:
            if ssl_failure(e):
                return curl(url).decode("utf-8", "replace")
            if i == tries - 1:
                raise


def size(url):
    try:
        req = urllib.request.Request(url, headers=UA, method="HEAD")
        with urllib.request.urlopen(req, timeout=60) as r:
            return int(r.headers["Content-Length"])
    except Exception as e:
        if not ssl_failure(e):
            raise
        heads = curl("-I", url).decode("latin-1")
        return int(re.findall(r"(?im)^content-length:\s*(\d+)", heads)[-1])


def sums(text):
    """name → sha256 from a sha256sum style list ("hash *name" or "hash  name") or BSD style "SHA256 (name) = hash"."""
    out = {}
    for line in text.splitlines():
        m = re.match(r"^([0-9a-f]{64})\s+\*?(\S+)$", line.strip()) or None
        if m:
            out[m.group(2)] = m.group(1)
            continue
        m = re.match(r"^SHA256 \((\S+)\) = ([0-9a-f]{64})$", line.strip())
        if m:
            out[m.group(1)] = m.group(2)
    return out


def links(url, pattern):
    return sorted(set(re.findall(pattern, get(url))))


def vkey(v):
    return [int(x) for x in re.findall(r"\d+", v)]


def system(id, name, color, category, images, featured=False, soon=False):
    s = {"id": id, "name": name, "color": color, "category": category, "images": images}
    if featured:
        s["featured"] = True
    if soon:
        s["soon"] = True
    return s


def image(id, title, options, url, sha256):
    return {"id": id, "title": title, "options": [{"key": k, "value": v} for k, v in options],
            "url": url, "name": url.rsplit("/", 1)[1], "sha256": sha256}


def github(repo):
    """The latest release's assets: name → (url, size, sha256), from GitHub's own digests."""
    req = urllib.request.Request(f"https://api.github.com/repos/{repo}/releases/latest",
                                 headers={**UA, "Accept": "application/vnd.github+json"})
    with urllib.request.urlopen(req, timeout=60) as r:
        rel = json.load(r)
    out = {}
    for a in rel.get("assets", []):
        d = a.get("digest") or ""
        if d.startswith("sha256:"):
            out[a["name"]] = (a["browser_download_url"], a["size"], d[7:])
    return rel.get("tag_name", ""), out


SIZES = Path("build/catalog/sizes.json")  # decompressed sizes already measured, by sha256 of the download


def unpacked_size(im, kind):
    """The size of a compressed image once decompressed, measured once by streaming it and then remembered."""
    known = json.loads(SIZES.read_text()) if SIZES.exists() else {}
    if im["sha256"] in known:
        return known[im["sha256"]]
    d = zlib.decompressobj(16 + zlib.MAX_WBITS) if kind == "gzip" else bz2.BZ2Decompressor()
    n = 0
    p = subprocess.Popen(["curl", "-fsSL", "-A", UA["User-Agent"], im["url"]], stdout=subprocess.PIPE)
    while not d.eof:
        chunk = p.stdout.read(1 << 20)
        if not chunk:
            break
        n += len(d.decompress(chunk))
    p.kill()
    p.wait()
    known[im["sha256"]] = n
    SIZES.parent.mkdir(parents=True, exist_ok=True)
    SIZES.write_text(json.dumps(known, indent=1))
    return n


def compressed(im, kind):
    im["compression"] = kind
    im["imageSize"] = unpacked_size(im, kind)
    return im


SIMPLE_ICONS = "https://cdn.jsdelivr.net/npm/simple-icons@16.41.0/icons/"
ICONS = {  # system id → Simple Icons slug
    "ubuntu": "ubuntu", "ubuntu-server": "ubuntu", "debian": "debian", "fedora": "fedora", "fedora-server": "fedora",
    "mint": "linuxmint", "arch": "archlinux", "opensuse": "opensuse", "manjaro": "manjaro",
    "popos": "popos", "kubuntu": "kubuntu", "xubuntu": "xubuntu", "rocky": "rockylinux", "alma": "almalinux",
    "centos": "centos", "lubuntu": "lubuntu", "deepin": "deepin", "mx": "mxlinux", "cachyos": "cachyos",
    "freebsd": "freebsd", "unraid": "unraid", "alpine": "alpinelinux", "nixos": "nixos", "truenas": "truenas", "omv": "openmediavault", "proxmox": "proxmox", "openwrt": "openwrt",
    "opnsense": "opnsense", "kali": "kalilinux", "tails": "tails",
}
# marks drawn here for systems Simple Icons doesn't carry
OWN_ICONS = {
    # YesNAS: its three bars and dot
    "yesnas": '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="3" y="5" width="18" height="3.4" rx="1.7"/>'
              '<rect x="3" y="10.3" width="18" height="3.4" rx="1.7"/><rect x="3" y="15.6" width="10" height="3.4" rx="1.7"/>'
              '<circle cx="18.6" cy="17.3" r="2.2"/></svg>',
    # Windows: a plain window, not Microsoft's mark
    "windows": '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M3 6a3 3 0 0 1 3-3h12a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3zm2 3v9a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9z"/></svg>',
    "windows10": '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M3 6a3 3 0 0 1 3-3h12a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3zm2 3v9a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9z"/></svg>',
}


def icon(id):
    if id in OWN_ICONS:
        return OWN_ICONS[id]
    if id in ICONS:
        try:
            svg = get(SIMPLE_ICONS + ICONS[id] + ".svg")
            if svg.lstrip().startswith("<svg"):
                return re.sub(r"<title>.*?</title>", "", svg)
        except Exception as e:
            print(f"icon {id}: {e}", file=sys.stderr)
    return ""


# ---- each system ---------------------------------------------------------------------------------------------

def ubuntu_lts():
    base = "https://releases.ubuntu.com/"
    dirs = links(base, r'href="(\d\d\.04(?:\.\d+)?)/"')
    return base, sorted({d[:5] for d in dirs if int(d[:2]) % 2 == 0}, key=vkey)[-2:][::-1]  # the two newest LTS


def ubuntu_images(edition, tail, prefix="ubuntu", with_edition=False):
    base, lts = ubuntu_lts()
    out = []
    for series in lts:
        s = sums(get(base + series + "/SHA256SUMS"))
        names = sorted((n for n in s if n.startswith("ubuntu-") and n.endswith("-" + tail)),
                       key=lambda n: vkey(n[len("ubuntu-"):-len("-" + tail)]))
        if names:
            n = names[-1]
            v = n[len("ubuntu-"):-len("-" + tail)]
            opts = ([("edition", edition)] if with_edition else []) + [("version", f"{v} LTS")]
            out.append(image(f"{prefix}-{v}-{edition.lower()}", f"Ubuntu {edition} {v} LTS", opts,
                             base + series + "/" + n, s[n]))
    return out


def ubuntu():
    # one tile for both: Desktop or Server, then the version
    images = ubuntu_images("Desktop", "desktop-amd64.iso", with_edition=True) + \
        ubuntu_images("Server", "live-server-amd64.iso", with_edition=True)
    return system("ubuntu", "Ubuntu", "#E95420", "desktop", images, featured=True)


def ubuntu_server():
    return system("ubuntu-server", "Ubuntu Server", "#E95420", "server",
                  ubuntu_images("Server", "live-server-amd64.iso", prefix="ubuntu-server"))


def debian():
    out = []
    base = "https://cdimage.debian.org/debian-cd/current-live/amd64/iso-hybrid/"
    s = sums(get(base + "SHA256SUMS"))
    for de, label in (("gnome", "GNOME"), ("kde", "KDE Plasma"), ("xfce", "Xfce")):
        n = next((n for n in s if re.match(rf"debian-live-[\d.]+-amd64-{de}\.iso$", n)), None)
        if n:
            v = re.search(r"debian-live-([\d.]+)-", n).group(1)
            out.append(image(f"debian-{v}-{de}", f"Debian {v} {label}", [("edition", label)], base + n, s[n]))
    base = "https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/"
    s = sums(get(base + "SHA256SUMS"))
    n = next(n for n in s if re.match(r"debian-[\d.]+-amd64-netinst\.iso$", n))
    v = re.search(r"debian-([\d.]+)-", n).group(1)
    out.append(image(f"debian-{v}-netinst", f"Debian {v} network installer", [("edition", "Network installer")], base + n, s[n]))
    return system("debian", "Debian", "#D70A53", "desktop", out, featured=True)


def fedora():
    base = "https://dl.fedoraproject.org/pub/fedora/linux/releases/"
    v = sorted(links(base, r'href="(\d+)/"'), key=int)[-1]
    out = []
    for edition, path, pat in (("Workstation", "Workstation", r"Fedora-Workstation-Live-[\d.-]+\.x86_64\.iso"),
                               ("KDE Plasma", "KDE", r"Fedora-KDE-Desktop-Live-[\d.-]+\.x86_64\.iso")):
        d = f"{base}{v}/{path}/x86_64/iso/"
        files = links(d, r'href="([^"?/]+)"')
        iso = next((f for f in files if re.fullmatch(pat, f)), None)
        ck = next((f for f in files if f.endswith("CHECKSUM")), None)
        if iso and ck:
            s = sums(get(d + ck))
            out.append(image(f"fedora-{v}-{path.lower()}", f"Fedora {edition} {v}", [("edition", edition)], d + iso, s[iso]))
    # Server too, so the one tile offers every edition; it is also listed on its own under servers
    v, url, sha = fedora_server_iso()
    out.append(image(f"fedora-{v}-server", f"Fedora Server {v}", [("edition", "Server")], url, sha))
    return system("fedora", "Fedora", "#51A2DA", "desktop", out, featured=True)


def mint():
    # versions from a mirror that lists its folders; checksums and files from Linux Mint's own server
    listed = links("https://mirror.csclub.uwaterloo.ca/linuxmint/stable/", r'href="(\d+(?:\.\d+)?)/"')
    base = "https://pub.linuxmint.io/stable/"
    for v in sorted(listed, key=vkey, reverse=True):
        try:
            s = sums(get(f"{base}{v}/sha256sum.txt"))
        except Exception:
            continue
        if not s:
            continue  # a folder made ahead of the release
        out = []
        for de, label in (("cinnamon", "Cinnamon"), ("mate", "MATE"), ("xfce", "Xfce")):
            n = f"linuxmint-{v}-{de}-64bit.iso"
            if n in s:
                out.append(image(f"mint-{v}-{de}", f"Linux Mint {v} {label}", [("edition", label)], f"{base}{v}/{n}", s[n]))
        return system("mint", "Linux Mint", "#87CF3E", "desktop", out, featured=True)
    raise RuntimeError("no Linux Mint release found")


def arch():
    base = "https://geo.mirror.pkgbuild.com/iso/latest/"
    s = sums(get(base + "sha256sums.txt"))
    n = next(n for n in s if re.match(r"archlinux-\d{4}\.\d\d\.\d\d-x86_64\.iso$", n))
    v = re.search(r"(\d{4}\.\d\d\.\d\d)", n).group(1)
    return system("arch", "Arch Linux", "#1793D1", "desktop", [image(f"arch-{v}", f"Arch Linux {v}", [], base + n, s[n])],
                  featured=True)


def yesnas():
    with urllib.request.urlopen(urllib.request.Request("https://up.yuzbit.com/v1/yesnas/stable?platform=usb-amd64", headers=UA), timeout=60) as r:
        m = json.loads(json.load(r)["manifest"])
    f = next(f for f in m["files"] if f["platform"] == "usb-amd64")
    im = image(f"yesnas-{m['version']}", f"YesNAS {m['version']}", [], f["url"], f["sha256"])
    im["name"], im["size"] = f["name"], f["size"]
    return system("yesnas", "YesNAS", "#0A84FF", "nas", [im], featured=True)


def truenas():
    base = "https://download.truenas.com/"
    isos = links(base, r'href="(TrueNAS-SCALE-[A-Za-z]+/[\d.]+/TrueNAS-SCALE-[\d.]+\.iso)"')
    path = sorted(isos, key=lambda p: vkey(p.rsplit("/", 1)[1]))[-1]
    sha = get(base + path + ".sha256").split()[0]
    v = re.search(r"TrueNAS-SCALE-([\d.]+)\.iso$", path).group(1)
    return system("truenas", "TrueNAS", "#0095D5", "nas", [image(f"truenas-{v}", f"TrueNAS Community Edition {v}", [], base + path, sha)])


def openmediavault():
    base = "https://sourceforge.net/projects/openmediavault/files/iso/"
    v = sorted(set(re.findall(r'files/iso/([\d.]+)/', get(base))), key=vkey)[-1]
    n = f"openmediavault_{v}-amd64.iso"
    sha = get(f"{base}{v}/{n}.sha256/download").split()[0]
    return system("omv", "OpenMediaVault", "#5DACDF", "nas", [image(f"omv-{v}", f"OpenMediaVault {v}", [], f"{base}{v}/{n}/download", sha) | {"name": n}])


def rocky():
    out = []
    for major in ("10", "9"):
        d = f"https://download.rockylinux.org/pub/rocky/{major}/isos/x86_64/"
        s = sums(get(d + "CHECKSUM"))
        n = next((n for n in s if re.fullmatch(r"Rocky-[\d.]+-x86_64-dvd1?\.iso", n)), None)
        if n:
            v = re.search(r"Rocky-([\d.]+)-", n).group(1)
            out.append(image(f"rocky-{v}", f"Rocky Linux {v}", [("version", v)], d + n, s[n]))
    return system("rocky", "Rocky Linux", "#10B981", "server", out)


def alma():
    out = []
    for major in ("10", "9"):
        d = f"https://repo.almalinux.org/almalinux/{major}/isos/x86_64/"
        s = sums(get(d + "CHECKSUM"))
        n = next((n for n in s if re.fullmatch(r"AlmaLinux-[\d.]+-x86_64-dvd\.iso", n)), None)
        if n:
            v = re.search(r"AlmaLinux-([\d.]+)-", n).group(1)
            out.append(image(f"alma-{v}", f"AlmaLinux {v}", [("version", v)], d + n, s[n]))
    return system("alma", "AlmaLinux", "#0F4266", "server", out)


def proxmox():
    base = "https://enterprise.proxmox.com/iso/"
    s = sums(get(base + "SHA256SUMS"))
    n = sorted((n for n in s if re.match(r"proxmox-ve_[\d.]+-\d+\.iso$", n)), key=vkey)[-1]
    v = re.search(r"_([\d.]+-\d+)", n).group(1)
    return system("proxmox", "Proxmox VE", "#E57000", "virtualization", [image(f"proxmox-{v}", f"Proxmox VE {v}", [], base + n, s[n])])


def openwrt():
    base = "https://downloads.openwrt.org/releases/"
    v = sorted(links(base, r'href="(\d+\.\d+\.\d+)/"'), key=vkey)[-1]
    d = f"{base}{v}/targets/x86/64/"
    s = sums(get(d + "sha256sums"))
    out = []
    for label, kind in (("UEFI", "squashfs-combined-efi"), ("Legacy BIOS", "squashfs-combined")):
        n = f"openwrt-{v}-x86-64-generic-{kind}.img.gz"
        if n in s:
            out.append(compressed(image(f"openwrt-{v}-{kind}", f"OpenWrt {v} ({label})", [("edition", label)], d + n, s[n]), "gzip"))
    return system("openwrt", "OpenWrt", "#00B5E2", "router", out)


def opensuse():
    base = "https://download.opensuse.org/tumbleweed/iso/"
    line = get(base + "openSUSE-Tumbleweed-DVD-x86_64-Current.iso.sha256").split()
    snap = re.search(r"Snapshot(\d+)", line[1]).group(1)
    im = image(f"opensuse-tw-{snap}", f"openSUSE Tumbleweed {snap}", [], base + line[1], line[0])
    return system("opensuse", "openSUSE Tumbleweed", "#73BA25", "desktop", [im])


def manjaro():
    page = get("https://manjaro.org/products/download/x86")
    out = []
    for de, label in (("kde", "KDE Plasma"), ("gnome", "GNOME"), ("xfce", "Xfce")):
        urls = sorted(set(re.findall(rf"https://download\.manjaro\.org/{de}/[\d.]+/manjaro-{de}-[^\"'\s]+?\.iso(?=[\"'\s])", page)), key=vkey)
        if urls:
            u = urls[-1]
            sha = get(u + ".sha256").split()[0]
            v = re.search(rf"manjaro-{de}-([\d.]+)-", u).group(1)
            out.append(image(f"manjaro-{v}-{de}", f"Manjaro {v} {label}", [("edition", label)], u, sha))
    return system("manjaro", "Manjaro", "#35BF5C", "desktop", out)


def popos():
    out = []
    for kind, label in (("intel", "Intel / AMD"), ("nvidia", "NVIDIA")):
        with urllib.request.urlopen(urllib.request.Request(f"https://api.pop-os.org/builds/24.04/{kind}", headers=UA), timeout=60) as r:
            b = json.load(r)
        im = image(f"popos-{b['version']}-{kind}", f"Pop!_OS {b['version']} ({label})", [("edition", label)], b["url"], b["sha_sum"])
        im["size"] = b["size"]
        out.append(im)
    return system("popos", "Pop!_OS", "#48B9C7", "desktop", out)


def flavour(id, name, color, path):
    _, lts = ubuntu_lts()
    out = []
    for series in lts:
        d = f"https://cdimage.ubuntu.com/{path}/releases/{series}/release/"
        try:
            s = sums(get(d + "SHA256SUMS"))
        except Exception:
            continue
        names = sorted((n for n in s if re.fullmatch(rf"{path}-[\d.]+-desktop-amd64\.iso", n)), key=vkey)
        if names:
            n = names[-1]
            v = re.search(rf"{path}-([\d.]+)-", n).group(1)
            out.append(image(f"{id}-{v}", f"{name} {v} LTS", [("version", f"{v} LTS")], d + n, s[n]))
    return system(id, name, color, "desktop", out)


def kubuntu():
    return flavour("kubuntu", "Kubuntu", "#0079C1", "kubuntu")


def xubuntu():
    return flavour("xubuntu", "Xubuntu", "#0044AA", "xubuntu")


def centos():
    d = "https://mirror.stream.centos.org/10-stream/BaseOS/x86_64/iso/"
    n = sorted(links(d, r'href="(CentOS-Stream-10-[\d.]+-x86_64-dvd1\.iso)"'), key=vkey)[-1]
    sha = get(d + n + ".SHA256SUM")
    sha = sums(sha).get(n) or re.search(r"[0-9a-f]{64}", sha).group(0)
    return system("centos", "CentOS Stream", "#A14F8C", "server", [image("centos-10", "CentOS Stream 10", [], d + n, sha)])


def fedora_server_iso():
    base = "https://dl.fedoraproject.org/pub/fedora/linux/releases/"
    v = sorted(links(base, r'href="(\d+)/"'), key=int)[-1]
    d = f"{base}{v}/Server/x86_64/iso/"
    files = links(d, r'href="([^"?/]+)"')
    iso = next(f for f in files if re.fullmatch(r"Fedora-Server-dvd-x86_64-[\d.-]+\.iso", f))
    s = sums(get(d + next(f for f in files if f.endswith("CHECKSUM"))))
    return v, d + iso, s[iso]


def fedora_server():
    v, url, sha = fedora_server_iso()
    return system("fedora-server", "Fedora Server", "#51A2DA", "server", [image(f"fedora-server-{v}", f"Fedora Server {v}", [], url, sha)])


def oracle():
    page = get("https://yum.oracle.com/oracle-linux-isos.html")
    out = []
    for major in ("10", "9"):
        u = sorted(set(re.findall(rf"OracleLinux-R{major}-U(\d+)-x86_64-dvd\.iso", page)), key=int)
        if not u:
            continue
        n = f"OracleLinux-R{major}-U{u[-1]}-x86_64-dvd.iso"
        s = sums(get(f"https://linux.oracle.com/security/gpg/checksum/OracleLinux-R{major}-U{u[-1]}-Server-x86_64.checksum"))
        url = f"https://yum.oracle.com/ISOS/OracleLinux/OL{major}/u{u[-1]}/x86_64/{n}"
        out.append(image(f"oracle-{major}.{u[-1]}", f"Oracle Linux {major}.{u[-1]}", [("version", f"{major}.{u[-1]}")], url, s[n]))
    return system("oracle", "Oracle Linux", "#C74634", "server", out)


def zimaos():
    tag, assets = github("IceWhaleTech/ZimaOS")
    n = next(n for n in assets if n.endswith("_installer.img"))
    url, size, sha = assets[n]
    im = image(f"zimaos-{tag}", f"ZimaOS {tag}", [], url, sha)
    im["size"] = size
    return system("zimaos", "ZimaOS", "#2B8CFF", "nas", [im])


def xcpng():
    base = "https://updates.xcp-ng.org/isos/"
    for major in reversed(sorted(links(base, r'href="(\d+\.\d+)/"'), key=vkey)):
        try:
            s = sums(get(f"{base}{major}/SHA256SUMS"))
        except Exception:
            continue
        isos = sorted((n for n in s if re.fullmatch(r"xcp-ng-[\d.]+-\d+\.iso", n)), key=vkey)
        if isos:
            n = isos[-1]
            ver = re.search(r"xcp-ng-([\d.]+)-", n).group(1)
            return system("xcpng", "XCP-ng", "#00A0DF", "virtualization", [image(f"xcpng-{ver}", f"XCP-ng {ver}", [], f"{base}{major}/{n}", s[n])])
    raise RuntimeError("no XCP-ng release")


def immortalwrt():
    base = "https://downloads.immortalwrt.org/releases/"
    v = sorted(links(base, r'href="(\d+\.\d+\.\d+)/"'), key=vkey)[-1]
    d = f"{base}{v}/targets/x86/64/"
    s = sums(get(d + "sha256sums"))
    n = f"immortalwrt-{v}-x86-64-generic-squashfs-combined-efi.img.gz"
    return system("immortalwrt", "ImmortalWrt", "#E2453C", "router",
                  [compressed(image(f"immortalwrt-{v}", f"ImmortalWrt {v} (UEFI)", [], d + n, s[n]), "gzip")])


def opnsense():
    base = "https://pkg.opnsense.org/releases/mirror/"
    v = sorted(set(re.findall(r"OPNsense-([\d.]+)-checksums-amd64\.sha256", get(base))), key=vkey)[-1]
    s = sums(get(f"{base}OPNsense-{v}-checksums-amd64.sha256"))
    n = f"OPNsense-{v}-vga-amd64.img.bz2"
    return system("opnsense", "OPNsense", "#D94F00", "router",
                  [compressed(image(f"opnsense-{v}", f"OPNsense {v}", [], base + n, s[n]), "bzip2")])


def vyos():
    tag, assets = github("vyos/vyos-nightly-build")
    n = next(n for n in assets if n.endswith("-generic-amd64.iso"))
    url, size, sha = assets[n]
    im = image(f"vyos-{tag}", f"VyOS {tag.split('-')[0]} rolling", [], url, sha)
    im["size"] = size
    return system("vyos", "VyOS", "#1E6BB8", "router", [im])


def kali():
    base = "https://cdimage.kali.org/current/"
    s = sums(get(base + "SHA256SUMS"))
    n = next(n for n in s if re.fullmatch(r"kali-linux-[\d.]+-installer-amd64\.iso", n))
    v = re.search(r"kali-linux-([\d.]+)-", n).group(1)
    return system("kali", "Kali Linux", "#557C94", "security", [image(f"kali-{v}", f"Kali Linux {v}", [], base + n, s[n])])


def tails():
    with urllib.request.urlopen(urllib.request.Request("https://tails.net/install/v2/Tails/amd64/stable/latest.json", headers=UA), timeout=60) as r:
        j = json.load(r)
    inst = j["installations"][0]
    f = next(t for p in inst["installation-paths"] if p.get("type") == "img" for t in p["target-files"])
    im = image(f"tails-{inst['version']}", f"Tails {inst['version']}", [], f["url"], f["sha256"])
    im["size"] = f["size"]
    return system("tails", "Tails", "#56347C", "security", [im])


def gparted():
    s = sums(get("https://gparted.org/gparted-live/stable/CHECKSUMS.TXT"))
    n = next(n for n in s if re.fullmatch(r"gparted-live-[\d.-]+-amd64\.iso", n))
    v = re.search(r"gparted-live-([\d.-]+)-amd64", n).group(1)
    url = f"https://downloads.sourceforge.net/project/gparted/gparted-live-stable/{v}/{n}"
    return system("gparted", "GParted Live", "#C4351F", "tools", [image(f"gparted-{v}", f"GParted Live {v}", [], url, s[n])])


def systemrescue():
    page = get("https://www.system-rescue.org/Download/")
    v = sorted(set(re.findall(r"systemrescue-([\d.]+)-amd64\.iso", page)), key=vkey)[-1]
    url = f"https://fastly-cdn.system-rescue.org/releases/{v}/systemrescue-{v}-amd64.iso"
    sha = get(url + ".sha256").split()[0]
    return system("sysrescue", "SystemRescue", "#3C7DD9", "tools", [image(f"sysrescue-{v}", f"SystemRescue {v}", [], url, sha)])


def alpine():
    base = "https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/x86_64/"
    out = []
    for rel in get(base + "latest-releases.yaml").split("-\n"):
        f = dict(re.findall(r"^\s*(\w+):\s*(.+?)\s*$", rel, re.M))
        label = {"alpine-standard": "Standard", "alpine-extended": "Extended"}.get(f.get("flavor"))
        if label and f.get("file", "").endswith(".iso"):
            im = image(f"alpine-{f['version']}-{label.lower()}", f"Alpine Linux {f['version']} {label}", [("edition", label)],
                       base + f["file"], f["sha256"])
            im["size"] = int(f["size"])
            out.append(im)
    return system("alpine", "Alpine Linux", "#0D597F", "server", out)


def nixos():
    import datetime
    y = datetime.date.today().year % 100
    for v in (f"{y}.11", f"{y}.05", f"{y - 1}.11", f"{y - 1}.05"):
        try:
            line = get(f"https://channels.nixos.org/nixos-{v}/latest-nixos-minimal-x86_64-linux.iso.sha256").split()
        except Exception:
            continue
        if len(line) == 2 and re.fullmatch(r"[0-9a-f]{64}", line[0]):
            build = re.search(r"nixos-minimal-([\d.]+)\.[0-9a-f]+-x86_64-linux\.iso", line[1]).group(1)
            path = line[1].split("nixos-minimal-")[1].rsplit("-x86_64-linux.iso", 1)[0]
            url = f"https://releases.nixos.org/nixos/{v}/nixos-{path}/{line[1]}"
            return system("nixos", "NixOS", "#5277C3", "server", [image(f"nixos-{build}", f"NixOS {v} Minimal", [], url, line[0])])
    raise RuntimeError("no NixOS release")


def lubuntu():
    return flavour("lubuntu", "Lubuntu", "#0068C8", "lubuntu")


def budgie():
    return flavour("budgie", "Ubuntu Budgie", "#6F7FAF", "ubuntu-budgie")


def kylin():
    return flavour("ubuntukylin", "Ubuntu Kylin", "#E95420", "ubuntukylin")


def studio():
    return flavour("ubuntustudio", "Ubuntu Studio", "#009BF9", "ubuntustudio")


def deepin():
    base = "https://cdimage.deepin.com/releases/"
    for v in reversed(sorted(links(base, r'href="(\d+\.\d+\.\d+)/"'), key=vkey)):
        try:
            s = sums(get(f"{base}{v}/amd64/SHA256SUMS"))
        except Exception:
            continue
        n = next((n for n in s if re.fullmatch(r"deepin-desktop-community-[\d.]+-amd64\.iso", n)), None)
        if n:
            return system("deepin", "deepin", "#007CFF", "desktop", [image(f"deepin-{v}", f"deepin {v}", [], f"{base}{v}/amd64/{n}", s[n])])
    raise RuntimeError("no deepin release")


def mx():
    page = get("https://sourceforge.net/projects/mx-linux/files/Final/Xfce/")
    n = sorted(set(re.findall(r"MX-[\d.]+_Xfce_x64\.iso(?=[/\"])", page)), key=vkey)[-1]
    sha = get(f"https://sourceforge.net/projects/mx-linux/files/Final/Xfce/{n}.sha256/download").split()[0]
    v = re.search(r"MX-([\d.]+)_", n).group(1)
    url = f"https://downloads.sourceforge.net/project/mx-linux/Final/Xfce/{n}"
    return system("mx", "MX Linux", "#2B2B2B", "desktop", [image(f"mx-{v}", f"MX Linux {v} Xfce", [], url, sha)])


def cachyos():
    page = get("https://cachyos.org/download/")
    url = sorted(set(re.findall(r"https://iso\.cachyos\.org/desktop/\d+/cachyos-desktop-linux-\d+\.iso", page)), key=vkey)[-1]
    sha = get(url + ".sha256").split()[0]
    v = re.search(r"linux-(\d+)\.iso", url).group(1)
    return system("cachyos", "CachyOS", "#00AA88", "desktop", [image(f"cachyos-{v}", f"CachyOS {v}", [], url, sha)])


def bazzite():
    url = "https://download.bazzite.gg/bazzite-stable-amd64.iso"
    sha = get(url + "-CHECKSUM").split()[0]
    return system("bazzite", "Bazzite", "#8A5CF6", "desktop", [image(f"bazzite-{sha[:12]}", "Bazzite (stable)", [], url, sha)])


def openeuler():
    base = "https://repo.openeuler.org/"
    for v in reversed(sorted(links(base, r'href="(openEuler-[\d.]+-LTS(?:-SP\d)?)/"'), key=vkey)):
        n = f"{v}-x86_64-dvd.iso"
        try:
            sha = get(f"{base}{v}/ISO/x86_64/{n}.sha256sum").split()[0]
        except Exception:
            continue
        if re.fullmatch(r"[0-9a-f]{64}", sha):
            name = v.replace("openEuler-", "openEuler ").replace("-LTS", " LTS").replace("-SP", " SP")
            return system("openeuler", "openEuler", "#002FA7", "server", [image(v.lower(), name, [], f"{base}{v}/ISO/x86_64/{n}", sha)])
    raise RuntimeError("no openEuler release")


def freebsd():
    base = "https://download.freebsd.org/releases/ISO-IMAGES/"
    v = sorted(links(base, r'href="(\d+\.\d+)/"'), key=vkey)[-1]
    s = sums(get(f"{base}{v}/CHECKSUM.SHA256-FreeBSD-{v}-RELEASE-amd64"))
    n = f"FreeBSD-{v}-RELEASE-amd64-memstick.img"
    return system("freebsd", "FreeBSD", "#AB2B28", "server", [image(f"freebsd-{v}", f"FreeBSD {v}", [], f"{base}{v}/{n}", s[n])])


def clonezilla():
    s = sums(get("https://clonezilla.org/downloads/stable/data/CHECKSUMS.TXT"))
    n = next(n for n in s if re.fullmatch(r"clonezilla-live-[\d.-]+-amd64\.iso", n))
    v = re.search(r"clonezilla-live-([\d.-]+)-amd64", n).group(1)
    url = f"https://free.nchc.org.tw/clonezilla-live/stable/{n}"  # NCHC, where Clonezilla is made
    return system("clonezilla", "Clonezilla", "#E9A21A", "tools", [image(f"clonezilla-{v}", f"Clonezilla {v}", [], url, s[n])])


def rescuezilla():
    tag, assets = github("rescuezilla/rescuezilla")
    n = sorted(n for n in assets if re.fullmatch(r"rescuezilla-[\d.]+-64bit\.\w+\.iso", n))[-1]  # the newest Ubuntu base
    url, size, sha = assets[n]
    im = image(f"rescuezilla-{tag}", f"Rescuezilla {tag}", [], url, sha)
    im["size"] = size
    return system("rescuezilla", "Rescuezilla", "#1F7A4D", "tools", [im])


def windows():
    # Microsoft offers no lasting download link and its license doesn't allow hosting the ISO: the user downloads it
    # from Microsoft's page and opens it here, where it is made into an installer drive
    s = system("windows", "Windows 11", "#0078D4", "windows", [])
    s["page"] = "https://www.microsoft.com/software-download/windows11"
    return s


def windows10():
    s = system("windows10", "Windows 10", "#0078D4", "windows", [])
    s["page"] = "https://www.microsoft.com/software-download/windows10ISO"
    return s


SYSTEMS = [
    yesnas, truenas, openmediavault, zimaos,                                                    # NAS
    ubuntu, debian, fedora, mint, arch, opensuse, manjaro, popos, kubuntu, xubuntu,             # Linux desktop
    lubuntu, budgie, kylin, studio, deepin, mx, cachyos, bazzite,
    ubuntu_server, rocky, alma, centos, fedora_server, oracle, alpine, nixos, openeuler, freebsd,  # server
    proxmox, xcpng,                                                                             # virtualization
    openwrt, immortalwrt, opnsense, vyos,                                                       # router
    kali, tails,                                                                                # security
    gparted, systemrescue, clonezilla, rescuezilla,                                             # tools
    windows, windows10,                                                                         # Windows
]
CATEGORIES = ["nas", "desktop", "server", "virtualization", "router", "security", "tools", "windows"]


def main():
    out = Path(sys.argv[1] if len(sys.argv) > 1 else "build/catalog/catalog.json")
    systems = []
    for f in SYSTEMS:
        try:
            s = f()
        except Exception as e:  # one site being down must not hold back the rest
            print(f"{f.__name__}: skipped ({e})", file=sys.stderr)
            continue
        if s and (s["images"] or s.get("soon") or s.get("page")):
            systems.append(s)

    def measure(im):
        try:
            return size(im["url"])
        except Exception as e:
            print(f"{im['title']}: skipped, {im['url']} ({e})", file=sys.stderr)
            return 0

    todo = [im for s in systems for im in s["images"] if "size" not in im]
    with ThreadPoolExecutor(8) as pool:
        for im, n in zip(todo, pool.map(measure, todo)):
            im["size"] = n
    for s in systems:
        s["images"] = [im for im in s["images"] if im["size"] > 0]
    systems = [s for s in systems if s["images"] or s.get("soon") or s.get("page")]
    systems.sort(key=lambda s: CATEGORIES.index(s["category"]))
    for s in systems:
        if not s.get("icon"):
            s["icon"] = icon(s["id"])
    for c in CATEGORIES:
        n = sum(s["category"] == c for s in systems)
        if n % 2:
            print(f"note: {c} has {n} systems, an odd number: More will show a gap", file=sys.stderr)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps({"systems": systems}, indent=1, ensure_ascii=False) + "\n")
    for s in systems:
        print(f"{s['category']:>14}  {s['name']}: " + (", ".join(im["title"] for im in s["images"]) or ("from " + s["page"] if s.get("page") else "coming later")))
    print(f"→ {out}")


if __name__ == "__main__":
    main()
