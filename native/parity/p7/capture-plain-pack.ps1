#requires -Version 5.1
# P7.1 验收截图：用“明文包”（未加密）真实谱包启动，确认可直接导入。
param(
  [string]$Exe = (Join-Path $PSScriptRoot '..\..\build\RBEditor-P7.1.exe'),
  [string]$Sample = 'E:\下载\动感弹珠 rb 谱面\RBHOT AC VOLZZA PACK\ANTI-HERO.rb',
  [string]$OutName = 'p71-plain-import.png',
  [string]$OutDir = $PSScriptRoot
)
$ErrorActionPreference = 'Stop'
$Exe = (Resolve-Path -LiteralPath $Exe).Path
$cap = Join-Path $PSScriptRoot '..\tools\capture-client.ps1'
$p = Start-Process -FilePath $Exe -ArgumentList ('"' + $Sample + '"') -PassThru
try {
  Start-Sleep -Milliseconds 3000
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir $OutName) -ClientW 2498 -ClientH 1521 | Out-Null
} finally {
  if (-not $p.HasExited) { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
}
Write-Host "captured $OutName"