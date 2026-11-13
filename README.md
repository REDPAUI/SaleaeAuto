# Saleae Auto

Saleae Logic 2 自动抓波工具。当前 `develop` 分支是 Go 重写版，旧的 Python 3.11
实现保留在 `master` 分支。

## 当前实现

`capture-controller/` 是当前的单一应用：

- Go + Unison 桌面 GUI，暗色多页面控制台。
- 同一个可执行文件提供 GUI、常驻服务和 `start / stop / status / devices` CLI。
- 通过官方 `saleae.proto` 连接 Logic 2 Automation Server（默认 `127.0.0.1:10430`）。
- 支持 Looping / Timer / Digital Trigger 三种采集模式。
- 支持数字/模拟通道网格、官方采样率档位、阈值、裁剪、毛刺过滤和内存缓冲设置。
- 无硬件时可使用 `--mock` 完整验证 GUI、配置、状态机、CLI 和 HTTP。
- 静态编译，依赖已 vendor，可离线构建。
- Windows 发布为单个 `capture-controller.exe`；macOS 提供 arm64 / x86_64 `.app`。

## 快速开始

```powershell
cd capture-controller
go test ./...
go build -mod=vendor -o capture-controller.exe ./cmd/capture-controller

# Mock 模式，无硬件
.\capture-controller.exe --mock

# 或只用内置 CLI
.\capture-controller.exe start --mock
.\capture-controller.exe status
.\capture-controller.exe stop --save .\captures\wave.sal
```

连接真实设备前，请安装 Logic 2，并在 Preferences 中启用 **Automation Server**
（默认端口 10430）。

## 发布打包

```powershell
cd capture-controller

# Windows：只生成 capture-controller.exe
.\scripts\package-app.ps1

# macOS：生成 arm64 / x86_64 两个 .app
python .\scripts\package-macos.py
```

构建产物在 `capture-controller/dist/`，该目录不会提交到 git。

## 文档

- [使用说明与功能](capture-controller/README.md)
- [HTTP API](capture-controller/docs/API.md)
- [部署与离线运行](capture-controller/docs/DEPLOYMENT.md)
- [已知限制](capture-controller/docs/LIMITATIONS.md)
- [编译与测试记录](capture-controller/docs/BUILD-LOG.md)

## 分支说明

- `develop`：Go 重写版，当前开发线。
- `master`：旧的 Python + Logic 2 Automation API 实现，保留作参考。

## License

MIT
