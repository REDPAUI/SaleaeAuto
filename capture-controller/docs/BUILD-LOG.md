# 编译与测试记录

记录时间：2026-11-11  
环境：Windows 10.0.26200 x64 · Go 1.27.3 windows/amd64 · CGO_ENABLED=0

## 1. 编译与静态检查

```text
$ go build -mod=vendor ./...
（无输出，成功）

$ go test -mod=vendor ./...
ok   .../internal/api       2.789s
ok   .../internal/config    0.570s
ok   .../internal/core      0.171s
?    .../internal/{calibration,cli,gui,logging,mock,saleae,pb} [no test files]

$ go vet -mod=vendor ./...
（无输出，通过）
```

测试覆盖：

- 配置默认值 / YAML 中文往返 / 设备能力校验 / 触发参数 / 重复通道 / 路径防覆盖。
- 状态机：重复开始、重复停止、并发停止、Timed 自动完成、提前停止 Trigger、
  保存失败、WaitCapture 错误、未启用自动保存、显式保存路径、采集中禁止改配置。
- HTTP：health、start/stop、timed 自动保存、400/409 错误格式、非回环访问拒绝、
  Mock 文件命名与真实 `.sal` 不生成。

## 2. 六平台交叉编译

```powershell
.\scripts\build-all.ps1
```

结果（全部成功）：

| 目标 | capture-controller |
| --- | --- |
| windows/amd64 | 30.5 MB |
| windows/arm64 | 28.1 MB |
| darwin/amd64 | 30.6 MB |
| darwin/arm64 | 28.8 MB |
| linux/amd64 | 30.4 MB |
| linux/arm64 | 28.4 MB |

产物位于 `dist\<os>-<arch>\`。macOS/Linux 产物未在目标系统运行验证。
UI 重构后已重新完成六平台编译。

Windows 发布包由 `scripts\package-app.ps1` 生成，只包含一个文件：

```text
dist\capture-controller-windows-amd64-v0.1.0.zip
└── capture-controller.exe
```

`capture-controller.exe` 是控制台子系统，GUI 与 CLI 合并到同一个文件：从终端运行时
正常输出 `start/stop/status/devices`；从资源管理器启动 GUI 时只隐藏属于本进程的控制台。
不再生成 `capturectl.exe`。已实际解压启动、HTTP 健康检查 READY；zip 内容已验证只有
`capture-controller.exe`。

## 2.1 macOS 应用包

```powershell
python .\scripts\package-macos.py
```

生成两个未签名的 `.app`：

```text
dist\capture-controller-macos-arm64-v0.1.0.zip
└── capture-controller.app
dist\capture-controller-macos-x86_64-v0.1.0.zip
└── capture-controller.app
```

- arm64 可执行文件 Mach-O `cputype=0x0100000c`；x86_64 为 `0x01000007`。
- zip 内 `Contents/MacOS/capture-controller` 的 Unix 权限为 `100755`，解压后仍可执行。
- `.app` 包含 `Info.plist`（版本 0.1.0、最低 macOS 11.0、`NSHighResolutionCapable`）。
- 未签名、未公证，未在 macOS 实机运行验证；首次打开需右键 → 打开或 `xattr -cr`。

## 3. 运行验证（Windows + Mock）

| 场景 | 结果 |
| --- | --- |
| `capture-controller serve --mock` | 启动，HTTP 监听 127.0.0.1:18765，连接 Mock，发现 1 个设备 |
| `capture-controller start --no-spawn` | CAPTURING，返回任务 ID 与 capture_id |
| 重复 start | HTTP 409 conflict，未重复开始 |
| `capture-controller stop --save e2e_manual.sal` | COMPLETED，`saved`，生成 `e2e_manual.mock.json`，未生成 `.sal` |
| Timed 1.2 秒采集 | 自动 WaitCapture → 保存 → COMPLETED，无 StopCapture |
| 无服务时 `capture-controller start --mock` | 自动拉起独立服务并成功开始采集 |
| 单文件 CLI | `status/start/devices/stop` 均由 `capture-controller.exe` 执行，cmd 输出正常 |
| `scripts/test-capture.sh` | start → sleep 3 → stop 成功，退出码 0 |
| `scripts/test-capture.ps1` | 同上，生成 `ps_test.mock.json` |
| GUI 启动 | 暗色多页面控制台 1400×900（按屏幕可用区域收缩），精简品牌栏/侧栏/底部状态栏正常 |
| 页面切换 | 设备连接、配置、自动化接口、运行日志、关于均可打开 |
| 配置页 | Logic 2 风格两列：Digital/Analog 通道网格 + 采样率/阈值 + 采集设置/输出；16/16 与 8/8 动态重建 |
| 通道网格 | 每行 8 个带官方配色的通道按钮；All/Clear 可用；启用/关闭后采样率自动校验 |
| 采集模式 | Looping/Timer/Trigger 分段切换；Timer 显示停止时间，Trigger 显示边沿/通道/触发后时长/脉宽 |
| 裁剪/毛刺/缓冲 | 开关与数值可编辑；缓冲可直接输入 GB 或用 ± 步进；保存 YAML 得到 `trim_data_seconds`、`glitch_filter_seconds`、`buffer_size_mb` |
| GUI 发起 Timer 采集 | 界面设为 2 秒后开始，自动保存为 `.mock.json`，状态 COMPLETED |
| 自定义缓冲大小 | 输入 100 GB 保存为 `buffer_size_mb: 102400`；点击 `+` 后为 103424（101 GB） |
| 采样率手输 | 输入 `6.25M` 保存为 `sample_rate: 6250000`，保存后规范显示 `6.25 MS/s`；输入 `6.25` 提示“不是整数 Hz” |
| 错误/路径显示 | 无错误时仅显示“无”；错误以红色多行显示；预览和最近文件换行显示长路径 |
| 官方采样率 | 按数据表离散档位 + 通道数限制；启用通道后自动下调不可用速率；非官方值被拒绝 |
| 关于页 | 仅显示版本、运行环境、校准缓存；已移除“已知限制”和“界面框架” |
| 自动化接口 | PowerShell / Bash 启停脚本 + 复制按钮；页面可滚动 |
| 内存缓冲数字 | 输入框中居中显示 |
| CLI 开始/停止（GUI 轮询） | 底部状态栏显示 采集中 → 已完成 / 已保存，任务 ID 与运行时长同步 |
| GUI 导航/日志 | UIA 触发页面切换；日志页自动滚动、复制/清空/导出按钮存在 |
| GUI 复制日志 | 剪贴板获得完整日志 |
| GUI 保存配置 | 写回 YAML，中文通道名保留 |
| 操作按钮 | 单一互斥按钮：就绪显示“开始采集”，采集中显示“停止并保存” |
| `calibration` | 扫描候选目录并报告“目录不存在”，不修改文件 |

实际截图见 `docs/images/`：

- `gui-top.png`（配置页：数字/模拟通道 + 采样率 + 输出）
- `gui-capturing.png`（CLI 开始采集后，底部状态栏显示采集中）
- `gui-device.png`（设备连接与 3 台 Demo 设备列表）
- `gui-log.png`（独立日志页）

## 4. 未执行的验证

- 真实 Logic 2 连接与真实设备采集（本机未安装 Logic 2，也没有硬件）。
- 真实 `.sal` 文件内容与保存耗时。
- Windows arm64、macOS、Linux 实机运行。
- 真实设备上的采样率组合、阈值、毛刺过滤、触发与提前停止行为。

以上均列入 [LIMITATIONS.md](LIMITATIONS.md) 的待硬件验证清单。
