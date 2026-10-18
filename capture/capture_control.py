import json
import os
from pathlib import Path
from typing import Any


CAPTURE_DIR = Path(__file__).resolve().parent
PROJECT_ROOT = CAPTURE_DIR.parent
CONTROL_DIR = PROJECT_ROOT / ".saleae_capture_control"
STATE_FILE = CONTROL_DIR / "state.json"
STOP_FILE = CONTROL_DIR / "stop.request"
LOG_FILE = CONTROL_DIR / "capture.log"


def write_state(**values: Any) -> None:
    CONTROL_DIR.mkdir(exist_ok=True)
    temporary_file = STATE_FILE.with_suffix(".tmp")
    temporary_file.write_text(
        json.dumps(values, ensure_ascii=False, indent=2),
        encoding="utf-8",
    )
    os.replace(temporary_file, STATE_FILE)


def read_state() -> dict[str, Any]:
    try:
        return json.loads(STATE_FILE.read_text(encoding="utf-8"))
    except (FileNotFoundError, json.JSONDecodeError):
        return {}


def process_is_running(pid: Any) -> bool:
    try:
        os.kill(int(pid), 0)
    except (OSError, TypeError, ValueError):
        return False
    return True
