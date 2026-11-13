# Saleae 自动抓波控制器

基于 **Go + Unison + Saleae Logic 2 GUI Automation Server** 的自动采集控制器。
多页面桌面控制台（左侧导航 + 顶部品牌栏 + 底部状态栏）、常驻服务、HTTP API 与
Shell CLI 共享同一套状态机；支持无硬件的 Mock 模式，纯 Go 静态编译，可离线运行。

> 版本 0.1.0 · Automation API 1.0.0 · 已在本机 Windows + Mock 环境实测

![GUI 首页](docs/images/gui-top.png)

## 功能

- **五页控制台**：设备连接 / 配置 / 自动化接口 / 运行日志 / 关于，左侧导航切换；
  顶部精简品牌栏与 Demo 标识，底部固定状态栏与单一互斥操作按钮。
- **Logic 2 风格设备设置页**：暗色主题；Digital / Analog 分区、带官方配色的
  通道网格、All / Clear、`1.2/1.8/3.3 Volts` 阈值；采样率既可从下拉选择，也可
  直接输入（`6.25 MS/s`、`6.25M`、`10000000` 等）。通道名称单独列出（仅保存在
  本工具配置中）。
- **通道网格**：按设备型号动态显示——Logic Pro 16 为 16 数字 + 16 模拟，
  Logic 8 / Pro 8 为 8 数字 + 8 模拟；数字/模拟每行 8 个通道按钮，启用后填充
  对应通道色。支持 YAML 与通道模板。
- **设备管理独立**：设备连接、版本徽标、型号/通道数/ID 与设备列表只在
  “设备连接”页；配置页仅显示一行只读设备提示，避免重复。
- **采集模式**：Looping（ManualCaptureMode）、Timer（TimedCaptureMode）、
  Trigger（DigitalTriggerCaptureMode）分段切换；Timer 显示停止时间，Trigger
  显示边沿/脉冲、通道、触发后时长和脉宽，均映射官方 gRPC 字段。
- **真实参数**：Trim data after stopping / Trim pre-trigger data 映射
  `trim_data_seconds`；Glitch filter 支持 ns/us/ms 并映射到每个已启用数字通道；
  Memory buffer size 可直接输入 GB（也接受 MB 后缀），也可用 ± 1 GB 步进，
  映射 `buffer_size_mb`。
- **真实 gRPC 客户端**：由官方 `proto/saleae/grpc/saleae.proto` 生成，覆盖
  `GetAppInfo` / `GetDevices` / `StartCapture` / `StopCapture` / `WaitCapture` /
  `SaveCapture` / `CloseCapture`，并校验 Automation API 主版本。
- **单文件 GUI + CLI**：同一个 `capture-controller.exe` 提供 GUI、`serve`、`start`、
  `stop`、`status`、`devices`；CLI 与服务通过 HTTP 通信，start/stop 可以是两个独立进程。
- **HTTP API**：`http://127.0.0.1:8765`，仅回环地址，统一 JSON 错误。
- **Mock 模式**：无硬件时完整验证 GUI、配置、状态机、CLI 与 HTTP；保存文件为
  `.mock.json`，不会伪装成真实 `.sal`。
- **离线**：依赖已 vendor，`CGO_ENABLED=0` 静态编译；开发时可生成六平台产物，发布包只含
  Windows 的 `capture-controller.exe`。

## 快速开始（Mock，无需硬件）

```powershell
# 1. 编译（只有一个 exe）
go build -mod=vendor -o capture-controller.exe ./cmd/capture-controller

# 2. 启动常驻服务（Mock 后端）
.\capture-controller.exe serve --config configs\default.yaml --mock

# 3. 打开 GUI（另一个终端；会自动复用已运行的服务）
.\capture-controller.exe --config configs\default.yaml --mock --no-spawn

# 4. 或用内置 CLI 控制（同一个 exe）
.\capture-controller.exe start --config configs\default.yaml --mock
.\capture-controller.exe status
.\capture-controller.exe stop --save .\captures\test.sal
```

Mock 保存结果示例：`captures/test.mock.json`。

## Windows 发布包

最终发布包只包含 `capture-controller.exe`，不再包含 CLI、配置、启动脚本或文档：

