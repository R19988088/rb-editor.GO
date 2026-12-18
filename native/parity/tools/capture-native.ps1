param(
  [Parameter(Mandatory=$true)][int]$ProcId,
  [Parameter(Mandatory=$true)][string]$Out,
  [int]$Width = 0,
  [int]$Height = 0,
  [switch]$Maximize,
  [switch]$ScreenOnly
)
Add-Type -AssemblyName System.Drawing.Common
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class RbCap {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool GetClientRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint flags);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
  [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int hh, bool repaint);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr h);
  public static string Info(IntPtr h) {
    RECT w, c; GetWindowRect(h, out w); GetClientRect(h, out c);
    return string.Format("win={0}x{1}@({2},{3}) client={4}x{5} dpi={6}", w.R-w.L, w.B-w.T, w.L, w.T, c.R-c.L, c.B-c.T, GetDpiForWindow(h));
  }
}
"@
[RbCap]::SetProcessDPIAware() | Out-Null
$p = Get-Process -Id $ProcId -ErrorAction Stop
$h = $p.MainWindowHandle
if ($Width -gt 0 -and $Height -gt 0) {
  [RbCap]::MoveWindow($h, 200, 150, $Width, $Height, $true) | Out-Null
  Start-Sleep -Milliseconds 700
}
if ($Maximize) {
  [RbCap]::ShowWindow($h, 3) | Out-Null
  Start-Sleep -Milliseconds 700
}
Write-Output ([RbCap]::Info($h))
$r = New-Object RbCap+RECT
[RbCap]::GetWindowRect($h, [ref]$r) | Out-Null
$w = $r.R - $r.L; $hh = $r.B - $r.T
$bmp = New-Object System.Drawing.Bitmap($w, $hh, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
$g = [System.Drawing.Graphics]::FromImage($bmp)
$ok = $false
if (-not $ScreenOnly) {
  $hdc = $g.GetHdc()
  $ok = [RbCap]::PrintWindow($h, $hdc, 2)
  $g.ReleaseHdc($hdc)
}
if (-not $ok) {
  [RbCap]::SetForegroundWindow($h) | Out-Null
  Start-Sleep -Milliseconds 500
  $g.CopyFromScreen($r.L, $r.T, 0, 0, (New-Object System.Drawing.Size($w, $hh)), [System.Drawing.CopyPixelOperation]::SourceCopy)
}
$g.Dispose()
$bmp.Save($Out, [System.Drawing.Imaging.ImageFormat]::Png)
$bmp.Dispose()
Write-Output ("saved " + $Out + " " + $w + "x" + $hh + " printwindow=" + $ok)