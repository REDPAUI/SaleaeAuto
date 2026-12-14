# 编译与打包

## 工具链

| 目标 | Go 版本 | 说明 |
| --- | --- | --- |
| capture-controller | 1.27.3 | `go.mod` 指定；`-mod=vendor` |
| desktop Windows 壳 | 1.27.3 | 与控制器共用同一套工具链 |
| desktop macOS 主程序 | 1.22.12 | Intel 最低 10.15，arm64 最低 11.0 |
| macservice Intel | 1.22.12 | 最低 10.15 |
| macservice arm64 | 1.24.13 | 最低 11.0 |

不要升级这些版本；它们直接决定最低 macOS 版本。Windows 构建需要 PowerShell，
macOS 打包需要 Python 3（`make-fat.py` 仅用标准库）。

## 测试

```powershell
cd capture-controller
go test ./...
cd ..\desktop\macservice
go test ./...
cd ..\..
python scripts\check-macservice-sync.py
```

Windows 桌面辅助函数测试需要先生成内嵌控制器：

```powershell
.\desktop\scripts\test-desktop.ps1 -Go C:\Go1.27.3\bin\go.exe
```

## Windows 单 exe

```powershell
.\desktop\scripts\build-windows.ps1 -Go C:\Go1.27.3\bin\go.exe
```

脚本执行顺序：

1. 从 `capture-controller` 构建 Windows amd64/arm64 控制器（控制台程序）。
2. 写入 `desktop/assets/capture-controller-windows-*.exe`（git 忽略）。
3. 构建桌面 payload amd64/arm64，压缩为
   `desktop/cmd/windows-launcher/payloads.zip`（git 忽略）。
4. 构建 x64 外层 launcher：
   `desktop/dist/windows/SaleaeCaptureController.exe`。

发布物只依赖 Windows 10/11 与系统 WebView2 Runtime；控制器、
WebView2Loader 和双架构 payload 均在外层 exe 内。

## macOS Universal2

```bash
RCODESIGN=/path/rcodesign \
GO_APP=/path/go1.22.12/bin/go \
GO_SERVICE_INTEL=/path/go1.22.12/bin/go \
GO_SERVICE_ARM=/path/go1.24.13/bin/go \
./desktop/scripts/package-macos-universal.sh
```

脚本执行顺序：

1. 用 macservice 构建 amd64/arm64 服务切片。
2. 用 Go 1.22 构建桌面主程序的 amd64/arm64 切片。
3. 用 `desktop/scripts/make-fat.py` 合成 Universal2 主程序、`libenergy.dylib`
   和服务。
4. 写入 Info.plist、PkgInfo、图标和 `run-macos.command`。
5. 必须用 `RCODESIGN` 指向 rcodesign 0.29.0，对 Universal2 app 做 ad-hoc
   预签名；两个架构切片、主程序、dylib 和控制器都会签名。
6. 自动运行 `desktop/scripts/check-macos-release.py`，校验
   `NSPrincipalClass=TCocoaApplication`、双架构、最低系统、双切片签名和
   bundle `_CodeSignature`；失败则不出包。
7. 输出 `desktop/dist/SaleaeCaptureController-macos-universal-0.2.23.tar.gz`。

预签名包启动时只执行 `xattr -cr`、补执行权限并 `open`；如果包没有
`Contents/_CodeSignature`，启动脚本才用系统自带 `codesign` 补签。
macOS 26 的辅助功能服务注册要求 bundle 签名，只有 Go linker 的 `a.out`
标识会在 `finishLaunching` 阶段触发 SIGABRT。最低系统：Intel 10.15、
Apple Silicon 11.0。

## 生成物

以下内容不进入 git：

- `desktop/dist/`
- `desktop/assets/capture-controller-windows-*.exe`
- `desktop/assets/capture-service-amd64|arm64`
- `desktop/cmd/windows-launcher/payloads.zip`
- `capture-controller/dist/`
- `verification/`

## 版本与兼容性

- 应用版本：`0.2.23`（`desktop/api_proxy.go`、Info.plist、包名）。
- 协议：Saleae Automation API 1.0.0。
- 不改变产物命名、目录和已有命令行入口，除非同步更新本文档与 README。
