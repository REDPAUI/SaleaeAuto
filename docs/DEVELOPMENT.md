# 开发指南

## 快速开始

```powershell
cd capture-controller
go test ./...
go run ./cmd/capture-controller serve --mock
```

另一个终端可直接验证 CLI：

```powershell
go run ./cmd/capture-controller status
go run ./cmd/capture-controller start
go run ./cmd/capture-controller stop
```

桌面端：

```powershell
.\desktop\scripts\build-windows.ps1 -Go C:\Go1.27.3\bin\go.exe
.\desktop\dist\windows\SaleaeCaptureController.exe
```

不带 `SALEAE_MOCK` 时，应用会连接配置中的真实 Automation Server。

## 本地验证工作区

所有验证数据放在仓库内 `verification/<case>/`，该目录已被 git 忽略。
Windows 下建议重定向 `LOCALAPPDATA`：

```powershell
$env:LOCALAPPDATA = "$PWD\verification\manual\appdata"
$env:SALAE_DATA_DIR = "$PWD\verification\manual\service-data"
$env:SALEAE_MOCK = "1"
$env:WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS = "--remote-debugging-port=9222"
.\desktop\dist\windows\SaleaeCaptureController.exe
```

不要把测试数据写到用户 AppData、桌面或系统临时目录。

## 前端修改

前端是 classic script + 全局词法作用域，不使用打包器：

- `desktop/web/css/`：base → layout → components → pages。
- `desktop/web/js/`：按 `index.html` 中的顺序加载。
  - `core`：常量、state、工具函数。
  - `config-file` / `multi-device`：YAML 与多设备配置。
  - `server-mode`：服务器模式与连接。
  - `bridge`：IPC/HTTP 桥。
  - `automation`：命令文档、复制、服务重启。
  - `devices` / `config-widgets`：设备能力和配置控件。
  - `rendering` / `data` / `actions`：渲染、轮询、采集动作。
  - `ui` / `bootstrap`：对话框、导航、事件绑定和初始化。

配置写入通过 `core.js` 的 `queueConfigWrite` 串行执行，并用 `state.configSeq`、
`state.configDirty` 忽略过期响应；新增修改配置的异步入口应复用同一队列。Logic 2
服务重连后优先把当前界面配置重新应用到控制器，避免新启动服务的默认配置覆盖界面。

修改后至少回归：

1. 模式切换与“应用配置”。
2. 开始、停止并保存。
3. 自动化页命令文本和服务重启。
4. Headless 多设备页与逐设备配置。
5. 日志、关于、校准检查。

## controller / macservice 同步

`desktop/macservice/internal` 是 `capture-controller/internal` 的副本，用于
macOS 11 兼容构建。修改内部包后同步并检查：

```powershell
python scripts\check-macservice-sync.py
```

不要只改一侧；桌面在 macOS 上运行的是 macservice 副本。

## 真实设备与校准

- 连接真实设备前在 Logic 2 中启用 Automation Server，默认端口 10430。
- 离线校准只接受官网原始 `.cal`，文件名为 `<十进制设备ID>-1.cal`。
- Windows/Linux 校准目录未确认，测试时通过 `--dir` 显式指定。
- 不把 GUI 缓存的 `.cal` 当作可部署文件。

## 变更记录

任何可能改变行为的修复或性能优化必须单独记录，在得到确认前不要直接混入
纯重构提交。重构提交应保持 API、CLI 输出、YAML 和 UI 行为不变。
