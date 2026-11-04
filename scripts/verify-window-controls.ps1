<#
.SYNOPSIS
  桌面端窗口功能(拖动 / 最小化 / 最大化 / 关闭)端到端验证。
.DESCRIPTION
  这两端都用了 `decorations:false + transparent:true` 的自定义圆角窗口栏,
  窗口功能完全依赖前端 IPC 调 Tauri 的 window 命令 —— 一旦 capability 没开
  对应的 `core:window:allow-*` 权限,按钮就会静默失效。

  本脚本做真实交互验证(不是看代码):
    1. 启动 Tauri exe,等主窗口出现
    2. follow 端先自动登录(拿到 MainLayout,窗口控件才挂载)
    3. 用 UI Automation 找按钮 / 用 SendInput 模拟拖动
    4. 断言窗口原生状态:IsIconic / IsZoomed / IsWindowVisible / 窗口矩形位移
.PARAMETER App
  lead | follow
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\verify-window-controls.ps1 -App lead
#>
param(
  [ValidateSet('lead', 'follow')]
  [string]$App = 'lead',
  [string]$Username = 'p14_ningchuan',
  [string]$Password = 'test123'
)

$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot

Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes

if (-not ('Win32' -as [type])) {
  Add-Type @"
using System;
using System.Runtime.InteropServices;
using System.Text;

public class Win32 {
    [StructLayout(LayoutKind.Sequential)]
    public struct RECT { public int Left, Top, Right, Bottom; }

    public delegate bool EnumWindowsProc(IntPtr hWnd, IntPtr lParam);

    [DllImport("user32.dll")]
    public static extern bool EnumWindows(EnumWindowsProc lpEnumFunc, IntPtr lParam);
    [DllImport("user32.dll")]
    public static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint lpdwProcessId);
    [DllImport("user32.dll")]
    public static extern bool IsWindowVisible(IntPtr hWnd);
    [DllImport("user32.dll")]
    public static extern bool GetWindowRect(IntPtr hWnd, out RECT lpRect);
    [DllImport("user32.dll")]
    public static extern bool IsIconic(IntPtr hWnd);
    [DllImport("user32.dll")]
    public static extern bool IsZoomed(IntPtr hWnd);
    [DllImport("user32.dll")]
    public static extern bool SetForegroundWindow(IntPtr hWnd);
    [DllImport("user32.dll")]
    public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
    [DllImport("user32.dll")]
    public static extern bool SetCursorPos(int X, int Y);
    [DllImport("user32.dll")]
    public static extern void mouse_event(uint dwFlags, int dx, int dy, uint dwData, IntPtr dwExtraInfo);
    [DllImport("user32.dll")]
    public static extern void keybd_event(byte bVk, byte bScan, uint dwFlags, IntPtr dwExtraInfo);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    public static extern int GetWindowTextW(IntPtr hWnd, StringBuilder lpString, int nMaxCount);
    [DllImport("user32.dll")]
    public static extern bool SetWindowPos(IntPtr hWnd, IntPtr hWndInsertAfter, int X, int Y, int cx, int cy, uint uFlags);

    public const uint MOUSEEVENTF_LEFTDOWN = 0x02;
    public const uint MOUSEEVENTF_LEFTUP = 0x04;
    public const uint MOUSEEVENTF_ABSOLUTE = 0x8000;
    public const uint MOUSEEVENTF_MOVE = 0x0001;
    public const int SW_RESTORE = 9;
}
"@
}

$script:Failures = @()

function Write-Head($msg) { Write-Host "`n=== $msg ===" -ForegroundColor Cyan }
function Write-Ok($msg)   { Write-Host "  [PASS] $msg" -ForegroundColor Green }
function Write-Bad($msg)  { Write-Host "  [FAIL] $msg" -ForegroundColor Red; $script:Failures += $msg }
function Write-Info($msg) { Write-Host "  [info] $msg" -ForegroundColor DarkGray }

function Get-AppConfig {
  if ($App -eq 'lead') {
    return @{
      Exe      = Join-Path $RepoRoot 'desktop-lead\src-tauri\target\debug\crm-desktop-lead.exe'
      ProcName = 'crm-desktop-lead'
      Title    = '418前端'
    }
  }
  return @{
    Exe      = Join-Path $RepoRoot 'desktop-follow\src-tauri\target\debug\crm-desktop-follow.exe'
    ProcName = 'crm-desktop-follow'
    Title    = 'CRM 维护客户端'
  }
}

