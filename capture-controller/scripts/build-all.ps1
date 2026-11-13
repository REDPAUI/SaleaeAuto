<#
.SYNOPSIS
  开发用：在 Windows 上为六个目标平台编译 capture-controller。

.DESCRIPTION
  使用同一份 Go 源码，CGO_ENABLED=0，依赖来自项目的 vendor 目录，因此编译过程
  不需要网络。编译失败会立即抛出并显示真实错误。

  本脚本只生成开发产物，不生成发布包。最终发布包只包含 capture-controller.exe，
  请运行 scripts\package-app.ps1。

.EXAMPLE
  .\scripts\build-all.ps1

.EXAMPLE
  .\scripts\build-all.ps1 -SkipTests

.PARAMETER SkipTests
  跳过 go test ./...

.PARAMETER OutputDir
  产物目录，默认 dist。
#>
param(
    [switch]$SkipTests,
    [string]$OutputDir = "dist"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
$oldGOOS = $env:GOOS
$oldGOARCH = $env:GOARCH
$oldCGO = $env:CGO_ENABLED

function Fail([string]$message) {
    Write-Error $message
    exit 1
}

try {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        Fail "找不到 go 命令。请安装 Go 1.27.3 或更高版本并加入 PATH。"
    }
    $goVersion = (& go version)
    Write-Host "==> $goVersion"

    $env:CGO_ENABLED = "0"

    if (-not $SkipTests) {
        Write-Host "==> go test ./..."
        & go test -mod=vendor ./...
        if ($LASTEXITCODE -ne 0) { Fail "go test 失败（退出码 $LASTEXITCODE）" }
    }

    $targets = @(
        @{ OS = "windows"; Arch = "amd64" },
        @{ OS = "windows"; Arch = "arm64" },
        @{ OS = "darwin";  Arch = "amd64" },
        @{ OS = "darwin";  Arch = "arm64" },
        @{ OS = "linux";   Arch = "amd64" },
        @{ OS = "linux";   Arch = "arm64" }
    )

    $built = @()
    foreach ($target in $targets) {
        $os = $target.OS
        $arch = $target.Arch
        $env:GOOS = $os
        $env:GOARCH = $arch
        $dir = Join-Path $OutputDir "$os-$arch"
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $ext = if ($os -eq "windows") { ".exe" } else { "" }
        Write-Host "==> 编译 $os/$arch"

        & go build -mod=vendor -trimpath -ldflags "-s -w" -o (Join-Path $dir "capture-controller$ext") ./cmd/capture-controller
        if ($LASTEXITCODE -ne 0) { Fail "编译失败: $os/$arch capture-controller (退出码 $LASTEXITCODE)" }

        $built += (Join-Path $dir "capture-controller$ext")
    }

    Write-Host ""
    Write-Host "构建完成:"
    foreach ($file in $built) {
        $item = Get-Item $file
        Write-Host ("  {0}  {1:N1} MB" -f $item.FullName, ($item.Length / 1MB))
    }
    Write-Host ""
    Write-Host "注意: 交叉编译成功不代表已在目标系统实际运行验证。"
    Write-Host "发布包请运行 scripts\package-app.ps1（仅包含 capture-controller.exe；GUI 与 CLI 同一个 exe）。"
}
finally {
    $env:GOOS = $oldGOOS
    $env:GOARCH = $oldGOARCH
    $env:CGO_ENABLED = $oldCGO
    Pop-Location
}
