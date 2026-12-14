# 代码功能索引

## 顶层

| 路径 | 职责 |
| --- | --- |
| `AGENTS.md` | AI/开发者修改约束与验证要求 |
| `README.md` | 项目入口与快速开始 |
| `docs/` | 架构、开发、构建、接口、索引 |
| `scripts/check-macservice-sync.py` | controller/macservice 副本一致性检查 |
| `verification/` | 本地验证数据（git 忽略） |

## capture-controller

| 路径 | 功能 |
| --- | --- |
| `cmd/capture-controller/main.go` | 入口、子命令分发、用法 |
| `cmd/capture-controller/serve.go` | 单/多会话服务生命周期、配置加载 |
| `cmd/capture-controller/calibration.go` | 校准扫描/部署命令 |
| `internal/api/server.go` | HTTP 路由、请求体处理 |
| `internal/api/client.go` | CLI 使用的 HTTP 客户端 |
| `internal/httpx/httpx.go` | 单/多会话共用的 JSON、错误响应与回环校验 |
| `internal/core/controller.go` | 状态机、配置应用、连接、设备选择 |
| `internal/core/capture.go` | 开始/停止、等待、保存与失败收尾 |
| `internal/core/status.go` | 状态快照结构 |
| `internal/saleae/grpc_backend.go` | Automation API gRPC 连接与采集调用 |
| `internal/saleae/requests.go` | 采集请求、触发与毛刺过滤转换 |
| `internal/saleae/errors.go` | gRPC/Saleae 错误映射 |
| `internal/saleae/backend.go` | 后端接口 |
| `internal/mock/backend.go` | 无硬件 Mock 后端 |
| `internal/cli/cli.go` | CLI 入口、Options、用法 |
| `internal/cli/commands.go` | start/stop/status/devices/sessions 输出 |
| `internal/cli/service.go` | 服务探测、自动拉起、可执行文件定位 |
| `internal/cli/proc_unix.go` / `proc_windows.go` | 按平台配置脱离进程属性 |
| `internal/multiserver/server.go` | 多会话 HTTP 路由 |
| `internal/session/config.go` | sessions YAML |
| `internal/session/manager.go` | 会话运行时管理 |
| `internal/calibration/calibration.go` | 官方 `.cal` 校验与部署 |
| `internal/config/config.go` | 配置类型、默认值、加载/保存、归一化 |
| `internal/config/validate.go` | 配置校验 |
| `internal/config/channels.go` | 已启用通道索引 |
| `internal/config/paths.go` | 输出路径与触发/裁剪辅助 |
| `internal/config/capabilities.go` | 设备能力、采样率、阈值校验 |
| `internal/logging/logging.go` | 日志文件与内存日志 |
| `configs/` | 单/多设备 YAML 示例 |
| `proto/`、`tools/protogen/` | 官方 proto 与生成工具 |

各包下的 `*_test.go` 为对应单元测试；`internal/saleae/pb/` 为 protoc 生成代码。

## desktop

| 路径 | 功能 |
| --- | --- |
| `doc.go` | 包说明与根目录 Go 文件平台/职责分组 |
| `main.go` / `form.go` | macOS Energy WV 入口与主窗口 |
| `native_darwin.go` | 定位 app 内 `libenergy.dylib` |
| `app_windows.go` | Windows WebView2 壳、资源服务、IPC shim |
| `service.go` | 控制器进程生命周期与重启 |
| `headless.go` | Headless server 生命周期 |
| `api_proxy.go` | 本机 HTTP 代理、app.info |
| `web_assets.go` | 内嵌 `web/` 单页界面 |
| `logging.go` | 桌面壳与界面错误写入 `service/desktop.log` |
| `shell_unix.go` | 在 `~/.zshrc`/`~/.bashrc` 安装 `saleae` 命令与别名 |
| `shell_windows.go` | 在用户 PATH 的 `WindowsApps` 安装 `saleae.cmd`/`capture-controller.cmd` |
| `config_file.go` | YAML 路径、读写、模板 |
| `multi_config.go` | sessions YAML、多设备模板/限制 |
| `ipc_bridge.go` | Energy IPC 注册 |
| `picker_darwin.go` / `picker_windows.go` | 原生文件/目录选择 |
| `icon_windows.go` | Windows 窗口图标 |
| `service_windows_*.go` | 按架构嵌入控制器与 Windows 进程属性 |
| `service_other.go` | 非 Windows 的空进程属性实现 |
| `helpers_test.go` | 配置路径、IPC 参数与服务地址测试 |
| `cmd/windows-launcher/` | 单 exe 外层启动器 |
| `macservice/` | macOS 11 服务构建副本 |
| `scripts/` | Windows/macOS 构建、fat 工具、图标工具 |
| `assets/` | 源资源与生成文件（见 assets/README.md） |

## desktop/web

按加载顺序：

| 文件 | 功能 |
| --- | --- |
| `index.html` | 单页结构与脚本加载顺序 |
| `css/base.css` | 变量、重置、滚动条 |
| `css/layout.css` | 顶栏、侧栏、页面容器 |
| `css/components.css` | 状态、表单、按钮、通道、触发、会话、日志 |
| `css/pages.css` | 关于/API、提示、服务器选择、模态、响应式 |
| `js/core.js` | 常量、state、工具、全局作用域说明 |
| `js/config-file.js` | YAML 路径/读写/默认值 |
| `js/multi-device.js` | 多设备行、扫描、导入/写入 |
| `js/server-mode.js` | 服务器选择、模式切换 |
| `js/bridge.js` | IPC 调用、HTTP 代理 API、服务地址 |
| `js/automation.js` | CLI/HTTP 文档、复制、服务重启 |
| `js/devices.js` | 设备能力、采样率计算 |
| `js/rate-controls.js` | 采样率、单位和设备档位约束 |
| `js/channel-controls.js` | 通道表、毛刺过滤与触发通道 |
| `js/config-widgets.js` | 配置控件填充与采集参数收集 |
| `js/rendering.js` | 通道、会话、设备、日志、状态渲染 |
| `js/data.js` | 状态轮询、日志、配置/设备/会话加载 |
| `js/actions.js` | 应用配置、采集、连接、设备选择、校准 |
| `js/ui.js` | 对话框、页面导航、事件绑定 |
| `js/bootstrap.js` | 初始化与定时轮询 |

所有 JS 在 `index.html` 中按顺序加载并共享全局词法作用域；不要改变顺序。
