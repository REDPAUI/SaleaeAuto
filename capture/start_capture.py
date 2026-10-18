import subprocess
import sys
import time

from capture_control import (
    CAPTURE_DIR,
    CONTROL_DIR,
    LOG_FILE,
    STATE_FILE,
    STOP_FILE,
    process_is_running,
    read_state,
)


START_TIMEOUT_SECONDS = 15


def main() -> int:
    CONTROL_DIR.mkdir(exist_ok=True)
    previous_state = read_state()
    if (
        previous_state.get("status") in {"connecting", "capturing", "stopping"}
        and process_is_running(previous_state.get("pid"))
    ):
        print(f"采集已经在运行，进程 PID：{previous_state['pid']}")
        return 0

    STATE_FILE.unlink(missing_ok=True)
    STOP_FILE.unlink(missing_ok=True)

    with LOG_FILE.open("a", encoding="utf-8") as log_file:
        process = subprocess.Popen(
            [sys.executable, str(CAPTURE_DIR / "_capture_worker.py")],
            cwd=CAPTURE_DIR,
            stdin=subprocess.DEVNULL,
            stdout=log_file,
            stderr=subprocess.STDOUT,
            start_new_session=True,
        )

    deadline = time.monotonic() + START_TIMEOUT_SECONDS
    while time.monotonic() < deadline:
        state = read_state()
        if state.get("status") == "capturing":
            print(f"采集已开始，后台进程 PID：{state['pid']}")
            return 0
        if state.get("status") == "error":
            print(f"采集启动失败：{state.get('message', '未知错误')}", file=sys.stderr)
            print(f"详细日志：{LOG_FILE}", file=sys.stderr)
            return 0
        if process.poll() is not None:
            print(f"采集进程提前退出，详细日志：{LOG_FILE}", file=sys.stderr)
            return 0
        time.sleep(0.2)

    print("等待采集启动超时，正在请求后台进程停止。", file=sys.stderr)
    STOP_FILE.touch()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
