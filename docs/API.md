# 接口文档

## HTTP API

控制器只监听回环地址（默认 `127.0.0.1:8765`）。桌面应用和 CLI 使用同一份
状态。单设备与多会话服务都提供基础采集接口；会话接口仅多会话服务提供。

### 基础接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/health` | 健康检查，含版本、Mock、状态 |
| GET | `/api/v1/devices` | 当前设备列表 |
| POST | `/api/v1/devices/refresh` | 刷新设备 |
| GET | `/api/v1/capture/status` | 采集状态快照 |
| POST | `/api/v1/capture/start` | 开始采集；请求体可选 `{config}` |
| POST | `/api/v1/capture/stop` | 停止并保存；请求体可选 `{save_path}` |
| GET | `/api/v1/config` | 读取当前配置 |
| PUT | `/api/v1/config` | 应用完整配置 |
| POST | `/api/v1/connect` | 连接 Automation Server |
| GET | `/api/v1/logs?since=N` | 增量日志 |
| GET | `/api/v1/calibration?dir=...` | 扫描校准目录 |

`start` 不传请求体时使用控制器当前配置。`stop` 不传 `save_path` 时按配置
中的输出目录/文件名保存。

### 多会话接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/sessions` | 会话列表与状态 |
| POST | `/api/v1/sessions/start-all` | 启动全部 |
| POST | `/api/v1/sessions/stop-all` | 停止全部 |
| GET | `/api/v1/sessions/{name}/config` | 读取会话配置 |
| PUT | `/api/v1/sessions/{name}/config` | 更新会话配置 |
| POST | `/api/v1/sessions/{name}/start` | 启动单个会话 |
| POST | `/api/v1/sessions/{name}/stop` | 停止并保存单个会话 |

多会话数量硬限制为 4。每个会话拥有独立 YAML 和输出文件。

### 错误格式

```json
{
  "error": {
    "code": "invalid_config",
    "message": "具体错误"
  }
}
```

常见状态码：400 配置/JSON 错误，409 状态冲突，502 Saleae gRPC 错误，
500 内部错误。CLI 以非零退出码表示失败。

## CLI

```text
capture-controller serve [--config config.yaml] [--api host:port] [--mock]
capture-controller serve --multi sessions.yaml [--api host:port] [--mock]
capture-controller start [--config ...] [--api ...] [--mock] [--no-spawn] [--json]
capture-controller stop [--save path] [--api ...] [--json]
capture-controller status [--session name] [--api ...] [--json]
capture-controller devices [--api ...] [--json]
capture-controller sessions [--api ...] [--json]
capture-controller start|stop --session name [--api ...] [--json]
capture-controller start|stop --all [--api ...] [--json]
capture-controller calibration [--dir dir]... [--deploy-from src --deploy-to dst]
```

服务地址优先级：`--api` > `CAPTURE_CONTROLLER_API` > 配置文件 > 默认
`127.0.0.1:8765`。`start` 在服务未运行时会尝试拉起同目录控制器；
`--no-spawn` 禁止该行为。`--session/--all` 不会自动拉起服务。

## 桌面 IPC

Energy 与 Windows shim 暴露相同名称：

| 通道 | 作用 |
| --- | --- |
| `api` | 代理 `/api/v1/` 请求 |
| `app.info` | 版本、平台、服务地址、CLI 路径 |
| `service.ensure` | 确保控制器运行 |
| `service.restart` | 重启/切换单或多会话服务 |
| `headless.ensure` | 启动/复用 Headless server |
| `headless.stop` | 停止应用拥有的 Headless |
| `pick.executable` | 选择 Headless 可执行文件 |
| `pick.yaml` | 选择/保存 YAML |
| `config.read/write/default` | 读取、写入、默认配置路径 |
| `multi.read/write` | 读取/写入 sessions YAML 与设备 YAML |

`api` 仅允许 `/api/v1/`，并限制本机回环访问和单次超时。

## 配置格式

配置文件为自定义 YAML（非 Saleae 原生格式），主要字段：

```yaml
version: 1
logic2:
  address: "127.0.0.1:10430"
  device_id: ""
capture:
  mode: manual            # manual | timed | digital_trigger
  duration_seconds: 300
  buffer_size_mb: 4096
  trim_data_seconds: 0
  digital:
    sample_rate: 10000000
    threshold_volts: 3.3
    glitch_filter_seconds: 0
    channels: [{index: 0, enabled: true, name: D0, glitch_filter_seconds: 0}]
  analog:
    sample_rate: 0
    channels: [{index: 0, enabled: false, name: A0}]
  trigger:
    type: rising
    channel_index: 0
    after_trigger_seconds: 0
    min_pulse_width_seconds: 0
    max_pulse_width_seconds: 0
    linked_channels: []
output:
  directory: ./captures
  filename: capture_{timestamp}.sal
  auto_save: true
  overwrite: false
api:
  address: "127.0.0.1:8765"
logging:
  level: info
  directory: ./logs
```

多会话 YAML：

```yaml
api: {address: "127.0.0.1:8765"}
logging: {level: info, directory: ./logs}
sessions:
  - name: DUT-A
    config: ./session-a.yaml
  - name: DUT-B
    config: ./session-b.yaml
```

完整示例见 `capture-controller/configs/`。字段修改必须保持向后兼容。
