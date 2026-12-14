// Package main 是 Saleae Auto 的桌面壳。
//
// 根目录文件按平台和职责分组：
//   - main.go、form.go、ipc_bridge.go、native_darwin.go、picker_darwin.go：
//     macOS Energy WV 入口、窗口、IPC 与原生选择器。
//   - app_windows.go、icon_windows.go、picker_windows.go、service_windows*.go：
//     Windows 纯 Go WebView2 壳、窗口图标、原生选择器和嵌入控制器。
//   - service.go、headless.go：控制器与 Headless server 的进程生命周期。
//   - api_proxy.go、config_file.go、multi_config.go：IPC 到 HTTP 的代理及
//     YAML 配置读写。
//   - web_assets.go：内嵌 web/ 单页界面；web/ 内文件顺序见 index.html。
//
// 平台差异只存在于窗口、IPC 和进程启动方式；采集状态机与 HTTP API 全部由
// capture-controller 提供，桌面壳不保存采集状态。
package main
