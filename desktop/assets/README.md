# assets

## 入库的源资源

- `app.ico`、`app.icns`、`app-icon.png`：应用图标。
- `libenergy-amd64.dylib`、`libenergy-arm64.dylib`：macOS Energy WV 运行库，
  打包时合成 Universal2。

## 构建生成物（不入库）

- `capture-controller-windows-amd64.exe`
- `capture-controller-windows-arm64.exe`
- `capture-service-amd64`
- `capture-service-arm64`
- `desktop/cmd/windows-launcher/payloads.zip`

这些文件由 `desktop/scripts/` 下的构建脚本生成；不要手工修改或提交。
