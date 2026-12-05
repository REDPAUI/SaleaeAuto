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

- 连接 Logic 2 桌面版，或使用 `logic_automation_server` Headless 服务。
- 配置数字和模拟通道、官方采样率、数字阈值、触发条件和毛刺过滤。
- 支持 Looping、Timer、数字触发三种采集方式。
- 多设备模式：每台设备使用独立配置和输出文件，最多 4 台。
- 自动保存为 `.sal`，也可在自动化页面复制终端/HTTP 控制命令。
- 支持离线校准文件检查，适配没有网络或不能安装额外联网组件的环境。

## Windows 使用

1. 运行 `SaleaeCaptureController.exe`。
2. 首次启动选择 `logic2_server` 或 `Headless_server`。
3. 选择设备，配置通道和采集参数。
4. 点击“开始采集”，结束后点击“停止并保存”。

Windows 单文件版本已包含 x64 和 ARM64 两种架构，系统会自动选择对应版本。

## macOS 使用

1. 解压 `SaleaeCaptureController-macos-universal-0.2.1.tar.gz`。
2. 在终端进入解压目录，执行：

```bash
xattr -cr SaleaeCaptureController.app
open SaleaeCaptureController.app
```

如果系统提示无法验证开发者或应用已损坏，请再次确认已执行 `xattr -cr`。
发布包已包含 Universal2 双架构和签名，不需要安装额外运行库。

## 连接 Logic 2

使用 `logic2_server` 时：

1. 打开 Logic 2。
2. 在 Preferences 中启用 Automation Server。
3. 默认地址为 `127.0.0.1:10430`；如果修改过端口，请在软件中填写相同地址。
4. 在软件中选择设备并开始采集。

## 使用 Headless 服务

选择 `Headless_server` 时，需要指定 `logic_automation_server` 可执行文件。
确认后软件会自动启动该服务并等待端口就绪。

多设备模式下：

1. 选择 sessions YAML 保存位置。
2. 填写 Headless 地址并扫描设备。
3. 从下拉框选择每台设备的 ID。
4. 设置每台设备的输出文件，最多 4 台。
5. 进入“多设备”页面，分别启动、停止或修改每个会话的配置。

每个会话会生成独立的 `.sal` 文件。

## 采集配置

- **采集模式**：Looping、Timer、Trigger。
- **数字采样率**：按设备支持的官方档位填写。
- **模拟采样率**：启用模拟通道后按设备档位设置。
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

## 常见问题

**Logic 2 显示未连接**

确认 Logic 2 已启动、Automation Server 已启用，并且软件中的地址和端口与
Logic 2 一致。

**Headless 启动失败**

确认选择的是可执行的 `logic_automation_server`，地址端口未被其他程序占用，
并且没有以只读方式运行软件。

**多设备会话失败**

确认每个会话的设备 ID 不同、输出文件不重名，且设备数量不超过 4 台。

**macOS 提示应用已损坏**

在解压目录执行 `xattr -cr SaleaeCaptureController.app` 后重新打开。

**`.sal` 文件无法打开**

确认使用支持当前采集格式的 Logic 2 版本打开文件。

## 版本

当前版本：0.2.1
