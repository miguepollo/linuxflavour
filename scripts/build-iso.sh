#!/bin/bash
# Build a bootable ISO for VirtualBox and other hypervisors.
# The default boot entry installs this flavour on the first disk and stays up.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"
cd "$ROOT"

if [ ! -f "$ISO" ]; then
    echo "Debian ISO is missing. Run scripts/prepare-installer.sh" >&2
    exit 1
fi

python3 - << 'PY'
import json
import shutil
import tarfile
import urllib.request
from pathlib import Path

root = Path("build/host")
cache = Path("build/pkg-cache")
mirror = "https://geo.mirror.pkgbuild.com"
names = ("libburn", "libisofs", "libisoburn")

def info(name: str) -> dict:
    url = f"https://archlinux.org/packages/search/json/?name={name}"
    request = urllib.request.Request(url, headers={"User-Agent": "linuxflavour-bootstrap"})
    with urllib.request.urlopen(request, timeout=60) as response:
        payload = json.load(response)
    exact = [item for item in payload.get("results") or [] if item.get("pkgname") == name]
    if not exact:
        raise SystemExit(f"Arch package not found: {name}")
    return exact[0]

def download(item: dict) -> Path:
    cache.mkdir(parents=True, exist_ok=True)
    destination = cache / item["filename"]
    if destination.exists() and destination.stat().st_size > 0:
        return destination
    url = f"{mirror}/{item['repo']}/os/x86_64/{item['filename']}"
    print(f"download {item['filename']}")
    request = urllib.request.Request(url, headers={"User-Agent": "linuxflavour-bootstrap"})
    with urllib.request.urlopen(request, timeout=120) as response, destination.open("wb") as handle:
        shutil.copyfileobj(response, handle)
    return destination

def extract(archive: Path) -> None:
    print(f"extract {archive.name}")
    with tarfile.open(archive) as tar:
        members = []
        for member in tar.getmembers():
            if (member.issym() or member.islnk()) and member.linkname.startswith("/"):
                continue
            members.append(member)
        tar.extractall(root, members=members, filter="data")

root.mkdir(parents=True, exist_ok=True)
for name in names:
    extract(download(info(name)))
binary = root / "usr" / "bin" / "xorriso"
bindir = root / "bin"
bindir.mkdir(parents=True, exist_ok=True)
wrapper = bindir / "xorriso"
wrapper.write_text(
    "#!/bin/sh\n"
    "here=$(CDPATH= cd -- \"$(dirname \"$0\")\" && pwd)\n"
    "export LD_LIBRARY_PATH=\"$here/../usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}\"\n"
    "exec \"$here/../usr/bin/xorriso\" \"$@\"\n"
)
wrapper.chmod(0o755)
if not binary.exists():
    raise SystemExit("xorriso was not extracted")
PY

bash "$ROOT/scripts/make-initrd.sh" interactive

work="$BUILD/installer-work/iso-edit"
rm -rf "$work"
mkdir -p "$work/isolinux" "$work/boot/grub"
bsdtar -xf "$ISO" -C "$work" isolinux/isolinux.cfg isolinux/gtk.cfg isolinux/txt.cfg boot/grub/grub.cfg md5sum.txt
chmod -R u+w "$work"

python3 - "$work" << 'PY'
import pathlib
import sys

work = pathlib.Path(sys.argv[1])

isolinux = (work / "isolinux" / "isolinux.cfg").read_text()
isolinux = isolinux.replace("timeout 0", "timeout 50", 1)
(work / "isolinux" / "isolinux.cfg").write_text(isolinux)

gtk = (work / "isolinux" / "gtk.cfg").read_text()
gtk = gtk.replace("default installgui\n", "", 1)
gtk = gtk.replace("\tmenu default\n", "", 1)
(work / "isolinux" / "gtk.cfg").write_text(gtk)

(work / "isolinux" / "txt.cfg").write_text(
    "label install\n"
    "\tmenu default\n"
    "\tmenu label ^Install flavour\n"
    "\tkernel /install.amd/vmlinuz\n"
    "\tappend auto=true priority=critical vga=788 initrd=/install.amd/initrd.gz preseed/file=/preseed.cfg --- \n"
)

grub_path = work / "boot" / "grub" / "grub.cfg"
grub = grub_path.read_text()
entry = (
    "set default=0\n"
    "set timeout=5\n"
    "\n"
    "menuentry --hotkey=f 'Install flavour' {\n"
    "    set background_color=black\n"
    "    linux    /install.amd/vmlinuz auto=true priority=critical vga=788 preseed/file=/preseed.cfg ---\n"
    "    initrd   /install.amd/initrd.gz\n"
    "}\n"
)
needle = "menuentry --hotkey=g 'Graphical install' {"
if needle not in grub:
    raise SystemExit("grub.cfg has no graphical install entry")
grub_path.write_text(grub.replace(needle, entry + needle, 1))
PY

python3 - "$work/md5sum.txt" "$work" "$BUILD/initrd-interactive.gz" << 'PY'
import hashlib
import pathlib
import sys

checksums = pathlib.Path(sys.argv[1])
work = pathlib.Path(sys.argv[2])
initrd = pathlib.Path(sys.argv[3])
files = {
    "./boot/grub/grub.cfg": work / "boot" / "grub" / "grub.cfg",
    "./isolinux/isolinux.cfg": work / "isolinux" / "isolinux.cfg",
    "./isolinux/gtk.cfg": work / "isolinux" / "gtk.cfg",
    "./isolinux/txt.cfg": work / "isolinux" / "txt.cfg",
    "./install.amd/initrd.gz": initrd,
}

def digest(path: pathlib.Path) -> str:
    hasher = hashlib.md5()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            hasher.update(chunk)
    return hasher.hexdigest()

new_hashes = {name: digest(path) for name, path in files.items()}
lines = []
for line in checksums.read_text().splitlines():
    if not line.strip():
        continue
    _, name = line.split(None, 1)
    if name in new_hashes:
        lines.append(f"{new_hashes.pop(name)}  {name}")
    else:
        lines.append(line)
required = {"./boot/grub/grub.cfg", "./install.amd/initrd.gz"}
missing = sorted(required & set(new_hashes))
if missing:
    raise SystemExit(f"md5sum.txt has no entry for {', '.join(missing)}")
checksums.write_text("\n".join(lines) + "\n")
PY

out="$BUILD/flavour-${DEBIAN_VERSION}-amd64.iso"
rm -f "$out"
echo "writing $out"
"$BUILD/host/bin/xorriso" \
    -indev "$ISO" \
    -outdev "$out" \
    -map "$BUILD/initrd-interactive.gz" /install.amd/initrd.gz \
    -map "$work/isolinux/isolinux.cfg" /isolinux/isolinux.cfg \
    -map "$work/isolinux/gtk.cfg" /isolinux/gtk.cfg \
    -map "$work/isolinux/txt.cfg" /isolinux/txt.cfg \
    -map "$work/boot/grub/grub.cfg" /boot/grub/grub.cfg \
    -map "$work/md5sum.txt" /md5sum.txt \
    -boot_image any replay
echo "iso ready: $out"
