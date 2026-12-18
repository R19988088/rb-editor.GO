#requires -Version 5.1
# 真实窗口复现本次三项修复的截图：
#   1) 文件菜单展开  2) 编辑菜单 + 菜单项悬停  3) 默认界面（工具栏新间距）
#   4) 切到 Basic 难度页签  5) 工具栏滚动到底（最小高度窗口）
param(
  [string]$Exe = (Join-Path $PSScriptRoot '..\..\build\RBEditor-P5.exe'),
  [string]$OutDir = $PSScriptRoot
)
$ErrorActionPreference = 'Stop'
Add-Type @'
using System;
using System.Runtime.InteropServices;
public class RbFixWin {
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint msg, UIntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
  public static IntPtr LP(int x, int y) { return (IntPtr)((y << 16) | (x & 0xffff)); }
  public static void Move(IntPtr h, int x, int y) { PostMessage(h, 0x0200, UIntPtr.Zero, LP(x,y)); }
  public static void Down(IntPtr h, int x, int y) { PostMessage(h, 0x0201, (UIntPtr)1, LP(x,y)); }
  public static void Up(IntPtr h, int x, int y) { PostMessage(h, 0x0202, UIntPtr.Zero, LP(x,y)); }
  public static void Click(IntPtr h, int x, int y) {
    Move(h, x, y); System.Threading.Thread.Sleep(70);
    Down(h, x, y); System.Threading.Thread.Sleep(70);
    Up(h, x, y); System.Threading.Thread.Sleep(220);
  }
}
'@
$Exe = (Resolve-Path -LiteralPath $Exe).Path
$cap = Join-Path $PSScriptRoot '..\tools\capture-client.ps1'
$p = Start-Process -FilePath $Exe -PassThru
try {
  Start-Sleep -Milliseconds 1500
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'fix-default.png') -ClientW 2498 -ClientH 1521 | Out-Null
  $h = $p.MainWindowHandle
  $s = 1.75
  function PX($x) { [int][math]::Round($x * $s) }
  function PY($y) { [int][math]::Round($y * $s) }
  # 文件按钮中心 (89.6, 22.5) CSS
  [RbFixWin]::Click($h, (PX 89.6), (PY 22.5)); Start-Sleep -Milliseconds 200
  # 悬停“打开工程…”项 (150, 126)
  [RbFixWin]::Move($h, (PX 150), (PY 126)); Start-Sleep -Milliseconds 200
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'fix-menu-file.png') -ClientW 2498 -ClientH 1521 | Out-Null
  # 点击外部关闭
  [RbFixWin]::Click($h, (PX 800), (PY 400)); Start-Sleep -Milliseconds 150
  # 编辑按钮中心 (158.8, 22.5)
  [RbFixWin]::Click($h, (PX 158.8), (PY 22.5)); Start-Sleep -Milliseconds 200
  # 悬停“撤销”项 (150, 126)
  [RbFixWin]::Move($h, (PX 150), (PY 126)); Start-Sleep -Milliseconds 200
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'fix-menu-edit.png') -ClientW 2498 -ClientH 1521 | Out-Null
  # 点击撤销项（空栈安全）
  [RbFixWin]::Click($h, (PX 150), (PY 126)); Start-Sleep -Milliseconds 150
  # 点击 Basic 页签中心 (1254.2, 22.7)
  [RbFixWin]::Click($h, (PX 1254.2), (PY 22.7)); Start-Sleep -Milliseconds 250
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'fix-diff-basic.png') -ClientW 2498 -ClientH 1521 | Out-Null
  # 点击 Hard 页签返回
  [RbFixWin]::Click($h, (PX 1385.3), (PY 22.7)); Start-Sleep -Milliseconds 250
  # 拉伸到较小窗口验证工具栏滚动：1000×640 CSS → 1750×1120 物理
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'fix-small-window.png') -ClientW 1750 -ClientH 1120 | Out-Null
} finally {
  if (-not $p.HasExited) { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
}
Write-Host 'Fix sequence captured.'