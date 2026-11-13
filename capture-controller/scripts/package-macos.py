#!/usr/bin/env python3
"""Build the macOS .app bundles for arm64 and x86_64 and zip them.

The zip entries are written with explicit Unix modes so the executable inside
the .app keeps its +x bit when extracted on macOS. The bundles are unsigned.
"""

from __future__ import annotations

import argparse
import hashlib
import os
import re
import shutil
import stat
import subprocess
import sys
import time
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DIST = ROOT / "dist"
TARGETS = (("arm64", "arm64"), ("amd64", "x86_64"))

INFO_PLIST = """<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleDevelopmentRegion</key>
    <string>zh_CN</string>
    <key>CFBundleDisplayName</key>
    <string>Saleae 自动抓波控制器</string>
    <key>CFBundleExecutable</key>
    <string>capture-controller</string>
    <key>CFBundleIdentifier</key>
    <string>com.w52bai.saleae-capture-controller</string>
    <key>CFBundleInfoDictionaryVersion</key>
    <string>6.0</string>
    <key>CFBundleName</key>
    <string>Capture Controller</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>{version}</string>
    <key>CFBundleVersion</key>
    <string>{version}</string>
    <key>LSApplicationCategoryType</key>
    <string>public.app-category.developer-tools</string>
    <key>LSMinimumSystemVersion</key>
    <string>11.0</string>
    <key>NSHighResolutionCapable</key>
    <true/>
    <key>NSPrincipalClass</key>
    <string>NSApplication</string>
</dict>
</plist>
"""


def app_version() -> str:
    text = (ROOT / "cmd" / "capture-controller" / "main.go").read_text(encoding="utf-8")
    match = re.search(r'const version = "([^"]+)"', text)
    if not match:
        raise SystemExit("cannot read version from cmd/capture-controller/main.go")
    return match.group(1)


def add_dir(zf: zipfile.ZipFile, name: str, mode: int) -> None:
    info = zipfile.ZipInfo(name.rstrip("/") + "/", date_time=time.localtime()[:6])
    info.create_system = 3
    info.external_attr = ((stat.S_IFDIR | mode) << 16) | 0x10
    info.compress_type = zipfile.ZIP_STORED
    zf.writestr(info, b"")


def zip_app(app_dir: Path, zip_path: Path) -> None:
    if zip_path.exists():
        zip_path.unlink()
    base = app_dir.name
    with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
        add_dir(zf, base, 0o755)
        for path in sorted(app_dir.rglob("*")):
            rel = path.relative_to(app_dir).as_posix()
            arc = f"{base}/{rel}"
            if path.is_dir():
                add_dir(zf, arc, 0o755)
                continue
            mode = 0o755 if path.name == "capture-controller" else 0o644
            info = zipfile.ZipInfo(arc, date_time=time.localtime(path.stat().st_mtime)[:6])
            info.create_system = 3
            info.external_attr = (stat.S_IFREG | mode) << 16
            info.compress_type = zipfile.ZIP_DEFLATED
            zf.writestr(info, path.read_bytes(), compresslevel=9)


def run(cmd: list[str], env: dict[str, str]) -> None:
    print("==> " + " ".join(cmd))
    subprocess.run(cmd, cwd=ROOT, env=env, check=True)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--skip-tests", action="store_true")
    parser.add_argument("--go", default=None, help="path to the go executable")
    args = parser.parse_args()

    go = args.go or shutil.which("go")
    if not go:
        raise SystemExit("go was not found; pass --go <path-to-go> or add it to PATH")

    version = app_version()
    env = os.environ.copy()
    if not args.skip_tests:
        run([go, "test", "-mod=vendor", "./..."], env)

    DIST.mkdir(parents=True, exist_ok=True)
    for arch, label in TARGETS:
        target = f"darwin-{arch}"
        out_dir = DIST / target
        out_dir.mkdir(parents=True, exist_ok=True)
        app_dir = out_dir / "capture-controller.app"
        if app_dir.exists():
            shutil.rmtree(app_dir)
        macos_dir = app_dir / "Contents" / "MacOS"
        resources_dir = app_dir / "Contents" / "Resources"
        macos_dir.mkdir(parents=True)
        resources_dir.mkdir(parents=True)
        binary = macos_dir / "capture-controller"
        build_env = env.copy()
        build_env.update(CGO_ENABLED="0", GOOS="darwin", GOARCH=arch)
        run([
            go, "build", "-mod=vendor", "-trimpath", "-ldflags", "-s -w",
            "-o", str(binary), "./cmd/capture-controller",
        ], build_env)
        os.chmod(binary, 0o755)
        (app_dir / "Contents" / "Info.plist").write_text(
            INFO_PLIST.format(version=version), encoding="utf-8"
        )
        (app_dir / "Contents" / "PkgInfo").write_text("APPL????", encoding="ascii")

        zip_path = DIST / f"capture-controller-macos-{label}-v{version}.zip"
        zip_app(app_dir, zip_path)
        digest = hashlib.sha256(zip_path.read_bytes()).hexdigest().upper()
        print(f"macOS {label}: {zip_path}")
        print(f"  app:    {app_dir}")
        print(f"  sha256: {digest}")

    print("")
    print("Bundles are unsigned. On macOS use right-click > Open, or run:")
    print('  xattr -cr "capture-controller.app"')
    return 0


if __name__ == "__main__":
    sys.exit(main())
