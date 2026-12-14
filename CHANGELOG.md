# Changelog

## [0.2.1] - 2026-12-05

### 修复

- macOS 主应用类改为 LCL 的 `TCocoaApplication`，修复 `lclSetLCLMainLoop:` 闪退。
- macOS Universal2 包在构建时预签名，用户端只需 `xattr -cr`。

## [0.2.23] - 2026-12-15

### 新增

- “关于”页面新增“Headless 版本”信息（当前配套 `logic_automation_server` 2.4.45-insider.1）并提示版本不匹配风险，README 使用说明同步标注配套版本。

### 文档

- 完善用户 README：补充界面页面、开始/停止按钮语义、采集配置说明、正确的配置/日志/抓波目录、关闭应用清理行为与常见问题。
- 同步更新 API、架构与开发文档：会话状态接口、`app.info.headless_version`、未启用通道采样率语义及前端配置写入串行化说明。

## [0.2.22] - 2026-12-15

### 修复

- 修复点击“应用配置”后配置偶尔被恢复为默认值（如采样率变 0）的问题：未启用数字/模拟通道时保留已填写的采样率，不再静默清零；采集请求仍按未启用通道忽略该侧采样率。
- 配置写操作改为串行执行并忽略过期响应；服务重启、重连或切换服务器模式后优先把当前界面配置重新应用到控制器，避免被新启动服务的默认配置覆盖。
- Windows 关闭应用清理运行时 CLI 时增加短暂重试，减少文件占用导致的 `Access is denied`。

## [0.2.21] - 2026-12-15

### 文档

- 完善应用内“自动化”说明：Logic 2 单设备、Headless 单会话/多会话命令、stop 的三种保存模式、自动安装的 `saleae` 命令与运行时 CLI 清理规则，并补齐 HTTP 接口示例。

## [0.2.20] - 2026-12-15

### 新增

- 自动命令安装扩展到 Windows 和 Linux：Windows 在用户 PATH 的 `WindowsApps` 安装 `saleae.cmd` / `capture-controller.cmd`；Unix 在 `~/.zshrc` 和 `~/.bashrc` 安装 `saleae` 函数，统一读取 `~/.saleae/cli-path`。

## [0.2.19] - 2026-12-15

### 新增

- macOS 启动时自动在 `~/.zshrc` 安装 `saleae` 命令及 `capture-controller` 别名，并写入当前运行时 CLI 路径；关闭应用后路径标记和运行时 CLI 清理，命令提示先打开应用。

## [0.2.18] - 2026-12-15

### 调整

- service 数据、运行时 CLI、配置、日志和抓波文件优先放在应用所在目录的 `SaleaeCaptureController/service/`；应用目录不可写时回退到用户数据目录。
- 支持 `SALAE_DATA_DIR` 显式指定 service 数据目录（验证/测试用）。

## [0.2.17] - 2026-12-15

### 修复

- macOS 应用通过 Cmd+Q/退出事件关闭时也执行服务停止与运行时 CLI 清理（窗口关闭和销毁事件统一且仅执行一次）。

## [0.2.16] - 2026-12-15

### 调整

- 打开应用时才把控制器 CLI 释放到运行时 `service/bin` 目录，关闭应用并停止服务后删除该目录；配置、日志和抓波文件保留。

## [0.2.15] - 2026-12-15

### 修复

- 修复状态轮询时 `updateCaps(true)` 被误判为设备能力变化，导致采样率等配置输入框每次轮询被重置回默认值的问题。

## [0.2.14] - 2026-12-15

### 修复

- Energy macOS IPC 结果改用 base64 JSON 传输，避免单引号拼接吞掉转义导致 `Script error.`、回调不返回和界面死循环离线。

## [0.2.13] - 2026-12-15

### 修复

- 修复 Energy macOS IPC 回传含引号/反斜杠的 JSON 时触发 `Script error.` 且回调不返回，导致界面一直显示离线的问题（IPC 结果改为 JSON 字符串二次编码）。

## [0.2.12] - 2026-12-15

### 修复

- 启动重试时连续轮询控制器状态，避免服务刚就绪却误报“服务仍未就绪”。
- `Script error.` 仍写入日志，但不再重复弹出错误提示；界面成功连接控制器时写入 info 日志。

## [0.2.10] - 2026-12-14

### 诊断

- 捕获事件监听器、定时器和 IPC 回调中的真实异常堆栈，替代 WebKit 脱敏的 `Script error.`。
- 记录轮询/重试失败、IPC 参数解析失败和代理请求失败，便于定位 macOS 界面与服务连接问题。

