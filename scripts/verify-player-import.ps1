$ErrorActionPreference = 'Stop'
$api = 'http://127.0.0.1:8080/api/v1'
$tmp = Join-Path (Split-Path -Parent $PSCommandPath) '.tmp'
if (-not (Test-Path $tmp)) { New-Item -ItemType Directory -Path $tmp | Out-Null }

# PS 5.1 发 JSON 默认不是 UTF-8,中文会变问号 —— 统一走 UTF-8 字节
function Post-Json($uri, $obj, $headers) {
  $bytes = [System.Text.Encoding]::UTF8.GetBytes(($obj | ConvertTo-Json -Depth 10))
  Invoke-RestMethod -Uri $uri -Method Post -Headers $headers -ContentType 'application/json; charset=utf-8' -Body $bytes
}

# ---------- 登录 ----------
$login = Post-Json "$api/auth/login" @{ username='admin'; password='admin123'; client='web' } $null
$token = $login.data.access_token
$h = @{ Authorization = "Bearer $token" }

$gameId = 6   # P14TWD

# ---------- 1. 建玩家上传模板 ----------
$csv = Join-Path $tmp 'players.csv'
$csvText = "pid,pname,chan,gname,country,age,region`nUI-CHECK-P1,check_player_1,google,CN,China,26,1`nUI-CHECK-P2,check_player_2,facebook,CN,China,31,2`n"
[System.IO.File]::WriteAllText($csv, $csvText, (New-Object System.Text.UTF8Encoding($false)))

$mapping = @{
  player_id = 'pid'; player_username = 'pname'; channel = 'chan'
  player_game_name = 'gname'; player_country = 'country'; player_age = 'age'; region = 'region'
}
$tplBody = @{
  name = 'UI验证-玩家模板'; game_id = $gameId; entity_type = 'player'
  column_mappings = $mapping; time_format = '2006-01-02 15:04:05'
  status_mapping = @{}; currency = ''; remark = '端到端验证用'
}

$tpl = Post-Json "$api/upload-templates" $tplBody $h
$tplId = $tpl.data.id
Write-Output "TPL_OK id=$tplId entity=$($tpl.data.entity_type) currency='$($tpl.data.currency)' created_by=$($tpl.data.created_by) name=$($tpl.data.name)"

# ---------- 2. 预览 ----------
$prevRaw = curl.exe -s -X POST "$api/players/import/preview" -H "Authorization: Bearer $token" -F "game_id=$gameId" -F "template_id=$tplId" -F "file=@$csv"
$prev = $prevRaw | ConvertFrom-Json
Write-Output "PREVIEW code=$($prev.code) total_rows=$($prev.data.total_rows) preview_count=$(@($prev.data.preview).Count) errors=$(@($prev.data.errors).Count)"
if ($prev.code -ne 0) { Write-Output "PREVIEW_RAW=$prevRaw"; exit 1 }

# ---------- 3. 入库 ----------
$impRaw = curl.exe -s -X POST "$api/players/import" -H "Authorization: Bearer $token" -F "game_id=$gameId" -F "template_id=$tplId" -F "file=@$csv"
$imp = $impRaw | ConvertFrom-Json
Write-Output "IMPORT code=$($imp.code) total=$($imp.data.summary.total) inserted=$($imp.data.summary.inserted) skipped=$($imp.data.summary.skipped) failed=$($imp.data.summary.failed)"

# ---------- 4. 重复导入应全部 skipped ----------
$imp2 = (curl.exe -s -X POST "$api/players/import" -H "Authorization: Bearer $token" -F "game_id=$gameId" -F "template_id=$tplId" -F "file=@$csv") | ConvertFrom-Json
Write-Output "IMPORT_AGAIN inserted=$($imp2.data.summary.inserted) skipped=$($imp2.data.summary.skipped) failed=$($imp2.data.summary.failed)"

# ---------- 5. 玩家列表能看到 ----------
$pl = Invoke-RestMethod -Uri "$api/players?page=1&page_size=200&game_id=$gameId" -Headers $h
$hit = @($pl.data.list) | Where-Object { $_.player_id -like 'UI-CHECK-*' }
Write-Output "PLAYERS_FOUND=$($hit.Count)"
foreach ($p in $hit) { Write-Output ("  {0} | {1} | status={2} | creator={3}" -f $p.player_id, $p.latest_username, $p.lead_status, $p.creator_names) }

# ---------- 6. DB 直查 ----------
$sql = "SELECT l.player_id, l.player_username, l.status, l.channel, l.creator_id FROM leads l WHERE l.player_id LIKE 'UI-CHECK-%' ORDER BY l.player_id;"
$dbRows = docker exec crm-postgres psql -U crm -d crm_db -A -F '|' -c $sql
Write-Output "DB_ROWS:"
$dbRows | ForEach-Object { Write-Output "  $_" }

# ---------- 7. 清理 ----------
$del = Invoke-RestMethod -Uri "$api/upload-templates/$tplId" -Method Delete -Headers $h
Write-Output "TPL_DELETED code=$($del.code)"
# 硬删:GORM 软删的行会一直躺在表里,重复跑会堆积垃圾行(见 AGENTS.md 7.11)
$sqlDel = "DELETE FROM leads WHERE player_id LIKE 'UI-CHECK-%'; DELETE FROM upload_templates WHERE name LIKE 'UI%';"
docker exec crm-postgres psql -U crm -d crm_db -A -t -c $sqlDel | Out-Null
$left = docker exec crm-postgres psql -U crm -d crm_db -A -t -c "SELECT count(*) FROM leads WHERE player_id LIKE 'UI-CHECK-%';"
Write-Output "DB_CLEANED remaining_leads=$left"

# ---------- 8. 订单模板列表按 entity 隔离 ----------
$ot = Invoke-RestMethod -Uri "$api/upload-templates?entity_type=order" -Headers $h
$pt = Invoke-RestMethod -Uri "$api/upload-templates?entity_type=player" -Headers $h
Write-Output "ORDER_TPL_COUNT=$(@($ot.data).Count) PLAYER_TPL_COUNT=$(@($pt.data).Count)"
