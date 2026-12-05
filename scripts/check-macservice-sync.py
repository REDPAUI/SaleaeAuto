#!/usr/bin/env python3
"""检查 controller 与 macOS 服务副本是否一致。

macOS 11 目标需要较旧的 Go 工具链，因此 desktop/macservice 保留了
capture-controller/internal 的编译副本。修改任一侧内部包后运行本脚本，
避免两份实现长期漂移。
"""
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parent.parent
CONTROLLER = ROOT / "capture-controller" / "internal"
MACSERVICE = ROOT / "desktop" / "macservice" / "internal"


def files(base: Path) -> dict[str, Path]:
    return {str(p.relative_to(base)): p for p in base.rglob("*") if p.is_file()}


def normalized(path: Path) -> bytes:
    return path.read_bytes().replace(b"\r\n", b"\n")


def main() -> int:
    left, right = files(CONTROLLER), files(MACSERVICE)
    problems: list[str] = []
    for name in sorted(set(left) - set(right)):
        problems.append(f"Only in controller: {name}")
    for name in sorted(set(right) - set(left)):
        problems.append(f"Only in macservice: {name}")
    for name in sorted(set(left) & set(right)):
        if normalized(left[name]) != normalized(right[name]):
            problems.append(f"Content differs: {name}")
    if problems:
        print("macservice and controller internal packages differ:")
        for item in problems:
            print("  " + item)
        return 1
    print(f"In sync: {len(left)} internal files")
    return 0


if __name__ == "__main__":
    sys.exit(main())
