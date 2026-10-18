import json
from pathlib import Path

import grpc
from saleae.grpc import saleae_pb2, saleae_pb2_grpc


STATE_FILE = Path(__file__).with_name("capture_state.json")


def main() -> None:
    # 直接连接 Logic 2 自带的 gRPC 服务。
    with grpc.insecure_channel("127.0.0.1:10430") as channel:
        grpc.channel_ready_future(channel).result(timeout=5)
        stub = saleae_pb2_grpc.ManagerStub(channel)

        request = saleae_pb2.StartCaptureRequest(
            # F4241 是 Logic Pro 16 演示设备。使用真实设备时删除此行，
            # 或修改为实际设备序列号。
            device_id="33173F944619C261",
            logic_device_configuration=saleae_pb2.LogicDeviceConfiguration(
                logic_channels=saleae_pb2.LogicChannels(
                    digital_channels=[0, 1, 2, 3]
                ),
                digital_sample_rate=10_000_000,
                digital_threshold_volts=3.3,
            ),
            capture_configuration=saleae_pb2.CaptureConfiguration(
                manual_capture_mode=saleae_pb2.ManualCaptureMode()
            ),
        )
        reply = stub.StartCapture(request, timeout=10)
        capture_id = reply.capture_info.capture_id

    STATE_FILE.write_text(
        json.dumps({"capture_id": capture_id}, indent=2),
        encoding="utf-8",
    )
    print(f"采集已开始，capture_id={capture_id}")
    print(f"状态文件：{STATE_FILE}")


if __name__ == "__main__":
    main()
