<#
.SYNOPSIS
  数据库备份脚本(pg_dump)+ 保留策略 + 恢复。
.DESCRIPTION
  PG 跑在 Docker 里(crm-postgres),所以备份走「容器内 pg_dump → docker cp 拷回本机」:
  ⚠️ 不要用 PowerShell 管道把 pg_dump 的二进制输出重定向到文件
     (PS 5.1 的 > 与管道按文本处理,会把二进制写坏)。

  备份格式用 pg_dump 的自定义格式(-Fc),单文件、已压缩,恢复用 pg_restore。

.EXAMPLE
  # 备份(默认输出到 backend\backups\crm_yyyyMMdd_HHmmss.dump,保留 14 天 / 30 份)
  .\scripts\backup-db.ps1

.EXAMPLE
  # 恢复(会清空同名对象,先确认备份文件对)
  .\scripts\backup-db.ps1 -Restore -RestoreFile .\backups\crm_20261214_120000.dump
#>
param(
  [string]$Container = 'crm-postgres',
  [string]$PgUser = 'crm',
  [string]$DbName = 'crm_db',
  [string]$OutDir = '',
  [int]$KeepDays = 14,
  [int]$KeepCount = 30,
  [switch]$Restore,
  [string]$RestoreFile = ''
)

$ErrorActionPreference = 'Stop'
$ProjectRoot = Split-Path -Parent $PSScriptRoot
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

if (-not $OutDir) { $OutDir = Join-Path $ProjectRoot 'backups' }

function Write-Step($msg) {
  Write-Host ("[" + (Get-Date -Format 'HH:mm:ss') + "] " + $msg) -ForegroundColor Cyan
}
function Write-Ok($msg) {
  Write-Host ("  [OK] " + $msg) -ForegroundColor Green
}
function Write-Warn($msg) {
  Write-Host ("  [WARN] " + $msg) -ForegroundColor Yellow
}

# ---------- 容器在不在 ----------
$running = (& docker ps --filter "name=$Container" --format '{{.Names}}' 2>$null | Out-String).Trim()
if (-not $running) {
  Write-Host "[ERROR] 容器 $Container 没在跑 —— 先 docker-compose up -d" -ForegroundColor Red
  exit 1
}

# ---------- 恢复 ----------
if ($Restore) {
  if (-not $RestoreFile -or -not (Test-Path $RestoreFile)) {
    Write-Host "[ERROR] -Restore 要配 -RestoreFile(本地备份文件路径)" -ForegroundColor Red
    exit 1
  }
  $abs = (Resolve-Path $RestoreFile).Path
  Write-Step "恢复 $abs → 容器 $Container 的 $DbName"
  Write-Warn "恢复会先删掉同名对象(--clean --if-exists),确认库里现在的数据不要了再继续"

  $tmp = '/tmp/crm_restore.dump'
  & docker cp $abs "$Container`:$tmp"
  if ($LASTEXITCODE -ne 0) { Write-Host "[ERROR] 备份文件拷进容器失败" -ForegroundColor Red; exit 1 }

  & docker exec $Container pg_restore -U $PgUser -d $DbName --clean --if-exists $tmp
  if ($LASTEXITCODE -ne 0) {
    Write-Warn "pg_restore 返回非 0(部分对象可能本来就不存在,看上面的输出)"
  }
  & docker exec $Container rm -f $tmp | Out-Null
  Write-Ok "恢复完成"
  exit 0
}

# ---------- 备份 ----------
if (-not (Test-Path $OutDir)) { New-Item -ItemType Directory -Path $OutDir | Out-Null }
$OutDir = (Resolve-Path $OutDir).Path

$stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$fileName = "crm_$stamp.dump"
$outFile = Join-Path $OutDir $fileName
$tmpInContainer = "/tmp/$fileName"

Write-Step "备份 $DbName → $outFile"

& docker exec $Container pg_dump -U $PgUser -d $DbName -Fc -f $tmpInContainer
if ($LASTEXITCODE -ne 0) {
  Write-Host "[ERROR] pg_dump 失败" -ForegroundColor Red
  exit 1
}

# 校验:能在容器里列出内容才算备份成功(空文件 / 截断的备份 restore 时才会发现)
#
# pg_restore -l 的头部里有一行 "TOC Entries: N",比数行数靠谱
$list = (& docker exec $Container pg_restore -l $tmpInContainer 2>&1 | Out-String)
$entries = 0
if ($list -match 'TOC Entries:\s*(\d+)') { $entries = [int]$Matches[1] }
if ($entries -lt 10) {
  Write-Warn "备份内容只有 $entries 条,像是空的 —— 先别依赖它"
} else {
  Write-Ok "备份内容 $entries 条(TOC Entries)"
}

& docker cp "$Container`:$tmpInContainer" $outFile
if ($LASTEXITCODE -ne 0) {
  Write-Host "[ERROR] 备份文件拷回本机失败" -ForegroundColor Red
  exit 1
}
& docker exec $Container rm -f $tmpInContainer | Out-Null

$size = [Math]::Round((Get-Item $outFile).Length / 1MB, 2)
if ($size -le 0) {
  Write-Host "[ERROR] 备份文件是空的" -ForegroundColor Red
  exit 1
}
Write-Ok ("已保存 {0} ({1} MB)" -f $outFile, $size)

# ---------- 保留策略 ----------
$files = @(Get-ChildItem -Path $OutDir -Filter 'crm_*.dump' -File | Sort-Object Name -Descending)
$removed = 0
for ($i = 0; $i -lt $files.Count; $i++) {
  $f = $files[$i]
  $tooOld = ((Get-Date) - $f.LastWriteTime).TotalDays -gt $KeepDays
  $overCount = $i -ge $KeepCount
  if ($tooOld -or $overCount) {
    Remove-Item $f.FullName -Force
    $removed++
  }
}
if ($removed -gt 0) {
  Write-Ok "清理了 $removed 份旧备份(保留 $KeepDays 天 / 最多 $KeepCount 份)"
}
$left = @(Get-ChildItem -Path $OutDir -Filter 'crm_*.dump' -File)
Write-Host ("  现在共有 {0} 份备份,目录 {1}" -f $left.Count, $OutDir)
Write-Host "  恢复: .\scripts\backup-db.ps1 -Restore -RestoreFile <备份文件>"
exit 0
