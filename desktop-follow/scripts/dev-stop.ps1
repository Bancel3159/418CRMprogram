<#
.SYNOPSIS
  Stop the dev processes for desktop-follow (Vite on 5275 + crm-desktop-follow.exe).
#>
$ErrorActionPreference = 'SilentlyContinue'

Write-Host "=== Stopping desktop-follow ===" -ForegroundColor Cyan

Get-Process -Name 'crm-desktop-follow' -ErrorAction SilentlyContinue | ForEach-Object {
  Write-Host "  - Killing crm-desktop-follow (PID $($_.Id))"
  Stop-Process -Id $_.Id -Force
}

# Kill anything listening on 5275 (Vite)
# ⚠️ 端口 2026-10-13 从 5175 迁到 5275,这里当时漏改了 —— dev-stop 杀不掉 Vite
$conns = Get-NetTCPConnection -LocalPort 5275 -State Listen -ErrorAction SilentlyContinue
foreach ($c in $conns) {
  $p = Get-Process -Id $c.OwningProcess -ErrorAction SilentlyContinue
  if ($p) {
    Write-Host "  - Killing $($p.ProcessName) (PID $($p.Id))"
    Stop-Process -Id $p.Id -Force
  }
}

Write-Host "[OK] cleaned" -ForegroundColor Green