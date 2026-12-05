# Changelog

## [0.2.1] - 2026-12-05

### 修复

- macOS 主应用类改为 LCL 的 `TCocoaApplication`，修复 `lclSetLCLMainLoop:` 闪退。
- macOS Universal2 包在构建时预签名，用户端只需 `xattr -cr`。

## [Unreleased]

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

### 兼容性

- HTTP/CLI/IPC/gRPC 接口、YAML 配置格式、UI 与平台目标保持不变。
- Windows 仍为单 exe 双架构 payload；macOS 仍为 Universal2。
