<#
.SYNOPSIS
  Stop the web admin dev process (Vite on 5273).
#>
$ErrorActionPreference = 'SilentlyContinue'

Write-Host "=== Stopping web admin ===" -ForegroundColor Cyan

# Kill anything listening on 5273 (Vite)
# ⚠️ 端口 2026-10-13 从 5173 迁到 5273(Windows 排除端口范围 5041-5240 吞了 5173-5175),
#    这里当时漏改了 —— dev-stop 杀不掉 Vite,只剩端口空在那儿。
$conns = Get-NetTCPConnection -LocalPort 5273 -State Listen -ErrorAction SilentlyContinue
foreach ($c in $conns) {
  $p = Get-Process -Id $c.OwningProcess -ErrorAction SilentlyContinue
  if ($p) {
    Write-Host "  - Killing $($p.ProcessName) (PID $($p.Id))"
    Stop-Process -Id $p.Id -Force
  }
}

Write-Host "[OK] cleaned" -ForegroundColor Green