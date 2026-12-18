#requires -Version 5.1
<#
  用参照版（现 WebView2 版 build\RBEditor.exe）重新采集黄金集：
    启动参照版（开 CDP 端口）→ 等端口就绪 → 运行 capture-reference.mjs → 关闭参照版

  用法：
    .\parity\run-reference.ps1                 采集到 native\parity\golden
    .\parity\run-reference.ps1 -Port 9334
#>
param(
    [int]$Port = 9333,
    [string]$OutDir = (Join-Path $PSScriptRoot 'golden'),
    [string]$Exe = (Join-Path $PSScriptRoot '..\..\build\RBEditor.exe')
)

$ErrorActionPreference = 'Stop'
$Exe = (Resolve-Path -LiteralPath $Exe).Path
if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot 'capture-reference.mjs'))) {
    throw "找不到 capture-reference.mjs"
}

$oldArgs = $env:WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS
$env:WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS = "--remote-debugging-port=$Port"
Write-Host "启动参照版：$Exe (CDP $Port)"
$proc = Start-Process -FilePath $Exe -PassThru

try {
    $ok = $false
    for ($i = 0; $i -lt 150; $i++) {
        try {
            $r = Invoke-WebRequest -Uri "http://127.0.0.1:$Port/json" -UseBasicParsing -TimeoutSec 1
            if ($r.StatusCode -eq 200) { $ok = $true; break }
        } catch { }
        Start-Sleep -Milliseconds 200
    }
    if (-not $ok) { throw "参照版 CDP 端口 $Port 在 30 秒内没有就绪" }

    & node (Join-Path $PSScriptRoot 'capture-reference.mjs') --port $Port --out $OutDir
    if ($LASTEXITCODE -ne 0) { throw "capture-reference.mjs 失败（exit $LASTEXITCODE）" }
}
finally {
    # 尽量让参照版自己走正常关闭流程（页面 onCloseRequested），失败再强杀
    try {
        & node (Join-Path $PSScriptRoot 'tools\cdp-cli.mjs') --port $Port eval '(() => { window.__rbDesktop && window.__rbDesktop.onCloseRequested(); return "closing"; })()' | Out-Null
    } catch { }
    Start-Sleep -Milliseconds 900
    if (-not $proc.HasExited) {
        Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
    }
    $env:WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS = $oldArgs
}
Write-Host "黄金集已更新：$OutDir"