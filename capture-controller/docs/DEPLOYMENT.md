# 部署与离线运行说明

## 1. 运行前提

| 项目 | 要求 |
| --- | --- |
| Saleae Logic 2 | 2.4.0+（Automation API 1.0，proto 头部注明 2.3.56+ 即提供） |
| Logic 2 Automation Server | 必须在 Logic 2 中启用，默认 `127.0.0.1:10430` |
| 操作系统 | Windows 10+ / macOS / 桌面 Linux |
| 运行时依赖 | 本工具为静态 Go 程序，不需要 Go、Python、Node.js 或 WebView |
| USB | 由 Logic 2 自带的驱动完成，本工具不安装也不替换驱动 |

启用 Automation Server 的两种方式（官方文档）：

1. Logic 2 → Preferences（偏好设置）→ 滚动到底部 → 勾选 Automation Server，
   默认端口 10430。
2. 命令行启动 Logic 2 时附加参数：

```text
Windows:  Logic.exe --automation [--automationPort 10500]
macOS:    ./Logic2/Contents/MacOS/Logic --automation
Linux:    ./Logic-2.4.0-master.AppImage --automation
```

`--automationPort` 只改端口，仍需同时传 `--automation`。

## 2. 离线编译

源码已包含 `vendor/`，编译不需要访问公网：

```powershell
$env:CGO_ENABLED = "0"
go build -mod=vendor -trimpath -o capture-controller.exe ./cmd/capture-controller
```

开发调试时可用一键脚本生成六平台产物（只有 `capture-controller.exe`）：

```powershell
.\scripts\build-all.ps1
```

最终 Windows 发布包只包含 `capture-controller.exe`，使用：

```powershell
.\scripts\package-app.ps1
```

macOS 发布包生成 arm64 / x86_64 两个 `.app`：

```powershell
python .\scripts\package-macos.py
```

若系统执行策略禁止运行本地脚本，可显式执行：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-all.ps1
```

产物位于 `dist\<os>-<arch>\`：

```text
windows-amd64  windows-arm64
darwin-amd64   darwin-arm64
linux-amd64    linux-arm64
```

- 脚本设置 `CGO_ENABLED=0`，使用 `-mod=vendor`，任一平台失败都会显示真实错误并退出。
- Unison 与 gRPC 均为纯 Go，可禁用 cgo 交叉编译。
- Windows exe 使用控制台子系统：从 cmd/PowerShell 运行时 CLI 输出正常；从资源管理器
  启动 GUI 时，程序只隐藏属于它自己的控制台，不会影响已打开的终端。

重新生成 gRPC 代码（已有生成结果，通常不需要）：

```bash
# 需要 PATH 中有 protoc-gen-go 与 protoc-gen-go-grpc（不需要 protoc）
cd tools/protogen
go run .
```

`tools/protogen` 是独立 Go module，使用 `protocompile` 解析官方 proto。

## 3. 运行方式

### 3.1 常驻服务（推荐）

```bash
capture-controller serve --config configs/default.yaml
```

- 仅监听配置中的回环地址（默认 `127.0.0.1:8765`），拒绝非本机访问。
- 启动时自动连接 Logic 2；连接失败仍会继续运行，可在 GUI 中重试。
- 退出（Ctrl+C / SIGTERM）时会尝试停止并保存正在进行的采集。

### 3.2 GUI

```bash
capture-controller --config configs/default.yaml
```

GUI 会先探测 API 地址：
- 已有服务：直接连接，不会重复创建；
- 没有服务：以独立进程拉起 `capture-controller serve`（`--mock` 可指定 Mock），
  因此关闭 GUI 不会中断正在采集的后台任务；
- `--no-spawn` 禁止自动拉起。

### 3.3 Shell / CLI

```bash
capture-controller start --config configs/default.yaml
capture-controller status
capture-controller stop --save ./captures/test.sal
```

`start` 在服务未运行时同样会尝试拉起同目录的 `capture-controller`（`--no-spawn` 可禁用）。
`start` 与 `stop` 是两个完全独立的进程，状态由常驻服务保存。

## 4. 开机自启（可选）

### Windows

创建快捷方式放到启动目录，或使用计划任务：

```powershell
schtasks /Create /TN "SaleaeCaptureController" /SC ONLOGON ^
  /TR "\"C:\path\capture-controller.exe\" serve --config \"C:\path\config.yaml\""
```

### Linux（systemd 用户单元）

```ini
# ~/.config/systemd/user/capture-controller.service
[Unit]
Description=Saleae capture controller

