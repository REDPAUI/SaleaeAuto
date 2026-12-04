param(
    [string]$Go = "go",
    [string]$ControllerDir = ""
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
if ($ControllerDir -eq "") {
    $ControllerDir = Join-Path $root "..\capture-controller"
}
$ControllerDir = (Resolve-Path $ControllerDir).Path
$assets = Join-Path $root "assets"
New-Item -ItemType Directory -Force -Path $assets | Out-Null

# 桌面包通过 go:embed 内嵌控制器；先把当前主机的 Windows 控制器生成出来。
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:GOTOOLCHAIN = "local"
$out = Join-Path $assets "capture-controller-windows-amd64.exe"
Push-Location $ControllerDir
try {
    & $Go build -mod=vendor -trimpath -ldflags "-s -w" -o $out ./cmd/capture-controller
    if ($LASTEXITCODE -ne 0) { throw "controller build failed" }
} finally {
    Pop-Location
}

Push-Location $root
try {
    & $Go test -count=1 .
    if ($LASTEXITCODE -ne 0) { throw "desktop tests failed" }
} finally {
    Pop-Location
}
