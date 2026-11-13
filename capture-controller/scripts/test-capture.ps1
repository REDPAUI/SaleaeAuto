<#
.SYNOPSIS
  演示 Shell 自动化：capture-controller start 与 capture-controller stop 是两个独立进程。

.EXAMPLE
  .\scripts\test-capture.ps1 -Config configs\default.yaml -Save .\captures\test.sal

.EXAMPLE
  .\scripts\test-capture.ps1 -Mock -Command "powershell -File .\run_test.ps1"
#>
param(
    [string]$Config = "configs\default.yaml",
    [string]$Save = ".\captures\shell-test.sal",
    [string]$Api = "",
    [switch]$Mock,
    [string]$Command = "",
    [int]$Seconds = 3,
    [string]$CaptureController = ".\capture-controller.exe"
)

$ErrorActionPreference = "Stop"
$apiArgs = @()
if ($Api -ne "") { $apiArgs = @("--api", $Api) }
$mockArgs = @()
if ($Mock) { $mockArgs = @("--mock") }

$started = $false
try {
    & $CaptureController start --config $Config @apiArgs @mockArgs
    if ($LASTEXITCODE -ne 0) { throw "start 失败（退出码 $LASTEXITCODE）" }
    $started = $true

    if ($Command -ne "") {
        Write-Host ">>> 执行测试命令: $Command"
        Invoke-Expression $Command
        if ($LASTEXITCODE -ne 0) { throw "测试命令失败（退出码 $LASTEXITCODE）" }
    } else {
        Write-Host ">>> 采集 $Seconds 秒..."
        Start-Sleep -Seconds $Seconds
    }
}
finally {
    if ($started) {
        & $CaptureController stop --save $Save @apiArgs
        if ($LASTEXITCODE -ne 0) {
            Write-Error "停止或保存采集失败（退出码 $LASTEXITCODE）"
            exit 1
        }
    }
}
