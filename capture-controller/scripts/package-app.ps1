<#
.SYNOPSIS
  Build and package only the capture-controller Windows application.

.DESCRIPTION
  Produces a zip that contains exactly one file: capture-controller.exe.
  The same executable provides the GUI, the resident service and the built-in
  start/stop/status/devices CLI. Config, launcher scripts and docs are not packed.

.EXAMPLE
  .\scripts\package-app.ps1

.EXAMPLE
  .\scripts\package-app.ps1 -SkipTests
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
        Fail "go was not found in PATH. Install Go 1.27.3 or newer first."
    }
    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"

    if (-not $SkipTests) {
        Write-Host "==> go test ./..."
        & go test -mod=vendor ./...
        if ($LASTEXITCODE -ne 0) { Fail "go test failed with exit code $LASTEXITCODE" }
    }

    $main = Get-Content -Raw "cmd/capture-controller/main.go"
    if ($main -notmatch 'const version = "([^"]+)"') {
        Fail "Could not read the application version from cmd/capture-controller/main.go"
    }
    $version = $Matches[1]

    $dir = Join-Path $OutputDir "windows-amd64"
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    $exe = Join-Path $dir "capture-controller.exe"

    Write-Host "==> Building capture-controller.exe (windows/amd64, GUI + CLI in one file)"
    & go build -mod=vendor -trimpath -ldflags "-s -w" -o $exe ./cmd/capture-controller
    if ($LASTEXITCODE -ne 0) { Fail "Build failed with exit code $LASTEXITCODE" }

    # Remove artifacts from the previous packaging layout.
    Get-ChildItem $OutputDir -Filter "SaleaeCaptureController-windows-amd64-*.zip" -ErrorAction SilentlyContinue |
        Remove-Item -Force
    Get-ChildItem $OutputDir -Directory -Filter "SaleaeCaptureController-windows-amd64-*" -ErrorAction SilentlyContinue |
        Remove-Item -Recurse -Force
    Get-ChildItem $OutputDir -Filter "capture-controller-windows-amd64-*.zip" -ErrorAction SilentlyContinue |
        Remove-Item -Force

    $zipName = "capture-controller-windows-amd64-v$version.zip"
    $zipPath = Join-Path $OutputDir $zipName
    $stage = Join-Path $env:TEMP ("capture-controller-package-" + [Guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Force -Path $stage | Out-Null
    try {
        Copy-Item -LiteralPath $exe -Destination (Join-Path $stage "capture-controller.exe") -Force
        Compress-Archive -Path (Join-Path $stage "capture-controller.exe") -DestinationPath $zipPath -Force
    }
    finally {
        Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
    }

    $item = Get-Item $zipPath
    $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zipPath).Hash
    Write-Host ""
    Write-Host ("Release package: {0}" -f $item.FullName)
    Write-Host ("Size:            {0:N1} MB" -f ($item.Length / 1MB))
    Write-Host ("SHA256:          {0}" -f $hash)
    Write-Host "Contents:        capture-controller.exe (GUI + CLI)"
}
finally {
    $env:GOOS = $oldGOOS
    $env:GOARCH = $oldGOARCH
    $env:CGO_ENABLED = $oldCGO
    Pop-Location
}
