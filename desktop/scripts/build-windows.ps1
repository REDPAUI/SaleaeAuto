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
$payloadDir = Join-Path $root "dist\windows\.payloads"
$launcherDir = Join-Path $root "cmd\windows-launcher"
$zipPath = Join-Path $launcherDir "payloads.zip"
New-Item -ItemType Directory -Force -Path $assets | Out-Null
New-Item -ItemType Directory -Force -Path $payloadDir | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $root "dist\windows") | Out-Null

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOTOOLCHAIN = "local"

# 1. Build the headless controller CLI that gets embedded in the desktop app.
Push-Location $ControllerDir
try {
    foreach ($arch in @("amd64", "arm64")) {
        $env:GOARCH = $arch
        $out = Join-Path $assets "capture-controller-windows-$arch.exe"
        & $Go build -mod=vendor -trimpath -ldflags "-s -w" -o $out ./cmd/capture-controller
        if ($LASTEXITCODE -ne 0) { throw "Windows $arch controller build failed" }
        Write-Host "built controller $arch"
    }
} finally {
    Pop-Location
}

# 2. Build desktop payloads and the single x64 launcher.
Push-Location $root
try {
    $payloads = @()
    foreach ($arch in @("amd64", "arm64")) {
        $env:GOARCH = $arch
        $out = Join-Path $payloadDir "SaleaeCaptureController-$arch.exe"
        & $Go build -trimpath -ldflags "-H=windowsgui -s -w" -o $out .
        if ($LASTEXITCODE -ne 0) { throw "Windows $arch payload build failed" }
        $payloads += $out
        Write-Host "built payload $arch"
    }
} finally {
    Pop-Location
}

Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
if (Test-Path $zipPath) { Remove-Item $zipPath -Force }
$zip = [IO.Compression.ZipFile]::Open($zipPath, [IO.Compression.ZipArchiveMode]::Create)
try {
    foreach ($p in $payloads) {
        [IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
            $zip, $p, [IO.Path]::GetFileName($p),
            [IO.Compression.CompressionLevel]::Optimal) | Out-Null
    }
} finally {
    $zip.Dispose()
}

$env:GOARCH = "amd64"
$outExe = Join-Path $root "dist\windows\SaleaeCaptureController.exe"
Push-Location $root
try {
    & $Go build -trimpath -ldflags "-H=windowsgui -s -w" -o $outExe ./cmd/windows-launcher
    if ($LASTEXITCODE -ne 0) { throw "Windows launcher build failed" }
} finally {
    Pop-Location
}
Remove-Item -Recurse -Force $payloadDir
Write-Host "built $outExe"
