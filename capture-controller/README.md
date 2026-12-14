# capture-controller

Saleae Logic 2 自动抓波的常驻控制器。提供 HTTP API、CLI 和 `serve --multi`
多设备会话；桌面界面在仓库根目录的 `desktop/`。

## 命令

```powershell
# 常驻服务（默认监听 127.0.0.1:8765）
go run ./cmd/capture-controller serve --config configs/default.yaml

# 无硬件验证
go run ./cmd/capture-controller serve --mock

# 终端控制（应用或 serve 正在运行时）
go run ./cmd/capture-controller start
go run ./cmd/capture-controller stop --discard
go run ./cmd/capture-controller stop --force-save
go run ./cmd/capture-controller stop --save .\captures\wave.sal
go run ./cmd/capture-controller status
```

多设备：

```powershell
go run ./cmd/capture-controller serve --multi configs/sessions.example.yaml
go run ./cmd/capture-controller sessions
go run ./cmd/capture-controller start --session DUT-A
go run ./cmd/capture-controller stop --session DUT-A --discard
go run ./cmd/capture-controller stop --session DUT-A --force-save
go run ./cmd/capture-controller start --all
go run ./cmd/capture-controller stop --all --discard
go run ./cmd/capture-controller stop --all --force-save
```

## 测试与构建

```powershell
go test ./...
go build -mod=vendor -trimpath -ldflags "-s -w" -o capture-controller.exe ./cmd/capture-controller
```

控制器不包含桌面 GUI。Windows 单 exe 和 macOS Universal2 的桌面应用由
`desktop/` 下的脚本构建，并自动把本控制器嵌入应用。

## 校准

仅使用从 `https://downloads.saleae.com/calibration/` 下载的原始 `.cal`，
不要使用 Logic 2 GUI 缓存。文件需命名为 `<十进制设备ID>-1.cal`。
macOS 目录：`~/Library/Application Support/LogicAutomation/calibration/`。
Windows/Linux 默认目录尚未确认，请通过 `calibration --dir` 显式指定。
