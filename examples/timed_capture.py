from saleae import automation
import os
import os.path
from datetime import datetime

# 通过端口 `10430` 连接到正在运行的 Logic 2 应用程序。
# 也可以使用 automation.Manager.launch() 启动新的 Logic 2 进程，
# 更多信息请参阅 API 文档。
# 使用 `with` 语句时，退出作用域后会自动调用 manager.close()。
# 如果需要在 `with` 代码块之外使用 `automation.Manager`，则必须手动调用 `manager.close()`。
with automation.Manager.connect(port=10430) as manager:

    # 配置采集设备，记录数字通道 0、1、2 和 3，
    # 采样率为 10 MSa/s，逻辑电平为 3.3V。
    # 此处可用的设置取决于设备本身的能力，
    # 以及 Logic 2 用户界面中允许配置的选项。
    device_configuration = automation.LogicDeviceConfiguration(
        enabled_digital_channels=[0, 1, 2, 3],
        digital_sample_rate=10_000_000,
        digital_threshold_volts=3.3,
    )

    # 采集 5 秒数据后自动停止
    capture_configuration = automation.CaptureConfiguration(
        capture_mode=automation.TimedCaptureMode(duration_seconds=5.0)
    )

    # 开始采集，退出 `with` 代码块时会自动关闭本次采集
    # 注意：序列号 'F4241' 对应 Logic Pro 16 演示设备。
    #       如需使用真实设备，可以：
    #         1. 省略 `device_id` 参数，Logic 2 将选择第一个真实的非模拟设备。
    #         2. 填写设备的序列号。有关查找设备序列号的方法，
    #            请参阅文档中的“查找设备序列号”章节。
    with manager.start_capture(
            device_id='33173F944619C261',
            device_configuration=device_configuration,
            capture_configuration=capture_configuration) as capture:

        # 等待采集完成
        # 当前使用定时采集模式，因此大约需要等待 5 秒
        capture.wait()

        # 为本次采集添加 SPI 分析器
        # 注意：模拟设备输出的并不是真实 SPI 数据
        spi_analyzer = capture.add_analyzer('SPI', label=f'Test Analyzer', settings={
            'MISO': 0,
            'Clock': 1,
            'Enable': 2,
            'Bits per Transfer': '8 Bits per Transfer (Standard)'
        })

        # 将输出保存到以时间戳命名的目录中
        output_dir = os.path.join(os.getcwd(), f'output-{datetime.now().strftime("%Y-%m-%d_%H-%M-%S")}')
        os.makedirs(output_dir)

        # 将分析器数据导出为 CSV 文件
        analyzer_export_filepath = os.path.join(output_dir, 'spi_export.csv')
        capture.export_data_table(
            filepath=analyzer_export_filepath,
            analyzers=[spi_analyzer]
        )

        # 将原始数字通道数据导出为 CSV 文件
        capture.export_raw_data_csv(directory=output_dir, digital_channels=[0, 1, 2, 3])

        # 最后，将本次采集保存为文件
        capture_filepath = os.path.join(output_dir, 'example_capture.sal')
        capture.save_capture(filepath=capture_filepath)
