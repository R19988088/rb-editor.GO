#requires -Version 5.1
# P5 真实窗口交互复现：启动 RBEditor-P5.exe，经 PostMessage 注入窗口消息：
#   1) 音符工具单击 1P 主轨 0 @800ms  2) 按住拖出 1P 主轨 1 长按 1000→1400ms
#   3) 切“选择”工具并点选普通音符   4) Ctrl+Z 撤销  5) Ctrl+Y 重做
# 每步用 capture-client.ps1（PrintWindow）抓客户区截图，作为 P5 验收证据。
param(
  [string]$Exe = (Join-Path $PSScriptRoot '..\..\build\RBEditor-P5.exe'),
  [string]$OutDir = $PSScriptRoot
)
$ErrorActionPreference = 'Stop'
Add-Type @'
using System;
using System.Runtime.InteropServices;
public class RbP5Win {
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint msg, UIntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern void keybd_event(byte vk, byte scan, uint flags, UIntPtr extra);
  public static IntPtr LP(int x, int y) { return (IntPtr)((y << 16) | (x & 0xffff)); }
  public static void Move(IntPtr h, int x, int y) { PostMessage(h, 0x0200, UIntPtr.Zero, LP(x,y)); }
  public static void Down(IntPtr h, int x, int y) { PostMessage(h, 0x0201, (UIntPtr)1, LP(x,y)); }
  public static void Up(IntPtr h, int x, int y) { PostMessage(h, 0x0202, UIntPtr.Zero, LP(x,y)); }
  public static void Click(IntPtr h, int x, int y) {
    Move(h, x, y); System.Threading.Thread.Sleep(60);
    Down(h, x, y); System.Threading.Thread.Sleep(60);
    Up(h, x, y); System.Threading.Thread.Sleep(160);
  }
  public static void CtrlKey(IntPtr h, byte vk) {
    keybd_event(0x11, 0, 0, UIntPtr.Zero); System.Threading.Thread.Sleep(30);
    PostMessage(h, 0x0100, (UIntPtr)vk, IntPtr.Zero); System.Threading.Thread.Sleep(60);
    keybd_event(0x11, 0, 2, UIntPtr.Zero);
  }
}
'@
$Exe = (Resolve-Path -LiteralPath $Exe).Path
$cap = Join-Path $PSScriptRoot '..\tools\capture-client.ps1'
$p = Start-Process -FilePath $Exe -PassThru
try {
  Start-Sleep -Milliseconds 1500
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'resize-pre.png') -ClientW 2498 -ClientH 1521 | Out-Null
  $h = $p.MainWindowHandle
  $s = 1.75
  function PX($x) { [int][math]::Round($x * $s) }
  function PY($y) { [int][math]::Round($y * $s) }
  # 布局（客户区 2498×1521 物理 / 175%）：fieldL=276.714，fieldT=46，hState=747，judgeRel=685
  # 1P 主轨 0 x=276.714+234=510.714，主轨 1 x=558.714；800ms y=553.667，1000ms y=509.333，1400ms y=420.667
  [RbP5Win]::Move($h, (PX 510.7143), (PY 553.667)); Start-Sleep -Milliseconds 80
  [RbP5Win]::Down($h, (PX 510.7143), (PY 553.667)); Start-Sleep -Milliseconds 80
  [RbP5Win]::Up($h, (PX 510.7143), (PY 553.667)); Start-Sleep -Milliseconds 250
  [RbP5Win]::Move($h, (PX 558.7143), (PY 509.333)); Start-Sleep -Milliseconds 70
  [RbP5Win]::Down($h, (PX 558.7143), (PY 509.333)); Start-Sleep -Milliseconds 70
  [RbP5Win]::Move($h, (PX 558.7143), (PY 480.0)); Start-Sleep -Milliseconds 60
  [RbP5Win]::Move($h, (PX 558.7143), (PY 450.0)); Start-Sleep -Milliseconds 60
  [RbP5Win]::Move($h, (PX 558.7143), (PY 420.667)); Start-Sleep -Milliseconds 60
  [RbP5Win]::Up($h, (PX 558.7143), (PY 420.667)); Start-Sleep -Milliseconds 300
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'p5-nat-02-note-long.png') -ClientW 2498 -ClientH 1521 | Out-Null
  # 选择工具按钮中心 CSS(74.679, 208.929)
  [RbP5Win]::Click($h, (PX 74.679), (PY 208.929)); Start-Sleep -Milliseconds 250
  [RbP5Win]::Click($h, (PX 510.7143), (PY 553.667)); Start-Sleep -Milliseconds 250
  [RbP5Win]::Move($h, (PX 900.0), (PY 300.0)); Start-Sleep -Milliseconds 300
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'p5-nat-03-selected.png') -ClientW 2498 -ClientH 1521 | Out-Null
  [RbP5Win]::CtrlKey($h, 0x5A); Start-Sleep -Milliseconds 350
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'p5-nat-04-undo.png') -ClientW 2498 -ClientH 1521 | Out-Null
  [RbP5Win]::CtrlKey($h, 0x59); Start-Sleep -Milliseconds 350
  & $cap -ProcId $p.Id -Out (Join-Path $OutDir 'p5-nat-05-redo.png') -ClientW 2498 -ClientH 1521 | Out-Null
} finally {
  if (-not $p.HasExited) { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
  Remove-Item -Force (Join-Path $OutDir 'resize-pre.png') -ErrorAction SilentlyContinue
}
Write-Host 'P5 native sequence captured.'