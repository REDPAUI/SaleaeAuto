from concurrent import futures
from datetime import datetime
from pathlib import Path
import signal
import threading

import grpc
from saleae import automation

import control_pb2
import control_pb2_grpc


LISTEN_ADDRESS = "127.0.0.1:50051"
OUTPUT_ROOT = Path(__file__).resolve().parent / "output"


class CaptureControlService(control_pb2_grpc.CaptureControlServicer):
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._manager = automation.Manager.connect(port=10430)
        self._capture = None
        self._status = "idle"
        self._message = "等待开始采集"
        self._output_dir = ""
        self._digital_channels = [0, 1, 2, 3]

    def _reply(self) -> control_pb2.CaptureStatus:
        return control_pb2.CaptureStatus(
            status=self._status,
            message=self._message,
            output_dir=self._output_dir,
        )

    def StartCapture(self, request, context):
        with self._lock:
            if self._capture is not None:
                context.abort(grpc.StatusCode.FAILED_PRECONDITION, "采集已经在运行")

            channels = list(request.digital_channels) or [0, 1, 2, 3]
            sample_rate = request.digital_sample_rate or 10_000_000
            threshold = request.digital_threshold_volts or 3.3
            configuration = automation.LogicDeviceConfiguration(
                enabled_digital_channels=channels,
                digital_sample_rate=sample_rate,
                digital_threshold_volts=threshold,
            )
            capture_configuration = automation.CaptureConfiguration(
                capture_mode=automation.ManualCaptureMode()
            )

            arguments = {
                "device_configuration": configuration,
                "capture_configuration": capture_configuration,
            }
            if request.device_id:
                arguments["device_id"] = request.device_id

            try:
                self._capture = self._manager.start_capture(**arguments)
            except Exception as error:
                context.abort(grpc.StatusCode.INTERNAL, str(error))

            self._status = "capturing"
            self._message = "采集正在运行"
            self._output_dir = ""
            self._digital_channels = channels
            return self._reply()

    def StopCapture(self, request, context):
        del request
        with self._lock:
            if self._capture is None:
                context.abort(grpc.StatusCode.FAILED_PRECONDITION, "当前没有采集任务")

            self._status = "stopping"
            self._message = "正在停止并导出数据"
            output_dir = OUTPUT_ROOT / datetime.now().strftime("%Y-%m-%d_%H-%M-%S")
            output_dir.mkdir(parents=True)

            try:
                self._capture.stop()
                analyzer = self._capture.add_analyzer(
                    "SPI",
                    label="Test Analyzer",
                    settings={
                        "MISO": 0,
                        "Clock": 1,
                        "Enable": 2,
                        "Bits per Transfer": "8 Bits per Transfer (Standard)",
                    },
                )
                self._capture.export_data_table(
                    filepath=str(output_dir / "spi_export.csv"),
                    analyzers=[analyzer],
                )
                self._capture.export_raw_data_csv(
                    directory=str(output_dir),
                    digital_channels=self._digital_channels,
                )
                self._capture.save_capture(filepath=str(output_dir / "capture.sal"))
                self._capture.close()
            except Exception as error:
                self._status = "error"
                self._message = str(error)
                context.abort(grpc.StatusCode.INTERNAL, str(error))
            finally:
                self._capture = None

            self._status = "idle"
            self._message = "采集已停止，数据导出完成"
            self._output_dir = str(output_dir)
            return self._reply()

    def GetStatus(self, request, context):
        del request, context
        with self._lock:
            return self._reply()

    def close(self) -> None:
        with self._lock:
            if self._capture is not None:
                self._capture.stop()
                self._capture.close()
                self._capture = None
            self._manager.close()


def main() -> None:
    service = CaptureControlService()
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=4))
    control_pb2_grpc.add_CaptureControlServicer_to_server(service, server)
    server.add_insecure_port(LISTEN_ADDRESS)
    server.start()
    print(f"Saleae 控制服务已启动：{LISTEN_ADDRESS}")
    print("按 Ctrl+C 关闭服务。")

    stop_event = threading.Event()

    def request_shutdown(signum, frame):
        del signum, frame
        stop_event.set()

    signal.signal(signal.SIGINT, request_shutdown)
    signal.signal(signal.SIGTERM, request_shutdown)
    stop_event.wait()
    server.stop(grace=5).wait()
    service.close()


if __name__ == "__main__":
    main()
