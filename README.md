# Saleae Auto

Saleae Logic 2 自动抓波工具。`develop` 分支是 Go 重写的桌面应用 + 控制器；
旧的 Python / Unison 实现保留在 `master` 分支。

## 结构

- `desktop/` — Energy WV（macOS）+ 纯 Go WebView2（Windows）桌面壳，
  共享 HTML/CSS/JS 界面；详细说明见 `desktop/README.md`。
- `capture-controller/` — 常驻控制器、HTTP API、CLI、多设备会话与校准。
- `docs/` — [架构](docs/ARCHITECTURE.md)、[开发](docs/DEVELOPMENT.md)、
  [构建](docs/BUILD.md)、[接口](docs/API.md)、[代码索引](docs/INDEX.md)。
- `AGENTS.md` — 后续 AI/开发者必须遵守的修改与验证规范。
- [CHANGELOG.md](CHANGELOG.md) — 工程化重构与发布变更记录。

## 功能

- Logic 2 GUI Automation Server 或 headless `logic_automation_server` 两种模式。
- 数字/模拟通道、官方采样率、阈值、毛刺过滤、触发和输出配置。
- Headless `serve --multi sessions.yaml` 多设备采集，最多 4 台，每台独立 YAML
  与 `.sal`，支持逐设备修改配置。
- 离线校准文件检查与部署：仅使用官方原始 `.cal`，命名为
  `<十进制设备ID>-1.cal`；macOS 目录为
  `~/Library/Application Support/LogicAutomation/calibration/`。
  Windows/Linux 默认目录未确认，需显式指定。
- 终端可控制应用已拉起的服务：

```powershell
& $CLI start
& $CLI stop
& $CLI stop --save ".\captures\terminal.sal"
```

Headless 多设备使用 `--session` / `--all`。自动化页提供多设备示例、HTTP
接口清单和 curl 脚本，均可在应用内复制。

## 构建

控制器要求 Go 1.27.3（`go.mod` 指定）。Windows 桌面端和控制器可用同一套
Go 1.27.3 构建，输出单个 exe：

```powershell
.\desktop\scripts\build-windows.ps1 -Go C:\Go1.27.3\bin\go.exe
```

脚本会先构建 `capture-controller` 的 amd64/arm64 版本并放入
`desktop/assets/`，再生成 x64 启动器和内嵌两个架构 payload 的
`desktop\dist\windows\SaleaeCaptureController.exe`。

macOS Universal2 包需要三套 Go：应用与 macservice Intel 用 Go 1.22.12，
macservice arm64 用 Go 1.24.13（保证 deploy target 为 macOS 11.0）。
发布构建还必须通过 `RCODESIGN` 指定 rcodesign 0.29.0，脚本会自动做
Universal2 预签名并执行硬性发布检查：

```bash
RCODESIGN=/path/rcodesign \
GO_APP=/path/go1.22.12/bin/go \
GO_SERVICE_INTEL=/path/go1.22.12/bin/go \
GO_SERVICE_ARM=/path/go1.24.13/bin/go \
./desktop/scripts/package-macos-universal.sh
```

输出 `desktop/dist/SaleaeCaptureController-macos-universal-0.2.1.tar.gz`。
macOS 发布包已预签名并覆盖 Intel/arm64 两个切片；启动前执行
`xattr -cr SaleaeCaptureController.app` 即可，不需要本机 codesign。
`dist/`、内嵌控制器和 macOS 服务切片属于构建产物，不进入 git。

## 验证

```powershell
cd capture-controller
go test ./...
cd ..\desktop\macservice
go test ./...
cd ..\..
.\desktop\scripts\test-desktop.ps1 -Go C:\Go1.27.3\bin\go.exe
python scripts\check-macservice-sync.py
```

无硬件时用 `--mock` 启动服务或桌面端，可完整验证配置、采集状态机、CLI、
HTTP 和多设备会话。验证数据请放在仓库内 `verification/`，不要写入用户
AppData 或系统临时目录。
