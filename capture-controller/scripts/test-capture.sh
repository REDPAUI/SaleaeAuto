#!/usr/bin/env bash
# 演示：start 与 stop 是两个独立的 capture-controller 进程，采集会话由常驻服务管理。
#
# 用法:
#   ./scripts/test-capture.sh [--config config.yaml] [--save out.sal] [--api host:port] [--mock] [-- 命令...]
#
# 若未给出命令，则只采集 $CAPTURE_SECONDS 秒（默认 3）。
set -euo pipefail

CAPTURE_CONTROLLER="${CAPTURE_CONTROLLER:-./capture-controller}"
CONFIG="${CONFIG:-configs/default.yaml}"
SAVE="${SAVE:-./captures/shell-test.sal}"
API=""
MOCK=0
COMMAND=()

while [[ $# -gt 0 ]]; do
    case "$1" in
        --config) CONFIG="$2"; shift 2 ;;
        --save) SAVE="$2"; shift 2 ;;
        --api) API="$2"; shift 2 ;;
        --mock) MOCK=1; shift ;;
        --) shift; COMMAND=("$@"); break ;;
        *) echo "未知参数: $1" >&2; exit 2 ;;
    esac
done

API_ARGS=()
if [[ -n "$API" ]]; then API_ARGS=(--api "$API"); fi
MOCK_ARGS=()
if [[ "$MOCK" == "1" ]]; then MOCK_ARGS=(--mock); fi

STARTED=0
cleanup() {
    rc=$?
    trap - EXIT
    if [[ "$STARTED" -eq 1 ]]; then
        if ! "$CAPTURE_CONTROLLER" stop --save "$SAVE" "${API_ARGS[@]}"; then
            echo "停止或保存采集失败" >&2
            exit 1
        fi
    fi
    exit "$rc"
}
trap cleanup EXIT

"$CAPTURE_CONTROLLER" start --config "$CONFIG" "${API_ARGS[@]}" "${MOCK_ARGS[@]}"
STARTED=1

if [[ ${#COMMAND[@]} -gt 0 ]]; then
    echo ">>> 执行测试命令: ${COMMAND[*]}"
    "${COMMAND[@]}"
else
    seconds="${CAPTURE_SECONDS:-3}"
    echo ">>> 采集 ${seconds} 秒..."
    sleep "$seconds"
fi