```text
dist\capture-controller-windows-amd64-v0.1.0.zip
└── capture-controller.exe
```

- 双击：连接真实 Logic 2（先在 Preferences 底部启用 Automation Server）。
- 命令行：`capture-controller.exe --mock` 使用 Mock 虚拟设备。
- 首次运行使用内置默认配置；在界面中“保存配置”会在程序目录生成 `config.yaml`。
- 运行日志在 `logs\`，采集输出在 `captures\`；两者都由程序按需创建。
- 同一个 exe 内置 `start / stop / status / devices` CLI；不再有单独的 `capturectl.exe`。

```powershell
.\capture-controller.exe status
.\capture-controller.exe start --mock
.\capture-controller.exe stop --save .\captures\test.sal
```

从资源管理器双击时只显示 GUI；从 cmd/PowerShell 运行 CLI 时正常输出。

## macOS 应用包

已生成两个 `.app`，分别对应 Apple Silicon 和 Intel：

```text
dist\capture-controller-macos-arm64-v0.1.0.zip
└── capture-controller.app
dist\capture-controller-macos-x86_64-v0.1.0.zip
└── capture-controller.app
```

- 解压后双击 `capture-controller.app`；默认打开 GUI。
- 从终端使用内置 CLI：
  ```bash
  ./capture-controller.app/Contents/MacOS/capture-controller status
  ./capture-controller.app/Contents/MacOS/capture-controller start --config ./config.yaml
  ./capture-controller.app/Contents/MacOS/capture-controller stop --save ./captures/wave.sal
  ```
- 两个包均未签名/未公证。首次打开如被 Gatekeeper 拦截，请右键 → 打开，或执行
  `xattr -cr capture-controller.app`。
- zip 内已保留可执行权限；最低系统版本标记为 macOS 11.0。
- 重新生成：
  ```powershell
  python .\scripts\package-macos.py
  ```

## 真实硬件

1. 安装 Logic 2（2.4.0+）并连接设备。
2. 在 Logic 2 的 Preferences 中勾选 **Automation Server**（默认端口 10430），或
   用 `Logic.exe --automation` 启动。
3. 确认 `configs/default.yaml` 中的 `logic2.address` 正确。
4. 运行 `capture-controller serve`（无 `--mock`）或直接打开 GUI。

> 本机没有 Logic 2 与真实硬件，真实采集路径尚未在设备上验证，详见
> [LIMITATIONS.md](docs/LIMITATIONS.md)。

## GUI

| 采集中 | 设备连接 | 运行日志 |
| --- | --- | --- |
| ![采集中](docs/images/gui-capturing.png) | ![设备连接](docs/images/gui-device.png) | ![日志](docs/images/gui-log.png) |

- 左侧 5 项导航；配置页和自动化接口页内容较长时独立滚动，设备/日志/关于页单屏完成。
- 初始 1400×900，最小 1320×720，按屏幕可用区域自动收缩；高 DPI 适配。
- 暗色界面：精简顶部品牌栏、深色侧栏与卡片、底部固定状态栏；Demo 徽标常驻右上。
- 状态徽标统一为圆角胶囊：深色底、细边框、彩色圆点与文字，替代原先的大块高饱和色背景。
- 底部固定状态栏：当前状态徽标、采集任务 ID、已运行时长、保存状态，以及
  一个互斥操作按钮：就绪时“开始采集”，采集中变为“停止并保存”，切换期间禁用。
- 配置页采用两列：左列 Digital / Analog，右列采集设置 / 输出。通道为 8 列网格，
  启用填充官方通道色；名称在网格下方成对编辑，不写入 Logic 2 或 `.sal`。
- 采样率支持手输：带单位（`6.25 MS/s`、`500k`、`10MHz`）或纯数字（按 Hz）；
  非整数 Hz 会被拒绝，非官方档位在开始采集时由设备校验提示。
- 采集设置：Looping / Timer / Trigger 分段控件；裁剪、毛刺过滤用开关加数值，
  内存缓冲可直接输入 GB，或用 `− / +` 按 1 GB 调整；模式切换时只显示对应参数。
- 输出预览与最近文件使用可换行只读框，长路径不再被单行截断；错误信息只在有值时
  以红色多行显示，避免常驻空白大框。
- 自动化接口页提供可直接复制的 PowerShell / Bash 脚本：先 `start`，测试结束后
  `stop --save`；关于页保留版本、运行环境和校准缓存，不再显示已知限制。
- 运行日志为独立页面，支持自动滚动、复制、清空、导出。
- 设备页展示全部设备（型号/ID/类型/数字与模拟通道数/状态），可刷新、切换。
- Mock 模式提供 3 台演示设备（Logic 8 / Pro 8 / Pro 16），切换设备时通道数量立即重建。

## 内置 CLI（同一 exe）

```bash
capture-controller start --config config.yaml
capture-controller status
capture-controller devices
capture-controller stop --save ./captures/test.sal
```

发布包只有 `capture-controller.exe` 一个文件，GUI 与 CLI 都来自它；不再有独立的
`capturectl.exe`。

```bash
#!/usr/bin/env bash
set -euo pipefail

