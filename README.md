# Saleae 自动抓波控制器

面向 Saleae Logic 2 的桌面采集工具，用于快速配置数字/模拟通道、设置采样率和
触发条件，并把采集结果保存为 `.sal` 文件。支持 Logic 2 桌面自动化和 Headless
多设备采集。

## 支持环境

| 平台 | 要求 |
| --- | --- |
| Windows | Windows 10/11，x64 或 ARM64；Microsoft Edge WebView2 Runtime（Windows 11 和多数 Windows 10 已自带） |
| macOS | Intel macOS 10.15 及以上，或 Apple Silicon macOS 11 及以上 |

支持的设备包括 Logic Pro 16、Logic Pro 8 和 Logic 8。Headless 模式可同时
采集最多 4 台设备。

## 主要功能

- 连接 Logic 2 桌面版，或使用配套版本的 `logic_automation_server` Headless 服务。
- 配置数字和模拟通道、官方采样率、数字阈值、触发条件和毛刺过滤。
- 支持 Looping、Timer、数字触发三种采集方式。
- 多设备模式：每台设备使用独立配置和输出文件，最多 4 台。
- 支持“停止（不保存）”和“保存并停止”，避免误保存不需要的数据。
- 自动保存为 `.sal`，也可在自动化页面复制终端/HTTP 控制命令。
- 支持离线校准文件检查，适配没有网络或不能安装额外联网组件的环境。

## 界面页面

- **采集**：选择设备、设置采集时长/缓冲/输出，开始采集、停止或保存并停止。
- **通道**：设置数字/模拟采样率、数字阈值、启用通道和数字毛刺过滤。
- **触发**：选择 Looping、Timer 或 Trigger，并配置触发条件。
- **多设备**：Headless 多会话模式下统一启动、停止或编辑每台设备的配置。
- **自动化**：查看当前 `saleae` 命令、HTTP 示例并重启本地服务。
- **日志**：查看桌面壳、界面和控制器日志。
- **关于**：查看应用版本、控制器/API 版本、配套 Headless 版本、服务地址与离线校准检查。

## 开始与停止

- **应用配置**：把界面中的通道、采样率、触发和输出参数应用到控制器；开始采集时也会自动带上当前配置。
- **开始采集**：按当前配置和已选设备开始采集。
- **停止**：停止当前采集且不保存本次数据，下次开始后本次数据不可恢复。
- **保存并停止**：停止当前采集并写入 `.sal` 文件；文件较大时保存可能需要一些时间。
- 终端命令 `saleae stop --discard`（不保存）、`saleae stop --force-save`（保存并停止）和 `saleae stop --save 路径` 语义相同，执行时不需要二次确认。

## Windows 使用

1. 运行 `SaleaeCaptureController.exe`。
2. 首次启动选择 `logic2_server` 或 `Headless_server`。
3. 选择设备，配置通道和采集参数，必要时点击“应用配置”。
4. 点击“开始采集”，结束后按需要点击“停止”或“保存并停止”。

Windows 单文件版本已包含 x64 和 ARM64 两种架构，系统会自动选择对应版本。

## macOS 使用

1. 解压 `SaleaeCaptureController-macos-universal-0.2.23.tar.gz`。
2. 在终端进入解压目录，执行：

```bash
xattr -cr SaleaeCaptureController.app
open SaleaeCaptureController.app
```

如果系统提示无法验证开发者或应用已损坏，请再次确认已执行 `xattr -cr`。
发布包已包含 Universal2 双架构和签名，不需要安装额外运行库。

## 终端控制

Windows、macOS（以及 Linux 桌面构建）首次启动应用后会自动安装 `saleae` 命令，`capture-controller` 是 `saleae` 的别名。

Logic 2 单设备模式：

```bash
saleae status
saleae devices
saleae start
saleae stop --discard
saleae stop --force-save
saleae stop --save ./captures/wave.sal
```

Headless 单会话 / 多会话模式（最多 4 台）：

```bash
saleae sessions
saleae start --session DUT-A
saleae status --session DUT-A
saleae stop --session DUT-A --discard
saleae stop --session DUT-A --force-save
saleae start --all
saleae stop --all --discard
saleae stop --all --force-save
```

- Logic 2 为单设备模式，不使用 `--session/--all`；Headless 模式单设备也用 `--session`。
- 模式由应用启动时的“选择服务器”决定，终端命令只控制当前运行的服务。
- `stop` 默认按 `output.auto_save`；`--discard` 不保存；`--force-save` 强制保存；`--all` 不支持 `--save 路径`。
- macOS/Linux：首次启动后执行一次 `source ~/.zshrc` 或 `source ~/.bashrc`，新开终端会自动加载。
- Windows：新开 cmd/PowerShell 即可，命令安装在用户 PATH 的 `WindowsApps` 目录。
- 关闭应用后，终端命令会提示先打开应用；重新打开应用即可恢复。
- 运行时 CLI 优先释放到应用所在目录的 `SaleaeCaptureController/service/`；配置、日志和抓波文件位置见“日志与数据位置”。

