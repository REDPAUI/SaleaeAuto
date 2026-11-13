# 本地 HTTP API

该接口由本项目实现，**不是** Saleae 官方 HTTP API。常驻服务默认监听
`127.0.0.1:8765`，只接受回环地址访问；GUI、`capture-controller` 与脚本共用同一套状态机。

## 通用约定

- 请求与响应均为 JSON（`Content-Type: application/json; charset=utf-8`）。
- 错误响应格式固定为：

```json
{
  "error": {
    "code": "invalid_config",
    "message": "capture.mode: 未知模式 \"nonsense\"（可选 manual/timed/digital_trigger）"
  }
}
```

| HTTP 状态 | code | 含义 |
| --- | --- | --- |
| 400 | `invalid_json` / `invalid_config` / `invalid_query` | 请求或配置不合法 |
| 403 | `forbidden` | 非回环地址访问 |
| 409 | `conflict` | 重复开始/停止、未连接、没有可用设备 |
| 502 | `saleae_error` | Saleae gRPC 返回错误（含官方错误码） |
| 500 | `internal_error` | 其他内部错误 |

## 接口一览

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/v1/health` | 服务健康检查 |
| GET | `/api/v1/devices` | 设备列表 |
| POST | `/api/v1/devices/refresh` | 重新读取设备列表 |
| GET | `/api/v1/capture/status` | 采集状态快照 |
| POST | `/api/v1/capture/start` | 开始采集（可带配置） |
| POST | `/api/v1/capture/stop` | 停止并保存 |
| GET | `/api/v1/config` | 获取当前生效配置 |
| PUT | `/api/v1/config` | 更新配置（采集期间拒绝） |
| POST | `/api/v1/connect` | 连接 / 重连 Logic 2 |
| GET | `/api/v1/logs?since=N` | 增量读取内存日志 |
| GET | `/api/v1/calibration?dir=...` | 扫描校准缓存目录 |

### GET /api/v1/health

```json
{"status":"ok","version":"0.1.0","mock":true,"state":"READY"}
```

### GET /api/v1/devices

```json
{
  "devices": [
    {
      "id": "mock-logic-pro-16",
      "kind": "pro16",
      "model": "Logic Pro 16（模拟）",
      "type": "DEVICE_TYPE_LOGIC_PRO_16",
      "is_simulation": true
    }
  ]
}
```

`kind` 取值：`logic8`、`pro8`、`pro16`；`is_simulation` 为 `true` 时表示 Logic 2
自带的模拟设备或本工具的 Mock 设备。

### POST /api/v1/devices/refresh

重新调用官方 `GetDevices`，返回与 `GET /devices` 相同的结构。

### GET /api/v1/capture/status

```json
{
  "state": "CAPTURING",
  "operation": "",
  "mock": true,
  "connected": true,
  "address": "127.0.0.1:10430",
  "app_version": "MockLogic2 1.0.0 (无硬件)",
  "api_version": "1.0.0",
  "launch_pid": 1234,
  "devices": [],
  "device_id": "mock-logic-pro-16",
  "device_kind": "pro16",
  "device_model": "Logic Pro 16（模拟）",
  "capture_id": 1,
  "task_id": "C1-20261111-004932",
  "mode": "manual",
  "started_at": "2026-11-11T00:49:32+08:00",
  "elapsed_seconds": 15.2,
  "save_stage": "",
  "save_path": "",
  "last_error": "",
  "output_preview": "C:\\captures\\capture_20261111_004932.sal",
  "log_seq": 18
}
```

- `state`：`DISCONNECTED` / `CONNECTING` / `READY` / `CAPTURING` / `STOPPING` /
  `SAVING` / `COMPLETED` / `ERROR`。
- `save_stage`：`""`、`saving`、`saved`、`failed`、`skipped`。
- `address` 是 Logic 2 Automation Server 地址；HTTP API 地址见启动日志。
- 官方 API 没有采集进度百分比，因此状态中不提供虚假的百分比。

### POST /api/v1/capture/start

请求体可以为空（使用服务当前配置），也可以携带完整配置：

```json
{"config": { "...": "与 configs/default.yaml 相同结构" }}
```

成功返回 `200` 与新的状态快照。以下情况返回 `409`：已在采集、正在停止/保存、
未连接、没有可用设备。

### POST /api/v1/capture/stop

```json
{"save_path": "D:\\captures\\test.sal"}
```

`save_path` 可省略：此时按配置中的 `output.auto_save` / `output.filename` 规则保存。
服务会等到官方 `SaveCapture` 返回成功后才报告 `save_stage = "saved"`；失败时
`state = ERROR` 且 `last_error` 保留原因。

```bash
curl -s -X POST http://127.0.0.1:8765/api/v1/capture/stop \
     -H "Content-Type: application/json" \
     -d '{"save_path":"./captures/test.sal"}'
```

### GET / PUT /api/v1/config

GET 返回当前服务持有的配置；PUT 校验后生效。若 `logic2.address` 发生变化会触发
重连；采集进行中返回 `409`。

### POST /api/v1/connect

```json
{"address": "127.0.0.1:10430"}
```

`address` 省略时使用当前配置中的地址。客户端会校验 Automation API 主版本必须为 1。

### GET /api/v1/logs?since=N

```json
{
  "entries": [
    {"seq": 7, "time": "2026-11-11 00:49:32.109", "level": "INFO", "message": "开始采集: ..."}
  ],
  "last_seq": 7
}
```

内存保留最近 2000 条；同时按天写入 `logging.directory` 下的日志文件。

### GET /api/v1/calibration?dir=...

`dir` 可重复；省略时扫描平台候选目录。返回：

```json
{
  "roots": ["C:\\Users\\me\\AppData\\Roaming\\Saleae\\Logic"],
  "files": [{"path":"...","size":1234,"modified":"2026-11-11T00:00:00+08:00"}],
  "warnings": ["目录 ... 不可访问: ..."]
}
```

扫描到 `.cal` 文件不代表设备已完成校准，必须用真实设备采集验证。

## CLI 对应关系

| 命令 | 调用 |
| --- | --- |
| `capture-controller start --config ...` | 必要时拉起服务 → `PUT /config` → `POST /capture/start` |
| `capture-controller stop --save ...` | `POST /capture/stop` |
| `capture-controller status` | `GET /capture/status` |
| `capture-controller devices` | `GET /devices` |

`start` 与 `stop` 是两个独立进程；`capture_id` 保存在常驻服务中，不依赖 CLI 进程。