## [0.2.9] - 2026-12-12

### 兼容性

- 弹窗遮罩改用 `top/right/bottom/left`，兼容不支持 `inset` 的 Safari 13；补充 `-webkit-backdrop-filter`、`-webkit-appearance`、`-webkit-sticky`。
- 浏览器回退请求改用 `AbortController` 超时，兼容不支持 `AbortSignal.timeout` 的旧 WebKit。

## [0.2.8] - 2026-12-12

### 修复

- macOS 10 上优先显示服务器选择弹窗，不再被配置路径 IPC 初始化阻塞。
- 桌面和界面错误写入 `service/desktop.log`，界面错误同时进入日志页；服务启动失败记录路径、参数、`service.log` 末尾和版本探测输出。
- 启动控制器前自动补齐可执行权限，减少 macOS 经归档工具解压后无法启动服务的情况。

## [0.2.7] - 2026-12-05

### 新增

- 终端 `stop` 支持 `--discard`（不保存）和 `--force-save`（按输出配置保存），单会话、多会话和全部会话均可用；命令行不弹确认。

## [0.2.6] - 2026-12-05

### 新增

- 顶栏新增“开始 / 停止 / 保存并停止”三个按钮。停止不保存本次数据；保存并停止会强制保存到当前输出配置。

## [0.2.5] - 2026-12-05

### 修复

- 关闭桌面应用时，本应用启动的控制器与 Headless 服务会一并关闭。
- 若关闭时仍在采集，先请求控制器停止并保存，再终止进程；外部控制器不会被误杀。

## [0.2.4] - 2026-12-05

### 界面

- 恢复 exe/app 的波形图标；顶栏、关于页和模式选择页 logo 改用同款白色波形，保持界面与桌面图标一致。

## [0.2.3] - 2026-12-05

### 界面

- Windows/macOS 应用图标统一为界面使用的蓝色圆角 S 标志，重新生成 ICO/ICNS/Windows 资源。

## [0.2.2] - 2026-12-05

- 新增 macOS 发布硬性检查：`TCocoaApplication`、Universal2、双切片签名、
  最低系统和 bundle 签名；打包脚本必须通过 `RCODESIGN` 预签名。

### 工程化整理

- 前端拆分为 `web/css/` 与按职责排序的 `web/js/` 模块，保持原有 UI 与交互。
- controller 入口、CLI、配置、采集状态机和 gRPC 转换按职责拆分。
- 构建脚本、图标/Fat Mach-O 工具统一到 `desktop/scripts/`。
- 新增桌面辅助函数测试和 controller/macservice 副本同步检查。
- 补齐架构、开发、构建、接口、代码索引文档与 AGENTS.md。
- 修正 macOS 发布构建为 `prod` 模式；构建时用 rcodesign 预签名 Universal2
  bundle，修复 macOS 26 辅助功能注册崩溃，并覆盖 Intel 10.15+/arm64 11+。
- 修正 macOS 主应用类为 LCL 的 `TCocoaApplication`，避免普通 `NSApplication`
  缺少 `lclSetLCLMainLoop:` 导致启动 SIGABRT。
- macOS 16/32px 图标改用简化波形并补齐 Retina 条目，修复小图标雪花纹；Windows 图标资源同步更新。
- desktop 服务探测复用短超时客户端，监听地址解析与进程句柄清理去重；重启错误信息改为显示实际监听地址；补充包注释和代码索引。
- sessions YAML 读取对缺失/非字符串的 name、config 给出明确处理；校准目录扫描不再静默忽略遍历或文件信息读取错误。
- 触发类型统一大小写归一化，未知类型明确报错，避免静默按上升沿抓波；毛刺过滤改用索引查表。
- 桌面采集状态探测改为“空闲/采集中/无法判断”三态，未知状态不再按空闲处理；服务启动失败时清理已拉起进程。
- 多会话配置保存失败时回滚运行时配置；校准文件复制改为临时文件替换，避免留下半截文件。
- 抽取单/多会话共用 HTTP 辅助到 `internal/httpx`，删除未使用的 `ChannelTemplate` 与前端 `esc`/`triggerLabel`/`coerceRate`；YAML 转 JSON 统一为单一辅助。

### 兼容性

- HTTP/CLI/IPC/gRPC 接口、YAML 配置格式、UI 与平台目标保持不变。
- Windows 仍为单 exe 双架构 payload；macOS 仍为 Universal2。
