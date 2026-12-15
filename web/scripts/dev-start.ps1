<#
.SYNOPSIS
  One-click dev starter for web admin (CRM 后台管理 web 端).
.NOTES
  - 仅起 Vite(port 5273),没有 Tauri exe
  - Vite 启动后保持常驻;关闭本脚本不影响 Vite
  - 需要 backend (:8080) 已先启动 —— Vite 的 /api、/uploads、/ws 代理都指向 :8080
  - Flow:
    1. Kill leftovers on port 5273
    2. Background-start pnpm dev (logs in .dev-logs/vite.log)
    3. Poll localhost:5273 with TCP until answer(超时 30s)
  脚本验证完就 exit 0(Vite 靠 Start-Process 脱离控制台组继续跑,不受本脚本退出影响)。
#>
$ErrorActionPreference = 'Stop'
$ProjectRoot = Split-Path -Parent $PSScriptRoot
Set-Location $ProjectRoot

$VitePort = 5273
$LogDir   = Join-Path $ProjectRoot '.dev-logs'
if (-not (Test-Path $LogDir)) { New-Item -ItemType Directory -Path $LogDir | Out-Null }

function Write-Step($msg) {
  Write-Host ("`n[" + (Get-Date -Format 'HH:mm:ss') + "] " + $msg) -ForegroundColor Cyan
}

function Test-PortOpen {
  param([int]$Port, [int]$TimeoutMs = 1500)
  $client = New-Object System.Net.Sockets.TcpClient
  try {
    $iar = $client.BeginConnect('127.0.0.1', $Port, $null, $null)
    if (-not $iar.AsyncWaitHandle.WaitOne($TimeoutMs)) { return $false }
    $client.EndConnect($iar)
    return $true
  } catch {
    return $false
  } finally {
    $client.Close()
  }
}

function Stop-Occupying($port) {
  Write-Step ("Cleaning port " + $port)
  $conns = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue
  foreach ($c in $conns) {
    $procId = $c.OwningProcess   # 不要用 $pid(PowerShell 保留变量,只读)
    try {
      $p = Get-Process -Id $procId -ErrorAction SilentlyContinue
      if ($p) {
        Write-Host ("  - killing PID " + $procId + " (" + $p.ProcessName + ")") -ForegroundColor DarkYellow
        Stop-Process -Id $procId -Force
      }
    } catch {}
  }
}

Write-Step "=== web admin one-click start ==="
Stop-Occupying $VitePort

Write-Step ("Starting Vite on http://localhost:" + $VitePort + " (hidden window)")
$ViteLog    = Join-Path $LogDir 'vite.log'
$ViteErrLog = Join-Path $LogDir 'vite.err.log'
Start-Process -FilePath "cmd.exe" -ArgumentList @('/c','pnpm','dev') `
  -RedirectStandardOutput $ViteLog `
  -RedirectStandardError $ViteErrLog `
  -WorkingDirectory $ProjectRoot `
  -WindowStyle Hidden
Write-Host ("  log: " + $ViteLog) -ForegroundColor DarkGray

Write-Step ("Waiting for " + $VitePort + " to answer ...")
$ready = $false
for ($i = 0; $i -lt 30; $i++) {
  Start-Sleep -Seconds 1
  if (Test-PortOpen -Port $VitePort) { $ready = $true; break }
}
if (-not $ready) {
  Write-Host ("Vite did not start in 30s — see " + $ViteLog) -ForegroundColor Red
  exit 1
}
Write-Host "Vite ready" -ForegroundColor Green

Write-Host ""
Write-Host "[OK] web admin started at http://localhost:$VitePort" -ForegroundColor Green
Write-Host "Default admin account: admin / admin123" -ForegroundColor DarkGray
Write-Host "Children stay alive even after this script exits." -ForegroundColor DarkGray
Write-Host "Use scripts\dev-stop.ps1 to stop Vite." -ForegroundColor DarkGray

# ⚠️ 这里原来有一段 `while ($true) { Start-Sleep 60 }` 长驻循环,与其他三端的 dev-start 风格不一致。
#    它有三个害处:
#      1. 脚本永远不退出 → 谁在同一条命令里串着调多个 dev-start,整条命令就挂死,
#         直到超时被强杀,**连带把后面启动的服务一起带走**(2026-12-15 踩过)
#      2. 超时机制会把它当"还没干完的活"反复拉起,制造僵尸进程
#      3. 跟 AGENTS.md 7.1.2 的约定直接冲突
#    统一成:验证完成就 exit 0,子进程靠 Start-Process 脱离控制台组继续跑。
exit 0