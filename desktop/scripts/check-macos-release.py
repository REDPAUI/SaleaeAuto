#!/usr/bin/env python3
"""macOS 发布包硬性检查。

检查项：
- Info.plist 的 NSPrincipalClass 必须是 LCL 的 TCocoaApplication
- 主程序、libenergy、内置控制器的 x86_64/arm64 双切片
- 每个切片的最低系统版本不高于目标（Intel 10.15 / arm64 11.0）
- 每个 Mach-O 切片都有代码签名
- 主程序签名 identifier 为 com.w52bai.saleae.capture
- bundle 包含 Contents/_CodeSignature/CodeResources

不依赖 macOS 工具，可在 Windows/Linux 构建机上运行，作为出包前门禁。
"""
from __future__ import annotations

import plistlib
import struct
import sys
from pathlib import Path

CPU_X86_64 = 0x01000007
CPU_ARM64 = 0x0100000C
BUNDLE_ID = "com.w52bai.saleae.capture"
TARGET_MINOS = {CPU_X86_64: (10, 15, 0), CPU_ARM64: (11, 0, 0)}


class CheckError(Exception):
    pass


def parse_slice(data: bytes) -> dict:
    magic = struct.unpack_from("<I", data, 0)[0]
    if magic != 0xFEEDFACF:
        raise CheckError("not a 64-bit Mach-O slice")
    cpu_type = struct.unpack_from("<i", data, 4)[0]
    ncmds = struct.unpack_from("<I", data, 16)[0]
    off = 32
    minos = None
    signature = None
    for _ in range(ncmds):
        cmd, cmdsize = struct.unpack_from("<II", data, off)
        if cmd == 0x32:  # LC_BUILD_VERSION
            _, version, _ = struct.unpack_from("<III", data, off + 8)
            minos = (version >> 16, (version >> 8) & 0xFF, version & 0xFF)
        elif cmd == 0x24:  # LC_VERSION_MIN_MACOSX
            version, _ = struct.unpack_from("<II", data, off + 8)
            minos = (version >> 16, (version >> 8) & 0xFF, version & 0xFF)
        elif cmd == 0x1D:  # LC_CODE_SIGNATURE
            dataoff, datasize = struct.unpack_from("<II", data, off + 8)
            signature = (dataoff, datasize)
        off += cmdsize
    return {"cpu": cpu_type & 0xFFFFFFFF, "minos": minos, "signature": signature}


def code_directory_identifier(data: bytes, signature: tuple[int, int]) -> str:
    dataoff, datasize = signature
    blob = data[dataoff : dataoff + datasize]
    magic, _length, count = struct.unpack_from(">III", blob, 0)
    if magic != 0xFADE0CC0:
        raise CheckError("invalid code signature SuperBlob")
    for i in range(count):
        slot_type, slot_off = struct.unpack_from(">II", blob, 12 + i * 8)
        if slot_type != 0:
            continue
        cd = blob[slot_off:]
        cd_magic = struct.unpack_from(">I", cd, 0)[0]
        if cd_magic != 0xFADE0C02:
            raise CheckError("invalid CodeDirectory")
        ident_offset = struct.unpack_from(">I", cd, 20)[0]
        end = cd.find(b"\0", ident_offset)
        return cd[ident_offset:end].decode("utf-8", "replace")
    raise CheckError("CodeDirectory not found")


def load_macho(path: Path) -> dict[int, dict]:
    data = path.read_bytes()
    magic = struct.unpack_from(">I", data, 0)[0]
    if magic != 0xCAFEBABE:
        slice_data = data
        info = parse_slice(slice_data)
        info["identifier"] = (
            code_directory_identifier(slice_data, info["signature"])
            if info["signature"]
            else None
        )
        return {info["cpu"]: info}
    count = struct.unpack_from(">I", data, 4)[0]
    result = {}
    for i in range(count):
        cpu, _sub, off, size, _align = struct.unpack_from(">iiIII", data, 8 + i * 20)
        slice_data = data[off : off + size]
        info = parse_slice(slice_data)
        info["identifier"] = (
            code_directory_identifier(slice_data, info["signature"])
            if info["signature"]
            else None
        )
        result[cpu & 0xFFFFFFFF] = info
    return result


def check_macho(path: Path, require_identifier: bool = False) -> None:
    rel = path.name
    slices = load_macho(path)
    for cpu, label in ((CPU_X86_64, "x86_64"), (CPU_ARM64, "arm64")):
        info = slices.get(cpu)
        if info is None:
            raise CheckError(f"{rel}: missing {label} slice")
        if info["minos"] is None:
            raise CheckError(f"{rel} {label}: missing minimum system version")
        if info["minos"] > TARGET_MINOS[cpu]:
            raise CheckError(
                f"{rel} {label}: minOS {info['minos']} exceeds target {TARGET_MINOS[cpu]}"
            )
        if info["signature"] is None:
            raise CheckError(f"{rel} {label}: missing code signature")
        if require_identifier and info["identifier"] != BUNDLE_ID:
            raise CheckError(
                f"{rel} {label}: signature identifier={info['identifier']} (expected {BUNDLE_ID})"
            )


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: check-macos-release.py <SaleaeCaptureController.app>", file=sys.stderr)
        return 2
    app = Path(sys.argv[1])
    if not app.is_dir():
        print(f"app bundle not found: {app}", file=sys.stderr)
        return 2
    try:
        info = plistlib.loads((app / "Contents/Info.plist").read_bytes())
        if info.get("NSPrincipalClass") != "TCocoaApplication":
            raise CheckError(
                f"NSPrincipalClass={info.get('NSPrincipalClass')!r} (must be TCocoaApplication)"
            )
        if str(info.get("LSMinimumSystemVersion")) != "10.15":
            raise CheckError(
                f"LSMinimumSystemVersion={info.get('LSMinimumSystemVersion')!r} (expected 10.15)"
            )
        if not (app / "Contents/_CodeSignature/CodeResources").is_file():
            raise CheckError("missing Contents/_CodeSignature/CodeResources")

        check_macho(app / "Contents/MacOS/SaleaeCaptureController", require_identifier=True)
        check_macho(app / "Contents/Frameworks/libenergy.dylib")
        check_macho(app / "Contents/Resources/capture-controller")
    except (CheckError, OSError, ValueError, struct.error) as exc:
        print(f"macOS release check failed: {exc}", file=sys.stderr)
        return 1

    print("macOS release check passed: TCocoaApplication + Universal2 + per-slice signatures + bundle signature")
    return 0


if __name__ == "__main__":
    sys.exit(main())
