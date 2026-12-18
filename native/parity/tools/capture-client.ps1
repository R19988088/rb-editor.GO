param(
  [Parameter(Mandatory=$true)][int]$ProcId,
  [Parameter(Mandatory=$true)][string]$Out,
  [Parameter(Mandatory=$true)][int]$ClientW,
  [Parameter(Mandatory=$true)][int]$ClientH
)
Add-Type -AssemblyName System.Drawing.Common
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class RbCapClient {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [StructLayout(LayoutKind.Sequential)] public struct POINT { public int X, Y; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool GetClientRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool ClientToScreen(IntPtr h, ref POINT p);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint flags);
  [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int hh, bool repaint);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr h);
  public static string Info(IntPtr h) {
    RECT w, c; GetWindowRect(h, out w); GetClientRect(h, out c);
    return string.Format("win={0}x{1}@({2},{3}) client={4}x{5} dpi={6}", w.R-w.L, w.B-w.T, w.L, w.T, c.R-c.L, c.B-c.T, GetDpiForWindow(h));
  }
}
"@
[RbCapClient]::SetProcessDPIAware() | Out-Null
$p = Get-Process -Id $ProcId -ErrorAction Stop
$h = $p.MainWindowHandle
$wr = New-Object RbCapClient+RECT
$cr = New-Object RbCapClient+RECT
[RbCapClient]::GetWindowRect($h, [ref]$wr) | Out-Null
[RbCapClient]::GetClientRect($h, [ref]$cr) | Out-Null
$chromeW = ($wr.R - $wr.L) - ($cr.R - $cr.L)
$chromeH = ($wr.B - $wr.T) - ($cr.B - $cr.T)
[RbCapClient]::MoveWindow($h, 0, 0, $ClientW + $chromeW, $ClientH + $chromeH, $true) | Out-Null
Start-Sleep -Milliseconds 800
Write-Output ([RbCapClient]::Info($h))
[RbCapClient]::GetWindowRect($h, [ref]$wr) | Out-Null
[RbCapClient]::GetClientRect($h, [ref]$cr) | Out-Null
$w = $wr.R - $wr.L; $hh = $wr.B - $wr.T
$bmp = New-Object System.Drawing.Bitmap($w, $hh, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
$g = [System.Drawing.Graphics]::FromImage($bmp)
$hdc = $g.GetHdc()
$ok = [RbCapClient]::PrintWindow($h, $hdc, 2)
$g.ReleaseHdc($hdc)
$g.Dispose()
$pt = New-Object RbCapClient+POINT
[RbCapClient]::ClientToScreen($h, [ref]$pt) | Out-Null
$ox = $pt.X - $wr.L; $oy = $pt.Y - $wr.T
$cw = $cr.R - $cr.L; $ch = $cr.B - $cr.T
Write-Output ("window {0}x{1}, client {2}x{3} at offset {4},{5}, printwindow={6}" -f $w,$hh,$cw,$ch,$ox,$oy,$ok)
$rect = New-Object System.Drawing.Rectangle($ox, $oy, $cw, $ch)
$crop = $bmp.Clone($rect, $bmp.PixelFormat)
$crop.Save($Out, [System.Drawing.Imaging.ImageFormat]::Png)
$crop.Dispose(); $bmp.Dispose()
Write-Output ("saved " + $Out)