capture-controller start --config config.yaml --api 127.0.0.1:8765

cleanup() {
    rc=$?
    trap - EXIT
    capture-controller stop --save ./captures/test.sal || {
        echo "Failed to stop or save capture" >&2
        exit 1
    }
    exit "$rc"
}
trap cleanup EXIT

./run_test.sh
```

`scripts/test-capture.sh` 与 `scripts/test-capture.ps1` 提供了可直接使用的版本。

## HTTP API

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/v1/health` | 健康检查 |
| GET | `/api/v1/devices` | 设备列表 |
| POST | `/api/v1/devices/refresh` | 刷新设备 |
| GET | `/api/v1/capture/status` | 状态快照 |
| POST | `/api/v1/capture/start` | 开始采集 |
| POST | `/api/v1/capture/stop` | 停止并保存 |
| GET / PUT | `/api/v1/config` | 读取 / 更新配置 |
| POST | `/api/v1/connect` | 连接 / 重连 |
| GET | `/api/v1/logs?since=N` | 增量日志 |
| GET | `/api/v1/calibration?dir=...` | 校准缓存扫描 |

完整字段与错误码见 [docs/API.md](docs/API.md)。

## 架构

```text
                    ┌─ Unison GUI ──┐
                    │               │
Go 常驻服务 core ───┼─ HTTP API ────┼── 内置 CLI / Shell
 （唯一状态机）      │               │
                    └───────┬───────┘
                            ▼
                   Saleae gRPC 1.0
                            ▼
                   Logic 2 GUI (Automation Server)
                            ▼
                     Saleae 设备
```

- `internal/core`：`DISCONNECTED → CONNECTING → READY → CAPTURING → STOPPING →
  SAVING → COMPLETED / ERROR`，互斥的“完成权”保证 Save/Close 只执行一次。
- `internal/saleae`：真实 gRPC 适配器；`internal/mock`：无硬件模拟。
- `internal/api`：本地 REST 服务与客户端；`internal/gui`：Unison 多页面控制台。
- `internal/config`：YAML 模型、设备能力校验、命名与防覆盖。
- 生成代码位于 `internal/saleae/pb`，生成工具在 `tools/protogen`（独立 module）。

## 官方规格与采样率

| 设备 | 数字通道 | 模拟通道 | 数字采样率上限 | 模拟采样率上限 |
| --- | --- | --- | --- | --- |
| Logic Pro 16 | 16 | 16 | 500 MSPS（≤4 数字且无模拟），否则 100 MSPS | 50 MSPS（≤3 模拟）/ 12.5 MSPS（≤13）/ 6.25 MSPS（16） |
| Logic Pro 8 | 8 | 8 | 500 MSPS（≤4 数字且无模拟），否则 100 MSPS | 50 MSPS（≤3）/ 12.5 MSPS（≤8） |
| Logic 8 | 8 | 8 | 100 MSPS（≤3 数字）/ 50（≤6）/ 40（7）/ 25（8） | 10 MSPS |

- 下拉框中的主采样率档位来自官方数据表；低速档位为 Logic 2 的抽取档位。
- 输入框允许手输带单位或纯 Hz 的数值，但仍按官方档位校验；非官方组合会被拒绝并显示可选档位。
- 启用/关闭通道或切换设备后，会按官方通道数限制重新校验并自动下调不可用的速率。
- Logic 2 仍会校验最终的数字+模拟组合；服务器拒绝时会原样显示错误。

