from datetime import datetime
import json
from pathlib import Path

import grpc
from saleae.grpc import saleae_pb2, saleae_pb2_grpc


EXAMPLE_DIR = Path(__file__).resolve().parent
STATE_FILE = EXAMPLE_DIR / "capture_state.json"
OUTPUT_ROOT = EXAMPLE_DIR / "output"


def main() -> None:
    if not STATE_FILE.exists():
        raise SystemExit("没有 capture_state.json，请先运行 start_capture.py。")

    state = json.loads(STATE_FILE.read_text(encoding="utf-8"))
    capture_id = int(state["capture_id"])
    output_dir = OUTPUT_ROOT / datetime.now().strftime("%Y-%m-%d_%H-%M-%S")
    output_dir.mkdir(parents=True)
    capture_file = output_dir / "capture.sal"

    # 使用上一个脚本保存的 capture_id，直接调用 Logic 2 的停止 RPC。
    with grpc.insecure_channel("127.0.0.1:10430") as channel:
        grpc.channel_ready_future(channel).result(timeout=5)
        stub = saleae_pb2_grpc.ManagerStub(channel)
        stub.StopCapture(
            saleae_pb2.StopCaptureRequest(capture_id=capture_id),
            timeout=30,
        )
        stub.SaveCapture(
            saleae_pb2.SaveCaptureRequest(
                capture_id=capture_id,
                filepath=str(capture_file),
            ),
            timeout=60,
        )
        stub.CloseCapture(
            saleae_pb2.CloseCaptureRequest(capture_id=capture_id),
            timeout=10,
        )

    STATE_FILE.unlink()
    print(f"采集已停止并保存：{capture_file}")


if __name__ == "__main__":
    main()