function Get-MainWindow([int]$procId) {
  $found = [IntPtr]::Zero
  $cb = [Win32+EnumWindowsProc] {
    param($hWnd, $lParam)
    $pid2 = 0
    [void][Win32]::GetWindowThreadProcessId($hWnd, [ref]$pid2)
    if ($pid2 -eq $procId -and [Win32]::IsWindowVisible($hWnd)) {
      $sb = New-Object System.Text.StringBuilder 256
      [void][Win32]::GetWindowTextW($hWnd, $sb, 256)
      # Tauri 主窗口有标题;顺带排除 tooltip / 辅助小窗
      if ($sb.Length -gt 0) { $script:FoundHwnd = $hWnd; return $false }
    }
    return $true
  }
  $script:FoundHwnd = [IntPtr]::Zero
  [void][Win32]::EnumWindows($cb, [IntPtr]::Zero)
  return $script:FoundHwnd
}

function Get-Rect([IntPtr]$hwnd) {
  $r = New-Object Win32+RECT
  [void][Win32]::GetWindowRect($hwnd, [ref]$r)
  return [pscustomobject]@{ Left = $r.Left; Top = $r.Top; Right = $r.Right; Bottom = $r.Bottom }
}

function Get-UiaRoot([IntPtr]$hwnd) {
  return [System.Windows.Automation.AutomationElement]::FromHandle($hwnd)
}

function Find-ByName([IntPtr]$hwnd, [string]$name) {
  $root = Get-UiaRoot $hwnd
  $cond = New-Object System.Windows.Automation.PropertyCondition(
    [System.Windows.Automation.AutomationElement]::NameProperty, $name)
  return $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants, $cond)
}

function Find-AllByType([IntPtr]$hwnd, [string]$controlType) {
  $root = Get-UiaRoot $hwnd
  $cond = New-Object System.Windows.Automation.PropertyCondition(
    [System.Windows.Automation.AutomationElement]::ControlTypeProperty,
    [System.Windows.Automation.ControlType]::$controlType)
  return $root.FindAll([System.Windows.Automation.TreeScope]::Descendants, $cond)
}

function Invoke-UiaElement($el) {
  if ($null -eq $el) { return $false }
  try {
    $pattern = $el.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern)
    $pattern.Invoke()
    return $true
  } catch {
    # 没有 InvokePattern 就退回坐标点击
    try {
      $r = $el.Current.BoundingRectangle
      Click-Point ([int]($r.X + $r.Width / 2)) ([int]($r.Y + $r.Height / 2))
      return $true
    } catch { return $false }
  }
}

function Click-Point([int]$x, [int]$y) {
  [void][Win32]::SetCursorPos($x, $y)
  Start-Sleep -Milliseconds 120
  [Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTDOWN, 0, 0, 0, [IntPtr]::Zero)
  Start-Sleep -Milliseconds 60
  [Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTUP, 0, 0, 0, [IntPtr]::Zero)
}

function Click-Button([IntPtr]$hwnd, [string[]]$names, [int]$fallbackX, [int]$fallbackY) {
  foreach ($n in $names) {
    $el = Find-ByName $hwnd $n
    if ($null -ne $el) {
      if (Invoke-UiaElement $el) { Write-Info "clicked '$n' via UIA"; return $true }
    }
  }
  Write-Info "UIA name not found, fallback to coordinates ($fallbackX,$fallbackY)"
  Click-Point $fallbackX $fallbackY
  return $true
}

function Wait-Until([scriptblock]$cond, [int]$timeoutMs = 8000) {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  while ($sw.ElapsedMilliseconds -lt $timeoutMs) {
    if (& $cond) { return $true }
    Start-Sleep -Milliseconds 150
  }
  return $false
}

# 登录按钮(登录页判定用)
function Find-LoginButton([IntPtr]$hwnd) {
  try {
    $btns = Find-AllByType $hwnd 'Button'
    foreach ($b in $btns) {
      if ($b.Current.Name -match '登\s*录') { return $b }
    }
  } catch {}
  return $null
}

# ---------------------------------------------------------------- 启动
$cfg = Get-AppConfig
Write-Head "desktop-$App 窗口功能验证"

if (-not (Test-Path -LiteralPath $cfg.Exe)) {
  Write-Bad "缺少 exe: $($cfg.Exe)(先 cargo build)"
  exit 1
}

Get-Process -Name $cfg.ProcName -ErrorAction SilentlyContinue | ForEach-Object {
  Stop-Process -Id $_.Id -Force
}
Start-Sleep -Milliseconds 800