参考：
[Logic Pro 16 数据表](https://downloads.saleae.com/specs/Logic+Pro+16+Data+Sheet.pdf) ·
[Logic Pro 8 数据表](https://downloads.saleae.com/specs/Logic+Pro+8+Data+Sheet.pdf) ·
[Logic 8 数据表](https://www.mouser.com/catalog/specsheets/Saleae_Logic_8_Data_Sheet.pdf) ·
[Saleae 采样率设置说明](https://www.saleae.com/support/logic-software/capturing-data/what-sample-rate-settings-are-available) ·
[最大采样率条件](https://www.saleae.com/support/troubleshooting/capture-and-recording-issues/maximum-sample-rate-not-selectable)

## 配置

见 [configs/default.yaml](configs/default.yaml)。要点：

- 模式：`manual` / `timed` / `digital_trigger`。
- `{timestamp}` 会替换为 `20060102_150405`；`overwrite: false` 时自动追加 `_1`。
- 相对路径以配置文件所在目录为基准。
- 数字电平阈值仅 Pro 8/16 支持 1.2 / 1.8 / 3.3 V；切换到 Logic 8 时自动清零。
- 每个通道可配置 `color`（#RRGGBB）、`description`，模拟通道另有 `range`；
  这些均为本工具元数据，不写入 Logic 2 或 `.sal`。
- 触发模式的联动通道条件通过 YAML 的 `capture.trigger.linked_channels` 设置。

## 构建与测试

```powershell
go test ./...
go vet ./...
.\scripts\build-all.ps1            # 开发用：六平台二进制到 dist\<os>-<arch>\
.\scripts\package-app.ps1          # Windows 发布用：只打包 capture-controller.exe
python .\scripts\package-macos.py  # macOS 发布用：arm64 / x86_64 两个 .app
```

已验证：

```text
go build ./...   OK
go test ./...    OK（config / core / gui / api）
go vet ./...     OK
交叉编译         windows/darwin/linux × amd64/arm64 全部成功
发布包           zip 内仅 1 个文件 capture-controller.exe
```

## 项目结构

```text
capture-controller/
├── cmd/capture-controller/   GUI、serve 与内置 CLI 入口（单 exe）
├── internal/{config,core,saleae,mock,api,cli,gui,calibration,logging}
├── proto/saleae/grpc/        官方 proto 副本
├── internal/saleae/pb/       生成的 Go gRPC 代码
├── tools/protogen/           无 protoc 的 proto 生成器
├── configs/default.yaml
├── scripts/                  六平台构建、Windows/macOS 发布打包、Shell 示例
├── docs/                     API / 部署 / 限制
├── vendor/                   离线依赖
└── dist/                     开发二进制 + 仅含应用的 Windows 发布 zip
```

## 文档

- [API 接口](docs/API.md)
- [部署与离线运行](docs/DEPLOYMENT.md)
- [已知限制与待硬件验证](docs/LIMITATIONS.md)
- [编译与测试记录](docs/BUILD-LOG.md)

## 验收状态

| 验收项 | 状态 |
| --- | --- |
| 本地官方源码已读取（proto / Python / Unison） | ✅ |
| 真实 Unison API、多页面 GUI、动态通道/设备 | ✅ |
| YAML 保存/加载、通道模板 | ✅ |
| 数字/模拟采样率、阈值、毛刺过滤、缓冲 | ✅ |
| 三种官方采集模式 | ✅ |
| `.sal` 保存（真实） / `.mock.json`（Mock） | ✅ / ✅ |
| 内置 CLI 独立 start/stop、HTTP 与 GUI 共享状态 | ✅（Mock 实测） |
| 真实 gRPC 适配层（非伪代码） | ✅ 已实现，⏳ 待硬件验证 |
| 开发构建支持六平台 | ✅（未在 macOS/Linux 运行验证） |
| Windows 发布包仅含应用 | ✅（zip 内只有 `capture-controller.exe`） |
| macOS arm64 / x86_64 `.app` | ✅ 已打包（未签名、未在 macOS 实机验证） |
| 单元测试 / vet / 编译 | ✅ |
| 通道名称写入 `.sal` | ❌ 未实现（格式未验证，故意不启用） |
