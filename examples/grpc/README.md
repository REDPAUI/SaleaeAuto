# gRPC 开始/停止采集示例

本目录展示两种 gRPC 控制方式。运行前请先执行项目根目录的 `setup_offline.command`，启动 Logic 2，并开启端口 `10430` 的 Automation API。

## 方式一：直接调用 Logic 2 gRPC

目录：`direct_logic2/`

开始采集：

```bash
./.venv/bin/python examples/grpc/direct_logic2/start_capture.py
```

停止、保存并关闭采集：

```bash
./.venv/bin/python examples/grpc/direct_logic2/stop_capture.py
```

开始脚本将 Logic 2 返回的 `capture_id` 保存在同目录的 `capture_state.json`，停止脚本通过该 ID 调用 `StopCapture`。这种方式代码少，但调用方需要了解 Saleae 原生 proto 和采集 ID。

## 方式二：自建 gRPC 控制服务

目录：`control_service/`

先启动服务，并保持终端运行：

```bash
./.venv/bin/python examples/grpc/control_service/server.py
```

在其他终端或外部程序中调用：

```bash
./.venv/bin/python examples/grpc/control_service/start_client.py
./.venv/bin/python examples/grpc/control_service/status_client.py
./.venv/bin/python examples/grpc/control_service/stop_client.py
```

控制服务监听 `127.0.0.1:50051`，提供 `StartCapture`、`StopCapture` 和 `GetStatus`。停止采集时会导出 SPI CSV、原始数字 CSV 和 `capture.sal`。

`control.proto` 是对外接口定义，`control_pb2.py` 和 `control_pb2_grpc.py` 是预生成文件；目标离线电脑不需要安装 `grpcio-tools`。

## 远程调用提醒

示例默认只允许本机访问。若修改为 `0.0.0.0:50051` 供局域网调用，应同时增加 TLS 或身份认证，并通过防火墙限制允许访问的设备。
