# 架构设计

## 总览

Saleae Auto 由两个可独立构建的部分组成：

1. `capture-controller`：常驻控制器，提供 HTTP API、CLI、单设备/多会话采集、
   校准检查和真实 gRPC 连接。
2. `desktop`：桌面壳，负责窗口、IPC、配置路径选择、服务进程生命周期和
   Headless 服务管理。

桌面壳不直接实现采集状态机，所有采集动作最终通过 HTTP API 调用控制器。
Windows 控制器由构建脚本嵌入桌面单 exe；macOS 控制器作为 Universal2 服务
放在 app 的 `Contents/Resources/`。

```text
┌──────────────── Desktop UI (HTML/CSS/JS) ────────────────┐
│  window.ipc (Energy) / window.ipc shim (WebView2)        │
└───────────────┬──────────────────────────────────────────┘
                │ IPC: api / service.* / headless.* / config.*
┌───────────────▼──────────────────────────────────────────┐
│ Desktop shell (Go, package main)                         │
│  - service 进程管理      - Headless 进程管理             │
│  - YAML 路径与多设备配置 - 原生文件/目录选择              │
│  - 本机 HTTP 代理（仅 /api/v1/）                          │
└───────────────┬──────────────────────────────────────────┘
                │ HTTP 127.0.0.1:8765
┌───────────────▼──────────────────────────────────────────┐
│ capture-controller                                       │
│  api ─ core ─ saleae(gRPC/Mock)                          │
│       └ session manager ─ multiserver                     │
│  cli / calibration / logging / config                    │
└───────────────┬──────────────────────────────────────────┘
                │ gRPC (Automation API 1.0.0)
┌───────────────▼──────────────────────────────────────────┐
│ Logic 2 Automation Server 或 headless                    │
│ logic_automation_server（默认 10430）                     │
└──────────────────────────────────────────────────────────┘
```

## 运行端口

| 用途 | 默认地址 | 说明 |
| --- | --- | --- |
| 控制器 HTTP API | `127.0.0.1:8765` | 仅回环地址，桌面与 CLI 共用 |
| Logic 2 Automation | `127.0.0.1:10430` | 可在配置/界面中修改 |
| Headless server | 用户配置 | 桌面应用启动时等待端口就绪 |
| Windows UI 资源服务 | `127.0.0.1:18765` | 冲突时依次尝试 18766/18767 |

控制器 API 默认地址可通过 `SALEAE_API_URL` 或 `--api` 覆盖；该变量只影响
桌面壳访问控制器的地址，不改变控制器自身监听配置。

## controller 模块

- `cmd/capture-controller/`：进程入口。`main.go` 负责分发，`serve.go` 负责
  单/多会话服务生命周期，`calibration.go` 负责校准命令。
- `internal/api/`：HTTP 路由、JSON 客户端与宽松请求体处理。
- `internal/httpx/`：单/多会话共用的 JSON 编解码、错误响应与回环校验。
- `internal/core/`：采集状态机、配置应用、连接/启动/停止/保存。
- `internal/saleae/`：gRPC 后端和 Automation API 适配。
- `internal/mock/`：无硬件模拟后端，仅用于验证完整链路。
- `internal/cli/`：CLI 命令、服务探测/拉起、输出格式。
  `cli.go` 为入口与用法，`commands.go` 为子命令，`service.go` 为服务管理。
- `internal/multiserver/`：多会话 HTTP 路由。
- `internal/session/`：sessions YAML、会话管理与并发采集。
- `internal/calibration/`：官方 `.cal` 文件名/内容校验与部署。
- `internal/config/`：YAML 配置、默认值、归一化、设备能力/速率校验。

## desktop 模块

- `doc.go`：包说明；根目录 Go 文件按平台与职责分组的索引。
- `main.go`、`form.go`、`native_darwin.go`：macOS Energy WV 入口与窗口。
- `app_windows.go`：Windows 纯 Go WebView2 壳、资源服务和 IPC shim。
- `service.go`：控制器进程的启动、复用、重启、关闭与日志；应用退出时停止自有服务并清理运行时 CLI。
- `headless.go`：Headless server 的启动、复用和停止。
- `api_proxy.go`：桌面 IPC 到控制器 HTTP 的本机代理与超时；`app.info` 提供应用版本、配套 `headless_version` 与 CLI 路径。
- `config_file.go`、`multi_config.go`：YAML 路径、模板、多设备配置。
- `ipc_bridge.go`、`picker_*`：Energy IPC 与原生选择器。
- `service_windows_*.go`、`service_other.go`：按架构嵌入控制器及平台进程属性。
- `web_assets.go`、`web/`：内嵌单页界面，详见 `docs/INDEX.md`。
- `logging.go`：桌面壳、IPC 与界面错误写入 `service/desktop.log`。
- `shell_unix.go` / `shell_windows.go`：应用启动时安装 `saleae` 命令（macOS/Linux 写 shell 函数，Windows 写 `.cmd` shim），读取 `~/.saleae/cli-path` 指向当前运行时 CLI。
- `macservice/`：macOS 11 服务构建副本，内部包与 controller 同步。

## 平台与打包

- Windows：桌面 payload 为 amd64/arm64 两个 GUI 子系统程序；外层 x64
  launcher 内嵌压缩 payload，运行时按 CPU 架构解压启动。
- macOS：Energy WV + `libenergy.dylib`；app 主程序和 controller 为 Universal2。
  macOS 服务使用 `macservice` 以较旧 Go 工具链构建，保证 arm64 最低 11.0。
- 桌面壳不改变 controller 的配置/API 语义；平台差异只存在于进程管理和
  IPC/窗口层。

## 数据与配置位置

- controller 数据默认优先：`<应用所在目录>/SaleaeCaptureController/service/`。
- 应用目录不可写时回退：
  - Windows：`%LOCALAPPDATA%\SaleaeCaptureController\service\`
  - macOS：`~/Library/Application Support/SaleaeCaptureController/service/`
- 可用 `SALAE_DATA_DIR` 显式指定 service 数据目录（验证/测试使用）。
- 应用打开时释放运行时 CLI 到 `service/bin/`，关闭应用并停止服务后清理；配置、日志和抓波文件保留。
- 默认 YAML：与 service 数据目录同级的 `logic2_server.yaml` /
  `Headless_server.sessions.yaml`。
- 校准目录目前仅确认 macOS：
  `~/Library/Application Support/LogicAutomation/calibration/`。
  Windows/Linux 默认目录未知，必须显式指定。

## 关键约束

- API/IPC/CLI/YAML 字段是兼容性边界，重构不得改名或改语义。
- 前端不使用打包器；各 JS 文件按 `index.html` 顺序共享全局词法作用域。
- 真实硬件、macOS 实机和 ARM64 运行结果必须单独标注是否验证。