[Service]
ExecStart=/opt/capture-controller/capture-controller serve --config /opt/capture-controller/config.yaml
Restart=on-failure

[Install]
WantedBy=default.target
```

```bash
systemctl --user daemon-reload
systemctl --user enable --now capture-controller
```

### macOS

```xml
<!-- ~/Library/LaunchAgents/com.example.saleae-capture.plist -->
<key>ProgramArguments</key>
<array>
  <string>/opt/capture-controller/capture-controller</string>
  <string>serve</string>
  <string>--config</string>
  <string>/opt/capture-controller/config.yaml</string>
</array>
<key>RunAtLoad</key><true/>
```

## 5. 平台运行时说明

### Windows

- 无需额外运行库；使用系统自带 OpenGL/字体。
- 单一 exe 使用控制台子系统：从终端运行时 CLI 输出正常；从资源管理器启动 GUI 时，
  程序只隐藏属于它自己的控制台窗口，不会影响已打开的终端。

### Linux

- 本工具的 GUI 需要 X11 与 OpenGL 运行库：
  Debian/Ubuntu `libx11-6 libgl1`，Fedora `libX11 libglvnd-glx`。
- Wayland 桌面需要 XWayland（桌面发行版通常自带）。
- Logic 2 本身是 GUI 程序，官方不支持无头运行；无显示环境可参考官方文档使用
  `xvfb-run`，并安装 `libatk1.0-0 libatk-bridge2.0-0 libgtk-3-0 libgbm1`。
- 仅 `capture-controller serve` 可以无显示运行，但它仍需要 Logic 2 处于运行状态。

### macOS

- 已提供 `capture-controller.app` 打包（arm64 / x86_64），但未签名、未公证，
  首次打开可能被 Gatekeeper 拦截：

```bash
xattr -cr capture-controller.app
```

也可以在 Finder 中右键 → 打开。
- `.app` 内的 CLI 位于 `Contents/MacOS/capture-controller`，可继续用 `start/stop/status`。
- 正式发布仍建议在 macOS 上执行 `codesign` 和 `notarytool` 签名/公证。
- 使用 Logic 2 的 Mac 版并启用 Automation Server。

## 6. 校准文件

```bash
# 扫描候选目录（不修改任何文件）
capture-controller calibration

# 指定目录扫描
capture-controller calibration --dir "C:\Users\me\AppData\Roaming\Saleae\Logic"

# 从备份复制 .cal 到目标目录（同名文件先备份为 .bak.<时间>）
capture-controller calibration --deploy-from D:\cal-backup --deploy-to "C:\...\calibration"
```

- 候选路径因 Logic 2 版本而异，请用 `--dir` 指定实际目录。
- 复制成功 **不等于** 设备已完成校准；必须用真实设备采集验证。
- 本项目不提供 `ImportCalibration` 之类的虚构 gRPC 方法。

## 7. 文件与日志

| 内容 | 位置 |
| --- | --- |
| 采集文件 | `output.directory` + `output.filename`，默认 `./captures` |
| 日志文件 | `logging.directory`，按天命名 `capture-controller-YYYYMMDD.log` |
| 自动拉起服务的输出 | `logging.directory/service.log` |
| Mock 采集 | `<目标名>.mock.json`，**不会**生成 `.sal` |

相对路径以配置文件所在目录为基准解析。

## 8. 端口与安全

- gRPC：`127.0.0.1:10430`（Logic 2 监听）。
- HTTP：`127.0.0.1:8765`（本工具监听），只允许回环地址，无认证。
- 不要把 HTTP 地址改成 `0.0.0.0`：程序会拒绝启动并提示。
- 防火墙通常无需额外规则。

## 9. 故障排查

| 现象 | 处理 |
| --- | --- |
| 连接失败 `connection refused` | 确认 Logic 2 已启动并勾选 Automation Server；确认端口一致 |
| `API 主版本不兼容` | 升级 Logic 2 或本工具（客户端支持 1.x） |
| `MISSING_DEVICE` | 在 Logic 2 中确认设备已识别；刷新设备列表 |
| `DEVICE_ERROR` / `OUT_OF_MEMORY` | 查看日志与 Logic 2 提示；降低采样率/缓冲 |
| 保存失败 | 检查目录权限、磁盘空间、路径是否被占用 |
| 服务端口被占用 | 可能已有服务在运行；先 `capture-controller status`，不要重复启动 |
