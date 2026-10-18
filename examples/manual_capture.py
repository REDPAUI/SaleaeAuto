from datetime import datetime
import os

from saleae import automation


# 通过端口 10430 连接到已经启动并开启 Automation API 的 Logic 2。
with automation.Manager.connect(port=10430) as manager:
    # 配置数字通道和采样参数，请根据实际设备能力调整。
    device_configuration = automation.LogicDeviceConfiguration(
        enabled_digital_channels=[0, 1, 2, 3],
        digital_sample_rate=10_000_000,
        digital_threshold_volts=3.3,
    )

    # 手动采集模式不会按时间自动结束，必须调用 capture.stop() 停止。
    capture_configuration = automation.CaptureConfiguration(
        capture_mode=automation.ManualCaptureMode()
    )

    # 序列号 F4241 对应 Logic Pro 16 演示设备。
    # 使用真实设备时，可以删除 device_id 参数，让 Logic 2 自动选择设备，
    # 或将其修改为实际设备的序列号。
    with manager.start_capture(
        device_id="33173F944619C261",
        device_configuration=device_configuration,
        capture_configuration=capture_configuration,
    ) as capture:
        try:
            input("采集已经开始，按回车键停止采集...\n")
        except KeyboardInterrupt:
            print("\n收到 Ctrl+C，正在停止采集...")

        # stop() 只能调用一次，手动模式下不要再调用 wait()。
        capture.stop()
        print("采集已经停止，正在处理和导出数据...")

        # 为采集结果添加 SPI 分析器。
        spi_analyzer = capture.add_analyzer(
            "SPI",
            label="Test Analyzer",
            settings={
                "MISO": 0,
                "Clock": 1,
                "Enable": 2,
                "Bits per Transfer": "8 Bits per Transfer (Standard)",
            },
        )

        # 创建以当前时间命名的输出目录。
        output_dir = os.path.join(
            os.getcwd(),
            f'manual-output-{datetime.now().strftime("%Y-%m-%d_%H-%M-%S")}',
        )
        os.makedirs(output_dir)

        # 导出 SPI 分析结果。
        capture.export_data_table(
            filepath=os.path.join(output_dir, "spi_export.csv"),
            analyzers=[spi_analyzer],
        )

        # 导出原始数字通道数据。
        capture.export_raw_data_csv(
            directory=output_dir,
            digital_channels=[0, 1, 2, 3],
        )

        # 保存完整的 Saleae 采集文件。
        capture.save_capture(
            filepath=os.path.join(output_dir, "manual_capture.sal")
        )

        print(f"导出完成：{output_dir}")
