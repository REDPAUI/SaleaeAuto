# AGENTS.md

本文件约束后续 AI 与程序员对本仓库的修改。目标是保持现有功能、界面、
协议和发布能力稳定，同时让变更可验证、可追溯。

## 不可破坏的边界

- 不改变现有功能、总体架构、技术栈、UI、交互流程和业务逻辑。
- 不升级 Go、Energy、LCL、gRPC、WebView2 等依赖，除非任务明确要求。
- 不改变 HTTP、IPC、CLI、gRPC 的路径、参数、字段和错误语义。
- 不改变 YAML 配置格式；`capture-controller/configs/` 中的示例是兼容性基线。
- 不降低平台兼容性：Windows 单 exe 同时内嵌 amd64/arm64；macOS Universal2，
  Intel 最低 10.15、Apple Silicon 最低 11.0。
- 不修改或删除 `Saleae_doc/` 下的官方资料。
- 不用 Mock 或静态数据替代真实业务路径；Mock 只用于验证。

## 目录职责

- `capture-controller/`：HTTP API、CLI、常驻服务、多会话与校准逻辑。
- `desktop/`：Energy WV（macOS）与纯 Go WebView2（Windows）桌面壳。
- `desktop/web/`：单页界面；CSS/JS 已按职责拆分，不使用打包器。
- `desktop/macservice/`：为 macOS 11 目标保留的 controller 内部包副本。
- `desktop/assets/`：源资源与构建生成的嵌入二进制，生成物不入库。
- `desktop/scripts/`：构建、打包、图标和 fat Mach-O 工具。
- `docs/`：架构、开发、构建、接口和代码索引。
- `verification/`：本地验证工作区，已被 git 忽略。

## 前端约定

- `desktop/web/index.html` 按顺序加载 `js/*.js`；这些 classic script 共享同一
  全局词法作用域。不要引入 ES module、打包器或改变脚本顺序，除非完成
  Windows 与 macOS 双端验证。
- CSS 分为 `base/layout/components/pages`，必须保持原有 link 顺序。
- 不改变 DOM id、data 属性、文案、布局和交互事件。

## 构建与验证

控制器要求 Go 1.27.3。完整命令见 `docs/BUILD.md`。

```powershell
cd capture-controller
go test ./...
cd ..
python scripts/check-macservice-sync.py
```

Windows 桌面测试与单 exe：

```powershell
.\desktop\scripts\test-desktop.ps1 -Go C:\Go1.27.3\bin\go.exe
```

```powershell
.\desktop\scripts\build-windows.ps1 -Go C:\Go1.27.3\bin\go.exe
```

macOS Universal2：

```bash
RCODESIGN=/path/rcodesign \
GO_APP=/path/go1.22.12/bin/go \
GO_SERVICE_INTEL=/path/go1.22.12/bin/go \
GO_SERVICE_ARM=/path/go1.24.13/bin/go \
./desktop/scripts/package-macos-universal.sh
```

验证必须使用工作区内目录，例如 `verification/<case>/`。运行桌面端时把
`SALAE_DATA_DIR` 指向该目录的 service 子目录，Windows 下同时把
`LOCALAPPDATA` 指向该目录（launcher 解压 payload 仍使用它），避免向应用目录、
用户 AppData 或系统临时目录写入测试数据。

## controller / macservice 同步

`desktop/macservice/internal/` 与 `capture-controller/internal/` 内容必须一致；
修改任一侧后同步另一侧并运行：

```text
python scripts/check-macservice-sync.py
```

该副本存在的原因是可使用较旧 Go 工具链构建 macOS 11 服务，不要随意删除。

## 提交前检查

- `go test ./...`（controller 与 macservice）。
- `python scripts/check-macservice-sync.py`。
- Windows 构建成功，macOS 包必须通过 `desktop/scripts/check-macos-release.py`：
  `NSPrincipalClass=TCocoaApplication`、Universal2 双架构、每切片签名、
  最低系统版本和 bundle `_CodeSignature` 全部正确。
- macOS 发布必须使用 `RCODESIGN` 预签名；未预签名或检查失败不得出包。
- 若改前端，使用 Mock 在 Windows 实跑并覆盖：模式切换、应用配置、开始/停止、
  自动化命令、服务重启、多设备页面。
- 记录未验证项，尤其是真实硬件、macOS 实机和 ARM64 运行结果。
- 不提交 `dist/`、`assets/capture-controller-*`、`assets/capture-service-*`、
  `payloads.zip` 或 `verification/`。
