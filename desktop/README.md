# desktop

桌面应用源码。macOS 使用 Energy WV，Windows 使用纯 Go WebView2；两端共享
`web/` 界面和相同的 IPC 通道。

## 目录

- 根目录 Go 文件：桌面壳、服务/Headless 生命周期、配置与 IPC。
  平台文件以 `_darwin`/`_windows` 后缀区分；完整分组见 `doc.go` 包注释。
- `web/`：HTML + 拆分后的 CSS/JS。
- `macservice/`：macOS 11 服务构建副本，内部包需与 controller 同步。
- `scripts/`：构建、打包和图标工具。
- `assets/`：源资源与生成的内嵌二进制。

## 前端加载

`web/index.html` 按顺序加载 classic script，不使用打包器。所有 JS 文件共享
同一个全局词法作用域；函数和 `state` 可跨文件直接引用。不要调整顺序或改成
ES module，除非完成 macOS/Windows 双端验证。

## 构建

- Windows：`scripts/build-windows.ps1`
- macOS：`scripts/package-macos-universal.sh`

详细工具链与输出见 `docs/BUILD.md`。构建生成的控制器/服务切片和 `dist/`
不进入 git。

macOS 发布包在构建时会用 rcodesign 预签名 Universal2 bundle；用户只需
`xattr -cr` 后启动。若构建时未预签名，`run-macos.command` 会用系统
`codesign` 补签。

## 验证

建议把 `LOCALAPPDATA` 指向仓库内 `verification/<case>/appdata`，使用
`SALEAE_MOCK=1` 运行，覆盖采集、配置、自动化和 Headless 多设备页面。
