#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GO_APP="${GO_APP:-${GO:-go}}"
GO_SERVICE_INTEL="${GO_SERVICE_INTEL:-$GO_APP}"
GO_SERVICE_ARM="${GO_SERVICE_ARM:-$GO_APP}"
RCODESIGN="${RCODESIGN:-}"
if [ -z "$RCODESIGN" ] || [ ! -x "$RCODESIGN" ]; then
  echo "错误: macOS 发布构建必须通过 RCODESIGN 指定 rcodesign 0.29.0，并完成 Universal2 预签名。" >&2
  exit 1
fi

BUILD="$ROOT/dist/mac-universal/build"
APP="$ROOT/dist/mac-universal/SaleaeCaptureController.app"
rm -rf "$ROOT/dist/mac-universal"
mkdir -p "$BUILD" "$APP/Contents/MacOS" "$APP/Contents/Frameworks" "$APP/Contents/Resources" "$ROOT/assets"

# macOS service slices: Intel with Go 1.22 (minOS 10.13), arm64 with Go 1.24
# (minOS 11.0). The arm64 app slice also uses Go 1.22 so the bundle supports 11.0.
(
  cd "$ROOT/macservice"
  GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 \
    "$GO_SERVICE_INTEL" build -trimpath -ldflags "-s -w" \
    -o "$ROOT/assets/capture-service-amd64" ./cmd/capture-service
  GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 \
    "$GO_SERVICE_ARM" build -trimpath -ldflags "-s -w" \
    -o "$ROOT/assets/capture-service-arm64" ./cmd/capture-service
)

(
  cd "$ROOT"
  GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 "$GO_APP" build -tags prod -trimpath -ldflags "-s -w" -o "$BUILD/app-arm64" .
  GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 "$GO_APP" build -tags prod -trimpath -ldflags "-s -w" -o "$BUILD/app-amd64" .
)

python "$ROOT/scripts/make-fat.py" "$APP/Contents/MacOS/SaleaeCaptureController" "$BUILD/app-amd64" "$BUILD/app-arm64"
python "$ROOT/scripts/make-fat.py" "$APP/Contents/Frameworks/libenergy.dylib" "$ROOT/assets/libenergy-amd64.dylib" "$ROOT/assets/libenergy-arm64.dylib"
python "$ROOT/scripts/make-fat.py" "$APP/Contents/Resources/capture-controller" "$ROOT/assets/capture-service-amd64" "$ROOT/assets/capture-service-arm64"
cp "$ROOT/assets/app.icns" "$APP/Contents/Resources/AppIcon.icns"
printf 'APPL????\r\n' > "$APP/Contents/PkgInfo"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key><string>SaleaeCaptureController</string>
  <key>CFBundleIdentifier</key><string>com.w52bai.saleae.capture</string>
  <key>CFBundleName</key><string>Saleae Capture Controller</string>
  <key>CFBundleDisplayName</key><string>Saleae 自动抓波控制器</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.2.23</string>
  <key>CFBundleVersion</key><string>0.2.23</string>
  <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
  <key>CFBundleSignature</key><string>proj</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundleDevelopmentRegion</key><string>English</string>
  <key>LSMinimumSystemVersion</key><string>10.15</string>
  <key>LSUIElement</key><false/>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSPrincipalClass</key><string>TCocoaApplication</string>
  <key>NSAppTransportSecurity</key>
  <dict>
    <key>NSAllowsArbitraryLoads</key><true/>
  </dict>
</dict>
</plist>
PLIST

cat > "$ROOT/dist/mac-universal/run-macos.command" <<'CMD'
#!/bin/bash
cd "$(dirname "$0")" || exit 1
APP="SaleaeCaptureController.app"
xattr -cr "$APP" 2>/dev/null || true
chmod +x "$APP/Contents/MacOS/SaleaeCaptureController" \
  "$APP/Contents/Frameworks/libenergy.dylib" \
  "$APP/Contents/Resources/capture-controller" 2>/dev/null || true
# macOS 26 的辅助功能服务注册要求 app bundle 有完整签名；Go linker 只给
# 主程序留下 identifier=a.out 的 ad-hoc 签名，直接打开会在
# NSApplication finishLaunching 的 AX 注册阶段 SIGABRT。使用系统自带
# codesign 重新签整个 bundle，不引入任何外部依赖。
if [ ! -d "$APP/Contents/_CodeSignature" ] && command -v codesign >/dev/null 2>&1; then
  codesign --force --sign - "$APP/Contents/Frameworks/libenergy.dylib" >/dev/null 2>&1 || true
  codesign --force --sign - "$APP/Contents/Resources/capture-controller" >/dev/null 2>&1 || true
  if ! codesign --force --deep --sign - --identifier com.w52bai.saleae.capture "$APP"; then
    echo "签名失败：请确认 app 位于可写目录，并手动执行 codesign --force --deep --sign - $APP" >&2
    exit 1
  fi
fi
open "$APP"
CMD
chmod +x "$ROOT/dist/mac-universal/run-macos.command" || true
chmod +x "$APP/Contents/MacOS/SaleaeCaptureController" \
  "$APP/Contents/Frameworks/libenergy.dylib" \
  "$APP/Contents/Resources/capture-controller" 2>/dev/null || true

# 发布包推荐在构建机上用 rcodesign 预签名，使 Intel 10.15+ 与
# Apple Silicon 11+ 共用同一份已签名 Universal2 bundle。
"$RCODESIGN" sign --binary-identifier com.w52bai.saleae.capture "$APP"

python "$ROOT/scripts/check-macos-release.py" "$APP"

OUT="$ROOT/dist/SaleaeCaptureController-macos-universal-0.2.23.tar.gz"
tar --mode=755 -C "$ROOT/dist/mac-universal" -czf "$OUT" SaleaeCaptureController.app run-macos.command
echo "$OUT"
ls -lh "$OUT"
