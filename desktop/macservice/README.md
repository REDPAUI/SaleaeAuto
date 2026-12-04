# macservice

macOS 11 兼容的控制器服务构建副本。桌面 app 的 `Contents/Resources/capture-controller`
由此目录构建，支持 `serve`、CLI 与多会话，但不包含桌面窗口。

## 为什么存在副本

主 controller 的 `go.mod` 要求 Go 1.27.3；而 macOS Intel 10.15 / arm64 11.0
需要更旧的工具链。这里保留与 `capture-controller/internal` 相同的代码，
分别用 Go 1.22.12 / 1.24.13 构建。

## 同步规则

修改 `capture-controller/internal` 后，将对应文件同步到本目录，或在反向修改
后同步回去，并运行：

```text
python scripts/check-macservice-sync.py
```

内部代码（含测试）必须逐字一致；模块路径和 `cmd/capture-service` 入口保持
独立。不要升级这里的 Go 版本或依赖。
