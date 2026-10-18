from datetime import datetime
import os
import time
import traceback

from saleae import automation

from capture_control import PROJECT_ROOT, STOP_FILE, write_state


def run_capture() -> None:
    pid = os.getpid()
    write_state(status="connecting", pid=pid)
    with automation.Manager.connect(port=10430) as manager:
        device_configuration = automation.LogicDeviceConfiguration(
            enabled_digital_channels=[0, 1, 2, 3],
            digital_sample_rate=20_000_000,
            enabled_analog_channels=[4],
            analog_sample_rate=6_250,
            digital_threshold_volts=1.8,
            glitch_filters=[    # 配置需要滤波的数字通道, 1us
                            automation.GlitchFilterEntry(channel_index=0, pulse_width_seconds=0.000001),
                            automation.GlitchFilterEntry(channel_index=1, pulse_width_seconds=0.000001),
                            automation.GlitchFilterEntry(channel_index=2, pulse_width_seconds=0.000001),
                            automation.GlitchFilterEntry(channel_index=3, pulse_width_seconds=0.000001),
                        ]
        )
        capture_configuration = automation.CaptureConfiguration(
            capture_mode=automation.ManualCaptureMode(),
            buffer_size_megabytes=1024 * 100 # Memory buffer Size = 5GB
        )

        # F4241 是 Logic Pro 16 演示设备。使用真实设备时，可删除此参数，
        # 或将它修改为实际设备的序列号。
        with manager.start_capture(
                                    device_id="33173F944619C261",
                                    device_configuration=device_configuration,
                                    capture_configuration=capture_configuration,
                                ) as capture:
            started_at = datetime.now().isoformat(timespec="seconds")
            write_state(status="capturing", pid=pid, started_at=started_at)

            while not STOP_FILE.exists():
                time.sleep(0.2)

            write_state(status="stopping", pid=pid, started_at=started_at)
            capture.stop()

            output_dir = PROJECT_ROOT / datetime.now().strftime(
                "external/output-%Y-%m-%d_%H-%M-%S"
            )
            output_dir.mkdir()

            # spi_analyzer = capture.add_analyzer(
            #     "SPI",
            #     label="Test Analyzer",
            #     settings={
            #         "MISO": 0,
            #         "Clock": 1,
            #         "Enable": 2,
            #         "Bits per Transfer": "8 Bits per Transfer (Standard)",
            #     },
            # )
            # capture.export_data_table(
            #     filepath=str(output_dir / "spi_export.csv"),
            #     analyzers=[spi_analyzer],
            # )
            # capture.export_raw_data_csv(
            #     directory=str(output_dir),
            #     digital_channels=[0, 1, 2, 3],
            # )
            capture.save_capture(filepath=str(output_dir / "capture.sal"))

            write_state(
                status="completed",
                pid=pid,
                started_at=started_at,
                stopped_at=datetime.now().isoformat(timespec="seconds"),
                output_dir=str(output_dir),
            )


if __name__ == "__main__":
    try:
        run_capture()
    except Exception as error:
        write_state(
            status="error",
            pid=os.getpid(),
            message=str(error),
            traceback=traceback.format_exc(),
        )
        raise
    finally:
        STOP_FILE.unlink(missing_ok=True)