## 连接 Logic 2

使用 `logic2_server` 时：

1. 打开 Logic 2。
2. 在 Preferences 中启用 Automation Server。
3. 默认地址为 `127.0.0.1:10430`；如果修改过端口，请在软件中填写相同地址。
4. 在软件中选择设备并开始采集。

## 使用 Headless 服务

选择 `Headless_server` 时，需要指定配套版本的 `logic_automation_server` 可执行文件
（当前配套版本 `2.4.45-insider.1`，可在软件“关于”页查看）。版本不匹配可能
导致无法连接或采集异常。确认后软件会自动启动该服务并等待端口就绪。

多设备模式下：

1. 选择 sessions YAML 保存位置。
2. 填写 Headless 地址并扫描设备。
3. 从下拉框选择每台设备的 ID。
4. 设置每台设备的输出文件，最多 4 台。
5. 进入“多设备”页面，分别启动、停止或修改每个会话的配置。

每个会话会生成独立的 `.sal` 文件。

## 采集配置

- **采集模式**：Looping、Timer、Trigger。
- **数字采样率**：支持 MS/s、kS/s、S/s 输入；需匹配当前设备与已启用通道组合的官方档位，界面会提示可选范围。
- **模拟采样率**：启用模拟通道后按设备档位设置；未启用模拟通道时可保持当前填写值或 0，采集时会忽略。
- **数字阈值**：Logic Pro 8/16 支持 1.2 V、1.8 V、3.3 V 或 0（设备默认）。
- **毛刺过滤**：只作用于数字通道，可按通道单独启用并设置脉宽。
- **触发**：支持上升沿、下降沿、高脉冲和低脉冲，可设置触发后采集时长。
- **输出**：设置目录和文件名，`{timestamp}` 会自动替换为采集时间。

## 离线校准

Headless 模式如果提示缺少设备校准，需要使用 Saleae 官网手动下载的原始
`.cal` 文件：

- 下载地址：`https://downloads.saleae.com/calibration/`
- 文件名必须改为 `<十进制设备ID>-1.cal`。
- 如果设备 ID 是十六进制，请先转换成十进制。
- macOS 校准目录：
  `~/Library/Application Support/LogicAutomation/calibration/`
- Windows/Linux 请在软件中填写设备实际使用的校准目录。

不要把 Logic 2 GUI 缓存中的 `.cal` 文件当作离线校准文件使用。

## 日志与数据位置

应用优先使用应用所在目录下的 `SaleaeCaptureController/`（即 exe 或 `.app`
所在文件夹）；如果该目录不可写，会回退到用户数据目录。

| 内容 | 位置 |
| --- | --- |
| 配置文件 | `SaleaeCaptureController/logic2_server.yaml`、`SaleaeCaptureController/Headless_server.sessions.yaml` |
| 运行时 CLI | `SaleaeCaptureController/service/bin/`（关闭应用后自动清理） |
| 日志 | `SaleaeCaptureController/service/logs/`，以及 `service/desktop.log`、`service/service.log` |
| 抓波文件 | 默认在 `SaleaeCaptureController/service/captures/`，可在界面中修改输出目录 |

用户数据目录回退位置：

- Windows：`%LOCALAPPDATA%\SaleaeCaptureController\`
- macOS：`~/Library/Application Support/SaleaeCaptureController/`

如果界面提示服务未连接或启动失败，请查看 `service/desktop.log` 和
`service/service.log`。`desktop.log` 记录桌面壳、界面脚本和 IPC 错误；
`service.log` 记录控制器与 Logic 2 连接、抓波和保存过程。

## 关闭应用

关闭应用时会停止由应用启动的控制器和 Headless 服务，并清理运行时 CLI
（`service/bin/` 与 `saleae` 命令使用的路径标记）；配置文件、日志和已生成的
抓波文件会保留。重新打开应用后会自动恢复 `saleae` 命令。

## 常见问题

**Logic 2 显示未连接**

确认 Logic 2 已启动、Automation Server 已启用，并且软件中的地址和端口与
Logic 2 一致。

**Headless 启动失败**

确认选择的是配套版本（当前为 `2.4.45-insider.1`）的可执行
`logic_automation_server`，可在“关于”页核对 Headless 版本；同时确认地址端口
未被其他程序占用，并且没有以只读方式运行软件。

**关闭应用后 `saleae` 命令提示先打开应用**

这是正常行为：关闭应用会清理运行时 CLI。重新打开应用后即可继续使用终端命令。

**多设备会话失败**

确认每个会话的设备 ID 不同、输出文件不重名，且设备数量不超过 4 台。

**macOS 提示应用已损坏**

在解压目录执行 `xattr -cr SaleaeCaptureController.app` 后重新打开。

**`.sal` 文件无法打开**

确认使用支持当前采集格式的 Logic 2 版本打开文件；由当前配套 Headless
（`2.4.45-insider.1`）生成的文件建议使用同版本或更新版本的 Logic 2 打开。

## 版本

当前版本：0.2.23
