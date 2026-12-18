#requires -Version 5.1
# P7 真实窗口验收截图：
#   1) 启动时打开真实 .rb 谱包（命令行 / 文件关联入口）→ p7-import.png
#   2) 在画布加一颗音符触发未保存状态 → p7-dirty.png（顶栏曲名旁出现橙色圆点）
# 只使用 PostMessage，不抢焦点、不播放音频。
param(
  [string]$Exe = (Join-Path $PSScriptRoot '..\..\build\RBEditor-P7.exe'),
  [string]$Sample = 'E:\下载\动感弹珠 rb 谱面\RBHOT AC VOLZZA PACK\∞=Inftrumental=.rb',
  [string]$OutDir = $PSScriptRoot
)
$ErrorActionPreference = 'Stop'
Add-Type @'
using System;
using System.Runtime.InteropServices;
public class RbP7Win {
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint msg, UIntPtr w, IntPtr l);
  public static IntPtr LP(int x, int y) { return (IntPtr)((y << 16) | (x & 0xffff)); }
  public static void Move(IntPtr h, int x, int y) { PostMessage(h, 0x0200, UIntPtr.Zero, LP(x, y)); }
  public static void Down(IntPtr h, int x, int y) { PostMessage(h, 0x0201, (UIntPtr)1, LP(x, y)); }
  public static void Up(IntPtr h, int x, int y) { PostMessage(h, 0x0202, UIntPtr.Zero, LP(x, y)); }
  public static void Click(IntPtr h, int x, int y) {
    Move(h, x, y); System.Threading.Thread.Sleep(60);
    Down(h, x, y); System.Threading.Thread.Sleep(60);
    Up(h, x, y); System.Threading.Thread.Sleep(220);
  }
}
'@
$Exe = (Resolve-Path -LiteralPath $Exe).Path
$cap = Join-Path $PSScriptRoot '..\tools\capture-client.ps1'
$p = Start-Process -FilePath $Exe -ArgumentList ('"' + $Sample + '"') -PassThru
try {
  Start-Sleep -Milliseconds 2800
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'p7-import.png') -ClientW 2498 -ClientH 1521 | Out-Null
  $h = $p.MainWindowHandle
  # 175% DPI：1 逻辑像素 = 1.75 物理像素。在红侧 4 号轨道（距判定线约 120 CSS px 处）点击加一颗音符。
  $s = 1.75
  [RbP7Win]::Click($h, [int][math]::Round(510.7 * $s), [int][math]::Round(610.6 * $s))
  Start-Sleep -Milliseconds 250
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'p7-dirty.png') -ClientW 2498 -ClientH 1521 | Out-Null
} finally {
  if (-not $p.HasExited) { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
}
Write-Host 'P7 sequence captured.'