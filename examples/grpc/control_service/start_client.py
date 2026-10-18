import grpc

import control_pb2
import control_pb2_grpc


with grpc.insecure_channel("127.0.0.1:50051") as channel:
    stub = control_pb2_grpc.CaptureControlStub(channel)
    reply = stub.StartCapture(
        control_pb2.StartCaptureRequest(
            # F4241 是演示设备。使用真实设备时删除此参数或填写真实序列号。
            device_id="33173F944619C261",
            digital_channels=[0, 1, 2, 3],
            digital_sample_rate=10_000_000,
            digital_threshold_volts=3.3,
        ),
        timeout=15,
    )
    print(f"状态：{reply.status}")
    print(reply.message)
