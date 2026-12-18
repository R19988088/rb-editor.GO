param(
  [Parameter(Mandatory=$true)][int]$ProcId,
  [string]$Click = "",      # "x,y;x,y" 逻辑(CSS)像素坐标
  [string]$Move = "",
  [string]$Chars = "",
  [int]$Key = 0,
  [string]$Out = "",
  [int]$ClientW = 2498,
  [int]$ClientH = 1521,
  [int]$WaitMs = 300
)

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class UIProbe {
  [DllImport("user32.dll")] public static extern bool SetProcessDpiAwarenessContext(IntPtr c);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h,uint m,IntPtr w,IntPtr l);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  public static void Aware(){ SetProcessDpiAwarenessContext((IntPtr)(-4)); }
  public static void Click(IntPtr h,int x,int y){
    IntPtr lp=(IntPtr)((y<<16)|(x&0xFFFF));
    PostMessage(h,0x0200,IntPtr.Zero,lp);
    PostMessage(h,0x0201,(IntPtr)1,lp);
    PostMessage(h,0x0202,IntPtr.Zero,lp);
  }
  public static void Move(IntPtr h,int x,int y){
    IntPtr lp=(IntPtr)((y<<16)|(x&0xFFFF));
    PostMessage(h,0x0200,IntPtr.Zero,lp);
  }
  public static void Char(IntPtr h,int c){ PostMessage(h,0x0102,(IntPtr)c,IntPtr.Zero); }
  public static void KeyDown(IntPtr h,int vk){ PostMessage(h,0x0100,(IntPtr)vk,IntPtr.Zero); }
  public static void KeyUp(IntPtr h,int vk){ PostMessage(h,0x0101,(IntPtr)vk,IntPtr.Zero); }
}
'@

[UIProbe]::Aware()
$p = Get-Process -Id $ProcId -ErrorAction Stop
$h = $p.MainWindowHandle
if ($h -eq 0) { throw "main window handle not found" }
[UIProbe]::SetForegroundWindow($h) | Out-Null

# 逻辑坐标 -> 物理像素（按宿主 DPI；当前机器 175%）
$scale = 1.75
if ($Click) {
  foreach ($pair in $Click.Split(';')) {
    if ($pair.Trim() -eq '') { continue }
    $xy = $pair.Split(',')
    $x = [int]([double]$xy[0] * $scale)
    $y = [int]([double]$xy[1] * $scale)
    [UIProbe]::Click($h, $x, $y)
    Start-Sleep -Milliseconds $WaitMs
  }
}
if ($Move) {
  $xy = $Move.Split(',')
  [UIProbe]::Move($h, [int]([double]$xy[0]*$scale), [int]([double]$xy[1]*$scale))
  Start-Sleep -Milliseconds $WaitMs
}
foreach ($ch in $Chars.ToCharArray()) {
  [UIProbe]::Char($h, [int]$ch)
  Start-Sleep -Milliseconds 60
}
if ($Key -ne 0) {
  [UIProbe]::KeyDown($h, $Key)
  [UIProbe]::KeyUp($h, $Key)
  Start-Sleep -Milliseconds $WaitMs
}
if ($Out) {
  & "$PSScriptRoot\capture-client.ps1" -ProcId $ProcId -Out $Out -ClientW $ClientW -ClientH $ClientH | Out-Null
  Write-Output "saved $Out"
}