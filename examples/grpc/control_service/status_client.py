import grpc

import control_pb2
import control_pb2_grpc


with grpc.insecure_channel("127.0.0.1:50051") as channel:
    stub = control_pb2_grpc.CaptureControlStub(channel)
    reply = stub.GetStatus(control_pb2.GetStatusRequest(), timeout=5)
    print(f"状态：{reply.status}")
    print(reply.message)
    if reply.output_dir:
        print(f"最近输出目录：{reply.output_dir}")
