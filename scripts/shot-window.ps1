<#
.SYNOPSIS
  抓桌面端窗口截图,用于人工确认窗口栏渲染/遮挡问题。
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\shot-window.ps1 -App follow -Out scripts\.shots\follow.png
#>
param(
  [ValidateSet('lead', 'follow')][string]$App = 'lead',
  [string]$Out = 'E:\MyProject\418CRMprogram\scripts\.shots\window.png'
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing

if (-not ('Win32' -as [type])) {
  Add-Type @"
using System;
using System.Runtime.InteropServices;
using System.Text;
public class Win32 {
    [StructLayout(LayoutKind.Sequential)]
    public struct RECT { public int Left, Top, Right, Bottom; }
    public delegate bool EnumWindowsProc(IntPtr hWnd, IntPtr lParam);
    [DllImport("user32.dll")] public static extern bool EnumWindows(EnumWindowsProc lpEnumFunc, IntPtr lParam);
    [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint lpdwProcessId);
    [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr hWnd);
    [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr hWnd, out RECT lpRect);
    [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd);
    [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
    [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
    [DllImport("user32.dll")] public static extern bool BringWindowToTop(IntPtr hWnd);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowTextW(IntPtr hWnd, StringBuilder s, int n);
}
"@
}

$exe = if ($App -eq 'lead') {
  'E:\MyProject\418CRMprogram\desktop-lead\src-tauri\target\debug\crm-desktop-lead.exe'
} else {
  'E:\MyProject\418CRMprogram\desktop-follow\src-tauri\target\debug\crm-desktop-follow.exe'
}
$procName = if ($App -eq 'lead') { 'crm-desktop-lead' } else { 'crm-desktop-follow' }

Get-Process -Name $procName -ErrorAction SilentlyContinue | ForEach-Object { Stop-Process -Id $_.Id -Force }
Start-Sleep -Milliseconds 800
$proc = Start-Process -FilePath $exe -PassThru

$script:h = [IntPtr]::Zero
for ($i = 0; $i -lt 60; $i++) {
  Start-Sleep -Milliseconds 500
  $cb = [Win32+EnumWindowsProc] {
    param($hw, $l)
    $p = 0
    [void][Win32]::GetWindowThreadProcessId($hw, [ref]$p)
    if ($p -eq $proc.Id -and [Win32]::IsWindowVisible($hw)) {
      $sb = New-Object System.Text.StringBuilder 256
      [void][Win32]::GetWindowTextW($hw, $sb, 256)
      if ($sb.Length -gt 0) { $script:h = $hw; return $false }
    }
    return $true
  }
  [void][Win32]::EnumWindows($cb, [IntPtr]::Zero)
  if ($script:h -ne [IntPtr]::Zero) { break }
}
Start-Sleep -Seconds 4
# 必须确认目标窗口真的在前台,否则 CopyFromScreen 抓到的是遮挡它的别的窗口
$fg = [IntPtr]::Zero
for ($i = 0; $i -lt 20; $i++) {
  [void][Win32]::ShowWindow($script:h, 9)          # SW_RESTORE
  [void][Win32]::BringWindowToTop($script:h)
  [void][Win32]::SetForegroundWindow($script:h)
  Start-Sleep -Milliseconds 400
  $fg = [Win32]::GetForegroundWindow()
  if ($fg -eq $script:h) { break }
}
if ($fg -ne $script:h) {
  Write-Warning ("目标窗口没能置前(fg={0} want={1}),截图可能不准" -f $fg, $script:h)
}
Start-Sleep -Milliseconds 800

$r = New-Object Win32+RECT
[void][Win32]::GetWindowRect($script:h, [ref]$r)
$w = $r.Right - $r.Left
$h = $r.Bottom - $r.Top
$bmp = New-Object System.Drawing.Bitmap $w, $h
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($r.Left, $r.Top, 0, 0, $bmp.Size)
$dir = Split-Path -Parent $Out
if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir -Force | Out-Null }
$bmp.Save($Out, [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose(); $bmp.Dispose()
Write-Host ("saved " + $Out + "  (" + $w + "x" + $h + ")")
Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
