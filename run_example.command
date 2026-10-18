#!/bin/bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"

if [ ! -x "$ROOT_DIR/.venv/bin/python" ]; then
    echo "尚未安装离线环境，请先双击 setup_offline.command。" >&2
    exit 1
fi

cd "$ROOT_DIR"
exec "$ROOT_DIR/.venv/bin/python" "$ROOT_DIR/examples/timed_capture.py"
