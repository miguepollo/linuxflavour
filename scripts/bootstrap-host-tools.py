#!/usr/bin/env python3
"""Download QEMU and OVMF into build/host so phase 1 does not need root."""

from __future__ import annotations

import json
import shutil
import subprocess
import sys
import tarfile
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
HOST = ROOT / "build" / "host"
CACHE = ROOT / "build" / "pkg-cache"
MIRROR = "https://geo.mirror.pkgbuild.com"
API = "https://archlinux.org/packages/search/json/?name={name}"
# Runtime libraries come from the host. These packages are the QEMU bits
# that a desktop install does not already provide.
SEEDS = (
    "qemu-system-x86",
    "qemu-common",
    "qemu-img",
    "qemu-system-x86-firmware",
    "edk2-ovmf",
    "seabios",
)
# Shared libraries that are not part of a default desktop install.
LIBRARIES = (
    "capstone",
    "rdma-core",
    "libslirp",
    "vde2",
    "libxdp",
    "libcbor",
    "ndctl",
    "dtc",
    "libaio",
)


def fetch_json(url: str) -> dict:
    request = urllib.request.Request(url, headers={"User-Agent": "linuxflavour-bootstrap"})
    with urllib.request.urlopen(request, timeout=60) as response:
        return json.load(response)


def package_info(name: str) -> dict:
    payload = fetch_json(API.format(name=name))
    results = payload.get("results") or []
    exact = [
        item
        for item in results
        if item.get("pkgname") == name and item.get("repo") in ("core", "extra")
    ]
    if not exact:
        exact = [item for item in results if item.get("pkgname") == name]
    if not exact:
        raise SystemExit(f"Arch package not found: {name}")
    return exact[0]


def download(info: dict) -> Path:
    CACHE.mkdir(parents=True, exist_ok=True)
    filename = info["filename"]
    destination = CACHE / filename
    if destination.exists() and destination.stat().st_size > 0:
        return destination
    url = f"{MIRROR}/{info['repo']}/os/x86_64/{filename}"
    print(f"download {filename}")
    request = urllib.request.Request(url, headers={"User-Agent": "linuxflavour-bootstrap"})
    with urllib.request.urlopen(request, timeout=120) as response, destination.open("wb") as handle:
        shutil.copyfileobj(response, handle)
    return destination


def extract(archive: Path) -> None:
    print(f"extract {archive.name}")
    with tarfile.open(archive) as tar:
        members = []
        for member in tar.getmembers():
            if member.issym() or member.islnk():
                if member.linkname.startswith("/"):
                    print(f"skip absolute link {member.name} -> {member.linkname}")
                    continue
            members.append(member)
        tar.extractall(HOST, members=members, filter="data")


def write_wrapper(tool: str) -> None:
    binary = HOST / "usr" / "bin" / tool
    if not binary.exists():
        raise SystemExit(f"missing {binary}")
    bindir = HOST / "bin"
    bindir.mkdir(parents=True, exist_ok=True)
    wrapper = bindir / tool
    wrapper.write_text(
        "#!/bin/sh\n"
        "here=$(CDPATH= cd -- \"$(dirname \"$0\")\" && pwd)\n"
        "export LD_LIBRARY_PATH=\"$here/../usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}\"\n"
        f"exec \"$here/../usr/bin/{tool}\" \"$@\"\n"
    )
    wrapper.chmod(0o755)


def main() -> None:
    HOST.mkdir(parents=True, exist_ok=True)
    packages = [package_info(name) for name in SEEDS + LIBRARIES]
    print(f"packages: {len(packages)}")
    for info in packages:
        extract(download(info))
    write_wrapper("qemu-system-x86_64")
    write_wrapper("qemu-img")
    version = subprocess.run(
        [str(HOST / "bin" / "qemu-system-x86_64"), "--version"],
        check=False,
        capture_output=True,
        text=True,
    )
    if version.returncode != 0:
        sys.stderr.write(version.stderr)
        sys.stderr.write(version.stdout)
        raise SystemExit("qemu-system-x86_64 failed to start")
    print(version.stdout.splitlines()[0])


if __name__ == "__main__":
    main()
