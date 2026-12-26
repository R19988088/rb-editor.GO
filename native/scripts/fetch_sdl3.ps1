# 下载 SDL3 Windows 运行库到 third_party/sdl3/win64（third_party 不入库）
$ErrorActionPreference = 'Stop'
$ver = '3.4.0'
$root = Split-Path -Parent $PSScriptRoot
$dst = Join-Path $root 'third_party\sdl3\win64'
New-Item -ItemType Directory -Force -Path $dst | Out-Null
$tmp = Join-Path $env:TEMP "SDL3-$ver-win32-x64.zip"
if (-not (Test-Path $tmp)) {
    curl.exe -L --fail --max-time 120 -o $tmp "https://www.libsdl.org/release/SDL3-$ver-win32-x64.zip"
    if ($LASTEXITCODE -ne 0) { throw "下载 SDL3 失败" }
}
$x = Join-Path $env:TEMP "sdl3-$ver"
Expand-Archive -LiteralPath $tmp -DestinationPath $x -Force
$dll = Get-ChildItem $x -Recurse -Filter 'SDL3.dll' | Select-Object -First 1
if (-not $dll) { throw '压缩包里没有 SDL3.dll' }
Copy-Item $dll.FullName (Join-Path $dst 'SDL3.dll') -Force
Copy-Item $dll.FullName (Join-Path $root 'build\SDL3.dll') -Force -ErrorAction SilentlyContinue
Write-Host "SDL3.dll -> $dst"