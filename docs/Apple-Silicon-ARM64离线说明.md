# Apple Silicon ARM64 离线说明

本方案用于 M1、M2、M3、M4 等 Apple Silicon Mac，并使用原生 ARM64 Python 3.11。

## 目标环境

- Apple Silicon Mac（`arm64`）
- macOS 11 Big Sur 或更高版本
- 原生 ARM64 Python 3.11
- Saleae Logic 2 已安装，并开启 Automation API

## 准备 Python

建议使用 python.org 提供的 macOS 64-bit universal2 Python 3.11 pkg。安装后先检查：

```bash
python3.11 -c 'import platform; print(platform.machine())'
```

必须输出：

```text
arm64
```

如果输出 `x86_64`，表示 Python 正在 Rosetta 模式下运行。请改用原生 ARM64 终端和 Python，安装脚本会拒绝混用架构。

## 离线安装

将整个项目目录复制到 ARM Mac，然后执行：

```bash
cd /复制后的/saleae目录
./setup_offline.command
```

脚本会自动识别 `arm64`，并只使用：

```text
offline/wheelhouse-arm64/
```

安装过程不会访问网络。完成后可运行：

```bash
./run_example.command
```

或者运行其他示例：

```bash
./.venv/bin/python examples/manual_capture.py
./.venv/bin/python examples/grpc/direct_logic2/start_capture.py
```

## ARM64 离线包

- `grpcio==1.62.3`
- `protobuf==3.20.3`
- `logic2-automation==1.0.2`

`grpcio` 使用 `macosx_10_10_universal2` wheel，二进制同时包含 `arm64` 和 `x86_64`，在 Apple Silicon 上会原生加载 ARM64 部分。`protobuf` 是纯 Python wheel。

## 常见问题

### 提示 Python 架构不一致

确认终端不是通过 Rosetta 打开的，并重新执行：

```bash
uname -m
python3.11 -c 'import platform; print(platform.machine())'
```

两条命令都应输出 `arm64`。

### 能安装但无法连接 Logic 2

确认 Logic 2 已启动，Automation API 已开启，并监听 `127.0.0.1:10430`。Python 包环境与 Logic 2 应用本身是两个独立部分。
