# 双击打开AutoCapture运行AutoCapture.py

> **AutoCapture.py为检测测试log开始和停止及运行脚本**

# 如果提示异常已损坏执行下面命令

```sh
xattr -cr /you/path/SaleaeAuto
```



------



# Saleae Logic 2 离线采集工具

本项目用于在 Intel 或 Apple Silicon Mac 的 Python 3.11 环境中离线调用 Saleae Logic 2 Automation API。Intel 方案支持 macOS 10.15 Catalina，ARM64 方案用于 Apple Silicon macOS 11 及以上系统。

## 快速开始

首次使用时，在项目根目录执行：

```bash
./setup_offline.command
```

运行定时采集示例：

```bash
./run_example.command
```

使用两个独立脚本控制采集：

```bash
./.venv/bin/python capture/start_capture.py
./.venv/bin/python capture/stop_capture.py
```

运行前必须启动 Logic 2，并在软件设置中开启 Automation API，默认端口为 `10430`。

## 目录结构

```text
saleae/
├── README.md                    项目总览和快速命令
├── setup_offline.command        创建离线 Python 虚拟环境
├── run_example.command          运行定时采集示例
├── verify_offline.py            安装后的环境自检
├── capture/                     外部开始/停止控制功能
│   ├── start_capture.py         启动后台采集
│   ├── stop_capture.py          停止采集并等待导出完成
│   ├── _capture_worker.py       内部后台采集进程
│   └── capture_control.py       进程状态和控制文件管理
├── examples/                    可直接阅读和修改的示例
│   ├── timed_capture.py         定时停止采集示例
│   ├── manual_capture.py        按回车停止采集示例
│   └── grpc/                    两种 gRPC 控制示例
├── offline/                     目标电脑所需的离线 Python 包
│   ├── requirements.txt         固定依赖版本
│   ├── wheelhouse-x86_64/       Intel macOS wheel 和校验文件
│   └── wheelhouse-arm64/        Apple Silicon wheel 和校验文件
├── vendor/                      第三方 Saleae Automation API 源码
└── docs/                        中文安装和功能文档
```

## 文档

- [离线安装说明](docs/离线安装说明.md)
- [Apple Silicon ARM64 说明](docs/Apple-Silicon-ARM64离线说明.md)
- [采集控制说明](docs/采集控制说明.md)
- [gRPC 示例说明](examples/grpc/README.md)

## 注意事项

- 不要复制其他电脑生成的 `.venv`，应在目标 Mac 上运行 `setup_offline.command`。
- 安装脚本会自动检测 `x86_64` 或 `arm64`，并选择对应的离线 wheelhouse。
- 示例默认使用 Logic Pro 16 演示设备 `F4241`。连接真实设备时，请修改对应示例或 `capture/_capture_worker.py` 中的 `device_id`。
- `.saleae_capture_control/`、`.venv/` 和 `external-output-*` 均为运行时生成内容。