$proc = Start-Process -FilePath $cfg.Exe -WorkingDirectory (Split-Path -Parent $cfg.Exe) -PassThru
Write-Info "started pid $($proc.Id)"

$hwnd = [IntPtr]::Zero
if (-not (Wait-Until { $script:hwnd = Get-MainWindow $proc.Id; $script:hwnd -ne [IntPtr]::Zero } 20000)) {
  Write-Bad '主窗口 20s 内没出现'
  exit 1
}
$hwnd = $script:hwnd
Write-Ok "主窗口已出现 (hwnd=$hwnd)"
Start-Sleep -Seconds 2

# 等 WebView2 的无障碍树就绪(窗口出现 ≠ DOM 可查,过早查会得到空树)
$uiReady = Wait-Until { $null -ne (Find-ByName $hwnd '最小化') } 20000
if (-not $uiReady) {
  Write-Bad 'webview 控件 20s 内没出现(无障碍树始终为空)'
  exit 1
}
Write-Ok 'webview 控件已可访问'
[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 500

# ---------------------------------------------------------------- 登录(follow 端窗口控件挂在 MainLayout 上,必须先登录)
if ($App -eq 'follow') {
  Write-Head 'follow 端界面状态'
  $loginBtn = Find-LoginButton $hwnd
  $onLoginPage = $null -ne $loginBtn
  if ($onLoginPage) {
    Write-Ok '当前在登录页'
    # 登录页也必须能最小化,否则登录页是死窗口(拖不了/关不掉)
    Write-Head '登录页窗口控件'
    [void][Win32]::SetForegroundWindow($hwnd)
    Start-Sleep -Milliseconds 300
    [void](Click-Button $hwnd @('最小化') 0 0)
    Start-Sleep -Milliseconds 900
    if ([Win32]::IsIconic($hwnd)) {
      Write-Ok '登录页最小化按钮生效'
      [void][Win32]::ShowWindow($hwnd, [Win32]::SW_RESTORE)
      Start-Sleep -Milliseconds 800
    } else {
      Write-Bad '登录页没有可用的最小化按钮'
    }

    $edits = Find-AllByType $hwnd 'Edit'
    if ($edits.Count -lt 2) {
      Write-Bad "登录输入框没找到(找到 $($edits.Count) 个 Edit)"
    } else {
      $edits.Item(0).GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($Username)
      $edits.Item(1).GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($Password)
      Start-Sleep -Milliseconds 300
      $loginBtn = $null
      foreach ($n in @('登 录', '登 录', '登录')) {
        $loginBtn = Find-ByName $hwnd $n
        if ($null -ne $loginBtn) { break }
      }
      if ($null -eq $loginBtn) {
        $btns = Find-AllByType $hwnd 'Button'
        foreach ($b in $btns) { if ($b.Current.Name -match '登\s*录') { $loginBtn = $b; break } }
      }
      if ($null -eq $loginBtn) {
        Write-Bad '登录按钮没找到'
      } else {
        [void](Invoke-UiaElement $loginBtn)
        $loggedIn = Wait-Until {
          $h = Get-MainWindow $proc.Id
          if ($h -eq [IntPtr]::Zero) { return $false }
          $null -ne (Find-ByName $h '今日待办')
        } 12000
        if ($loggedIn) { Write-Ok '登录成功,已进主界面' } else { Write-Bad '登录后没出现主界面元素(今日待办)' }
        $hwnd = Get-MainWindow $proc.Id
        [void][Win32]::SetForegroundWindow($hwnd)
        Start-Sleep -Milliseconds 500
      }
    }
  } else {
    Write-Ok '本地已有登录态(WebView2 localStorage 里存着 token),直接在主界面'
  }
}

$rect = Get-Rect $hwnd
Write-Info ("窗口 rect: {0},{1} - {2},{3}" -f $rect.Left, $rect.Top, $rect.Right, $rect.Bottom)

if ($App -eq 'lead') {
  $btnW = 36; $btnH = 28; $right = $rect.Right; $top = $rect.Top
  $minX = $right - 3 * $btnW + 18; $maxX = $right - 2 * $btnW + 18; $closeX = $right - $btnW + 18
  $btnY = $top + 14
  # 抓点要避开卡片最上沿:那 5~6px 是 resize 热区(.resize-top,z-index 最高),
  # 落在上面会走 startResizeDragging 而不是拖动
  $dragX = [int](($rect.Left + $rect.Right) / 2); $dragY = $top + 25
} else {
  $btnW = 34; $btnH = 32; $right = $rect.Right; $top = $rect.Top
  $minX = $right - 3 * $btnW + 17; $maxX = $right - 2 * $btnW + 17; $closeX = $right - $btnW + 17
  $btnY = $top + 16
  # 主界面拖 header 标题,登录页拖顶部那条
  $inMain = $null -ne (Find-ByName $hwnd '今日待办')
  if ($inMain) { $dragX = $rect.Left + 240; $dragY = $top + 28 }
  else        { $dragX = [int](($rect.Left + $rect.Right) / 2); $dragY = $top + 25 }
  Write-Info ("当前界面: " + $(if ($inMain) { '主界面(header 标题区)' } else { '登录页(顶部拖拽条)' }))
}

# ---------------------------------------------------------------- 最小化
Write-Head '最小化'
[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 300
[void](Click-Button $hwnd @('最小化') $minX $btnY)
Start-Sleep -Milliseconds 900
if ([Win32]::IsIconic($hwnd)) { Write-Ok '窗口已进入最小化状态' } else { Write-Bad '点最小化后窗口没有最小化' }
[void][Win32]::ShowWindow($hwnd, [Win32]::SW_RESTORE)
Start-Sleep -Milliseconds 900

# ---------------------------------------------------------------- 最大化 / 还原
Write-Head '最大化 / 还原'
[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 300
[void](Click-Button $hwnd @('最大化 / 还原', '最大化/还原') $maxX $btnY)
Start-Sleep -Milliseconds 900
if ([Win32]::IsZoomed($hwnd)) { Write-Ok '窗口已进入最大化状态' } else { Write-Bad '点最大化后窗口没有最大化' }

[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 300
[void](Click-Button $hwnd @('最大化 / 还原', '最大化/还原') $maxX $btnY)
Start-Sleep -Milliseconds 900
if (-not [Win32]::IsZoomed($hwnd)) { Write-Ok '再次点击已还原窗口' } else { Write-Bad '再次点击没有还原窗口' }

# ---------------------------------------------------------------- 拖动
Write-Head '拖动窗口'
# 先真实点一下拖拽区,让窗口/webview 拿到焦点(start_dragging 的前提);
# 用 ALT 技巧让 SetForegroundWindow 在非前台进程里也能生效
[void][Win32]::keybd_event(0x12, 0, 0, [IntPtr]::Zero)
[void][Win32]::keybd_event(0x12, 0, 0x0002, [IntPtr]::Zero)
[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 300
[void][Win32]::SetCursorPos($dragX, $dragY)
Start-Sleep -Milliseconds 250
[Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTDOWN, 0, 0, 0, [IntPtr]::Zero)
Start-Sleep -Milliseconds 80
[Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTUP, 0, 0, 0, [IntPtr]::Zero)
Start-Sleep -Milliseconds 600

$rect = Get-Rect $hwnd
Write-Info ("拖动前 rect: {0},{1} - {2},{3}" -f $rect.Left, $rect.Top, $rect.Right, $rect.Bottom)
[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 400
[void][Win32]::SetCursorPos($dragX, $dragY)
Start-Sleep -Milliseconds 200
[Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTDOWN, 0, 0, 0, [IntPtr]::Zero)
Start-Sleep -Milliseconds 250
$steps = 8
for ($i = 1; $i -le $steps; $i++) {
  [void][Win32]::SetCursorPos([int]($dragX + 140 * $i / $steps), [int]($dragY + 70 * $i / $steps))
  Start-Sleep -Milliseconds 60
}
Start-Sleep -Milliseconds 200
[Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTUP, 0, 0, 0, [IntPtr]::Zero)
Start-Sleep -Milliseconds 800
$rect2 = Get-Rect $hwnd
Write-Info ("拖动后 rect: {0},{1} - {2},{3}" -f $rect2.Left, $rect2.Top, $rect2.Right, $rect2.Bottom)
$dLeft = $rect2.Left - $rect.Left
$dTop = $rect2.Top - $rect.Top
$dW = ($rect2.Right - $rect2.Left) - ($rect.Right - $rect.Left)
$dH = ($rect2.Bottom - $rect2.Top) - ($rect.Bottom - $rect.Top)
# 必须是"纯移动":位置变了、尺寸不变。
# 如果尺寸跟着变,说明触发的是 OS 边缘 resize(命中区)而不是 Tauri 拖拽 —— 那同样是坏的。
if ($dLeft -ne 0 -or $dTop -ne 0) {
  if ($dW -eq 0 -and $dH -eq 0) {
    Write-Ok ("窗口被移动了 dx={0} dy={1}(尺寸不变,是真正的拖拽)" -f $dLeft, $dTop)
  } else {
    Write-Bad ("拖动后尺寸也变了 dW={0} dH={1} —— 是 OS 边缘缩放而不是拖拽,窗口拖拽仍不可用" -f $dW, $dH)
  }
} else {
  Write-Bad '拖动后窗口位置没变(拖拽区没生效)'
}

# ---------------------------------------------------------------- 调整大小
Write-Head '调整大小(右边缘热区)'
# CSS 热区 .resize-right 贴在卡片右缘(卡片比窗口窄 14px,热区宽 6px):
#   区间 = [Right-20, Right-14],抓 Right-17
# 先把窗口挪到 (40,60),保证右边缘在屏幕内、鼠标够得到
[void][Win32]::SetWindowPos($hwnd, [IntPtr]::Zero, 40, 60, 0, 0, 0x0001 -bor 0x0004)
Start-Sleep -Milliseconds 600
$rectR = Get-Rect $hwnd
Write-Info ("缩放前 rect: {0},{1} - {2},{3}" -f $rectR.Left, $rectR.Top, $rectR.Right, $rectR.Bottom)
$rx = $rectR.Right - 17
$ry = [int](($rectR.Top + $rectR.Bottom) / 2)
[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 300
[void][Win32]::SetCursorPos($rx, $ry)
Start-Sleep -Milliseconds 250
[Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTDOWN, 0, 0, 0, [IntPtr]::Zero)
Start-Sleep -Milliseconds 250
for ($i = 1; $i -le 8; $i++) {
  [void][Win32]::SetCursorPos([int]($rx + 80 * $i / 8), $ry)
  Start-Sleep -Milliseconds 60
}
[Win32]::mouse_event([Win32]::MOUSEEVENTF_LEFTUP, 0, 0, 0, [IntPtr]::Zero)
Start-Sleep -Milliseconds 800
$rectR2 = Get-Rect $hwnd
Write-Info ("缩放后 rect: {0},{1} - {2},{3}" -f $rectR2.Left, $rectR2.Top, $rectR2.Right, $rectR2.Bottom)
$dW2 = ($rectR2.Right - $rectR2.Left) - ($rectR.Right - $rectR.Left)
$dL2 = $rectR2.Left - $rectR.Left
if ($dW2 -ge 40 -and $dL2 -eq 0) {
  Write-Ok ("右边缘可缩放 dW=+{0}(左边界不动)" -f $dW2)
} else {
  Write-Bad ("右边缘缩放没生效 dW={0} dLeft={1}" -f $dW2, $dL2)
}

# ---------------------------------------------------------------- 关闭
Write-Head '关闭'
[void][Win32]::SetForegroundWindow($hwnd)
Start-Sleep -Milliseconds 300
[void](Click-Button $hwnd @('关闭 (Ctrl+` 唤回)', '关闭') $closeX $btnY)
Start-Sleep -Seconds 2
$stillRunning = $null -ne (Get-Process -Id $proc.Id -ErrorAction SilentlyContinue)
if ($App -eq 'lead') {
  # lead 端设计成"关闭即隐藏",进程要留着(全局快捷键唤回)
  if ($stillRunning -and -not [Win32]::IsWindowVisible($hwnd)) {
    Write-Ok '关闭按钮生效:窗口已隐藏,进程仍在(符合"隐藏不退出"设计)'
  } else {
    Write-Bad ("关闭按钮未按预期隐藏窗口(进程存活={0}, 可见={1})" -f $stillRunning, [Win32]::IsWindowVisible($hwnd))
  }
} else {
  if (-not $stillRunning) { Write-Ok '关闭按钮生效:应用已退出' } else { Write-Bad '关闭按钮没有退出应用' }
}

# 收尾
Get-Process -Name $cfg.ProcName -ErrorAction SilentlyContinue | ForEach-Object { Stop-Process -Id $_.Id -Force }

Write-Head '结果'
if ($script:Failures.Count -eq 0) {
  Write-Host '  全部通过' -ForegroundColor Green
  exit 0
} else {
  Write-Host ("  {0} 项失败:" -f $script:Failures.Count) -ForegroundColor Red
  $script:Failures | ForEach-Object { Write-Host "   - $_" -ForegroundColor Red }
  exit 1
}
