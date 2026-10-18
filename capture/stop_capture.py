import sys
import time

from capture_control import LOG_FILE, STOP_FILE, process_is_running, read_state


STOP_TIMEOUT_SECONDS = 120


def main() -> int:
    state = read_state()
    if state.get("status") != "capturing" or not process_is_running(state.get("pid")):
        # print("当前没有正在运行的采集任务。", file=sys.stderr)
        print("当前没有正在运行的采集任务。")
        return 0

    STOP_FILE.touch()
    print("已经发送停止请求，正在等待数据导出完成...")

    deadline = time.monotonic() + STOP_TIMEOUT_SECONDS
    while time.monotonic() < deadline:
        state = read_state()
        if state.get("status") == "completed":
            print("采集已停止，数据导出完成。")
            print(f"输出目录：{state['output_dir']}")
            return 0
        if state.get("status") == "error":
            print(f"停止或导出失败：{state.get('message', '未知错误')}", file=sys.stderr)
            print(f"详细日志：{LOG_FILE}", file=sys.stderr)
            return 0
        time.sleep(0.2)

    print(f"等待停止或导出超时，详细日志：{LOG_FILE}", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
