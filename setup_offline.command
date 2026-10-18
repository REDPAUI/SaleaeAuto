#!/bin/bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
VENV_DIR="$ROOT_DIR/.venv"
PYTHON_BIN="${PYTHON_BIN:-python3.11}"

if ! command -v "$PYTHON_BIN" >/dev/null 2>&1; then
    echo "错误：找不到 $PYTHON_BIN。请先安装 Python 3.11 pkg。" >&2
    exit 1
fi

PYTHON_VERSION="$($PYTHON_BIN -c 'import sys; print(f"{sys.version_info.major}.{sys.version_info.minor}")')"
if [ "$PYTHON_VERSION" != "3.11" ]; then
    echo "错误：需要 Python 3.11，当前是 Python $PYTHON_VERSION。" >&2
    exit 1
fi

if [ "$(uname -s)" != "Darwin" ]; then
    echo "错误：此离线包仅为 macOS 准备。" >&2
    exit 1
fi

HOST_ARCH="$(uname -m)"
PYTHON_ARCH="$($PYTHON_BIN -c 'import platform; print(platform.machine())')"

case "$HOST_ARCH" in
    x86_64)
        WHEELHOUSE="$ROOT_DIR/offline/wheelhouse-x86_64"
        ;;
    arm64)
        WHEELHOUSE="$ROOT_DIR/offline/wheelhouse-arm64"
        ;;
    *)
        echo "错误：不支持的 Mac 架构：$HOST_ARCH" >&2
        exit 1
        ;;
esac

if [ "$PYTHON_ARCH" != "$HOST_ARCH" ]; then
    echo "错误：机器架构为 $HOST_ARCH，但 Python 架构为 $PYTHON_ARCH。" >&2
    echo "请安装与机器架构一致的原生 Python 3.11 pkg，不要通过 Rosetta 运行。" >&2
    exit 1
fi

echo "检测到架构：$HOST_ARCH"

echo "正在创建 Python 3.11 虚拟环境：$VENV_DIR"
"$PYTHON_BIN" -m venv --clear "$VENV_DIR"

echo "正在校验离线安装包..."
(cd "$WHEELHOUSE" && shasum -a 256 -c SHA256SUMS)

echo "正在从本地 wheelhouse 安装依赖（不会访问网络）..."
PIP_DISABLE_PIP_VERSION_CHECK=1 PIP_NO_CACHE_DIR=1 \
"$VENV_DIR/bin/python" -m pip install \
    --no-index \
    --find-links "$WHEELHOUSE" \
    --requirement "$ROOT_DIR/offline/requirements.txt"

SITE_PACKAGES="$($VENV_DIR/bin/python -c 'import site; print(site.getsitepackages()[0])')"
printf '%s\n' "$ROOT_DIR/vendor/logic2-automation-1.0.2/python" > "$SITE_PACKAGES/saleae_local.pth"

echo "正在执行导入自检..."
"$VENV_DIR/bin/python" "$ROOT_DIR/verify_offline.py"

echo
echo "离线环境已安装完成。"
echo "运行示例："
echo "  \"$VENV_DIR/bin/python\" \"$ROOT_DIR/examples/timed_capture.py\""
