<#
  verify-player-import.ps1 —— 玩家上传模板 + 玩家导入 端到端验证

  覆盖:
    - 建玩家上传模板(entity_type=player,列映射)
    - 导入预览(总行数 / 预览条数 / 错误数)
    - 入库(inserted / skipped / failed)
    - 重复导入幂等(第二次全部 skipped)
    - 玩家列表能看到导入的玩家
    - DB 直查核对字段(player_username / status / channel / creator)
    - 上传模板按 entity_type 隔离(玩家模板不出现在订单模板列表里)
    - 清理临时数据并确认无残留

  ⚠️ 这脚本以前是"打印式"的:只 Write-Output,没有断言也没有退出码 ——
     跑挂了也返回 0,进 CI 就是假绿。现在改成断言式,失败 exit 1。
     另外去掉了 curl.exe(Linux 上没有)和硬编码的 `docker exec crm-postgres`:
     DB 走 lib/db.ps1(本机 docker / CI 直连双模式),上传走 HttpClient。

  副作用:建一个临时上传模板 + 导入 2 条临时注册,结束后硬删
         (不留软删垃圾行,见 AGENTS.md 7.11)。
  退出码:0 = 全部通过;1 = 有断言失败或中途异常
#>
param(
  [string]$BaseUrl = 'http://127.0.0.1:8080/api/v1',
  [string]$AdminUser = 'admin',
  [string]$AdminPass = 'admin123',
  [string]$PgContainer = 'crm-postgres',
  [string]$PgUser = 'crm',
  [string]$PgDb = 'crm_db'
)

$ErrorActionPreference = 'Stop'

# 共用的 DB / Redis 调用(本机走 docker,CI 走直连)
. (Join-Path $PSScriptRoot 'lib\db.ps1')
$script:Checks = 0
$script:Failures = 0
$script:Skips = 0

# ---------------------------------------------------------------- HTTP / DB 基础

function Invoke-Api {
  param(
    [Parameter(Mandatory = $true)][string]$Method,
    [Parameter(Mandatory = $true)][string]$Path,
    [string]$Token,
    $Body
  )
  $headers = @{}
  if ($Token) { $headers['Authorization'] = "Bearer $Token" }
  $reqArgs = @{
    Uri             = "$BaseUrl$Path"
    Method          = $Method
    Headers         = $headers
    UseBasicParsing = $true
    TimeoutSec      = 60
  }
  if ($null -ne $Body) {
    # PowerShell 5.1 的 -Body 字符串按 ASCII 编码,中文会变 ?,必须转 UTF-8 字节
    $reqArgs['Body'] = [Text.Encoding]::UTF8.GetBytes(($Body | ConvertTo-Json -Depth 10 -Compress))
    $reqArgs['ContentType'] = 'application/json; charset=utf-8'
  }
  try {
    $resp = Invoke-WebRequest @reqArgs
    $obj = $null
    if ($resp.Content) { $obj = $resp.Content | ConvertFrom-Json }
    return [pscustomobject]@{ Status = [int]$resp.StatusCode; Body = $obj; Raw = $resp.Content }
  } catch {
    $code = 0
    $raw = ''
    $ex = $_.Exception
    if ($ex.Response) {
      $code = [int]$ex.Response.StatusCode
      try {
        $reader = New-Object System.IO.StreamReader($ex.Response.GetResponseStream(), [Text.Encoding]::UTF8)
        $raw = $reader.ReadToEnd()
        $reader.Dispose()
      } catch {
        $raw = $ex.Message
      }
    } else {
      $raw = $ex.Message
    }
    $obj = $null
    try { if ($raw) { $obj = $raw | ConvertFrom-Json } } catch { $obj = $null }
    return [pscustomobject]@{ Status = $code; Body = $obj; Raw = $raw }
  }
}

# Invoke-Upload multipart 上传(不能用 curl.exe —— Linux 上没有)
function Invoke-Upload {
  param([string]$Path, [string]$Token, [string]$Csv, [int]$Game, [int]$Template, [string]$FileName = 'players.csv')
  Add-Type -AssemblyName System.Net.Http
  $client = New-Object System.Net.Http.HttpClient
  try {
    $client.DefaultRequestHeaders.Authorization =
    New-Object System.Net.Http.Headers.AuthenticationHeaderValue('Bearer', $Token)
    $form = New-Object System.Net.Http.MultipartFormDataContent
    $form.Add((New-Object System.Net.Http.StringContent("$Game")), 'game_id')
    $form.Add((New-Object System.Net.Http.StringContent("$Template")), 'template_id')
    $bytes = [Text.Encoding]::UTF8.GetBytes($Csv)
    $fileContent = New-Object System.Net.Http.ByteArrayContent(, $bytes)
    $fileContent.Headers.ContentType = New-Object System.Net.Http.Headers.MediaTypeHeaderValue('text/csv')
    $form.Add($fileContent, 'file', $FileName)
    $resp = $client.PostAsync("$BaseUrl$Path", $form).Result
    $raw = $resp.Content.ReadAsStringAsync().Result
    $obj = $null
    try { $obj = $raw | ConvertFrom-Json } catch { $obj = $null }
    return [pscustomobject]@{ Status = [int]$resp.StatusCode; Body = $obj; Raw = $raw }
  } finally {
    $client.Dispose()
  }
}

function Invoke-Psql {
  param([Parameter(Mandatory = $true)][string]$Sql)
  return Invoke-CrmPsql -Sql $Sql -Container $PgContainer -User $PgUser -DbName $PgDb
}

function Invoke-PsqlRows {
  param([Parameter(Mandatory = $true)][string]$Sql)
  $out = Invoke-Psql $Sql
  if (-not $out) { return @() }
  return @($out -split "`r?`n" | Where-Object { $_.Trim() -ne '' })
}

function Login {
  param([string]$Username, [string]$Password, [string]$Client)
  $r = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $Username; password = $Password; client = $Client }
  if ($r.Status -ne 200 -or $r.Body.code -ne 0) {
    throw ("登录失败 {0}(client={1}): HTTP {2} {3}" -f $Username, $Client, $r.Status, $r.Raw)
  }
  return $r.Body.data.access_token
}

# ---------------------------------------------------------------- 断言

function Assert-Eq($Actual, $Expected, [string]$What) {
  $script:Checks++
  if ("$Actual" -eq "$Expected") {
    Write-Host ("  [PASS] {0} = {1}" -f $What, $Actual)
  } else {
    Write-Host ("  [FAIL] {0} 期望 {1} 实际 {2}" -f $What, $Expected, $Actual) -ForegroundColor Red
    $script:Failures++
  }
}

function Assert-True($Cond, [string]$What) {
  $script:Checks++
  if ($Cond) {
    Write-Host ("  [PASS] {0}" -f $What)
  } else {
    Write-Host ("  [FAIL] {0}" -f $What) -ForegroundColor Red
    $script:Failures++
  }
}

function Assert-Status($Resp, [int]$Expected, [string]$What) {
  $script:Checks++
  if ($Resp.Status -eq $Expected) {
    Write-Host ("  [PASS] {0} -> HTTP {1}" -f $What, $Resp.Status)
  } else {
    $msg = ''
    if ($Resp.Body -and $Resp.Body.message) { $msg = $Resp.Body.message }
    Write-Host ("  [FAIL] {0} 期望 HTTP {1} 实际 HTTP {2} {3}" -f $What, $Expected, $Resp.Status, $msg) -ForegroundColor Red
    $script:Failures++
  }
}

function Skip-Check([string]$What, [string]$Why) {
  $script:Skips++
  Write-Host ("  [SKIP] {0}({1})" -f $What, $Why) -ForegroundColor Yellow
}

# ---------------------------------------------------------------- 主流程

# 时间戳后缀:同一个游戏里 player_id / 模板名 不撞车(重复跑也能跑)
$tag = (Get-Date -Format 'yyyyMMddHHmmss')
$playerPrefix = "UIVRFY-$tag"
$tplName = "UI验证-玩家模板-$tag"
$tplId = 0

try {
  Write-Host ""
  Write-Host "=== 1. 登录 + 选游戏 ==="
  $adminToken = Login -Username $AdminUser -Password $AdminPass -Client 'web'
  Write-Host "  admin 登录成功"

  # 游戏动态查(不写死 id —— 不同库的 id 序号不一样)
  $gameId = 0
  $g = Invoke-Psql "SELECT id::text FROM games WHERE deleted_at IS NULL AND code LIKE 'P14%' ORDER BY id LIMIT 1"
  if ($g) { $gameId = [int]$g.Trim() }
  if (-not $gameId) {
    $g2 = Invoke-Psql "SELECT id::text FROM games WHERE deleted_at IS NULL ORDER BY id LIMIT 1"
    if ($g2) { $gameId = [int]$g2.Trim() }
  }
  if (-not $gameId) { throw 'DB 里没有可用的游戏(先跑 seed / seed_p14)' }
  Write-Host ("  目标游戏 game_id={0}" -f $gameId)

  # ---------------------------------------------------------------- 2. 建模板
  Write-Host ""
  Write-Host "=== 2. 建玩家上传模板 ==="
  $csvText = "pid,pname,chan,gname,country,age,region`n" +
             "${playerPrefix}-P1,check_player_1,google,CN,China,26,1`n" +
             "${playerPrefix}-P2,check_player_2,facebook,CN,China,31,2`n"

  $tpl = Invoke-Api -Method 'POST' -Path '/upload-templates' -Token $adminToken -Body @{
    name             = $tplName
    game_id          = $gameId
    entity_type      = 'player'
    column_mappings  = @{
      player_id        = 'pid'
      player_username  = 'pname'
      channel          = 'chan'
      player_game_name = 'gname'
      player_country   = 'country'
      player_age       = 'age'
      region           = 'region'
    }
    time_format      = '2006-01-02 15:04:05'
    status_mapping   = @{}
    currency         = ''
    remark           = '端到端验证用'
  }
  Assert-Status $tpl 200 '建玩家上传模板'
  if ($tpl.Status -ne 200 -or -not $tpl.Body.data.id) {
    throw ("建模板失败: {0}" -f $tpl.Raw)
  }
  $tplId = [int]$tpl.Body.data.id
  Assert-Eq $tpl.Body.data.entity_type 'player' '模板 entity_type'
  Assert-Eq $tpl.Body.data.game_id $gameId '模板 game_id'

  # ---------------------------------------------------------------- 3. 预览
  Write-Host ""
  Write-Host "=== 3. 导入预览 ==="
  $prev = Invoke-Upload -Path '/players/import/preview' -Token $adminToken -Csv $csvText -Game $gameId -Template $tplId
  Assert-Status $prev 200 '玩家导入预览'
  if ($prev.Status -ne 200) { throw ("预览失败: {0}" -f $prev.Raw) }
  Assert-Eq $prev.Body.data.total_rows 2 '预览总行数'
  Assert-Eq @($prev.Body.data.preview).Count 2 '预览条数'
  Assert-Eq @($prev.Body.data.errors).Count 0 '预览错误数'
  # 预览不落库
  $beforeRows = Invoke-PsqlRows "SELECT player_id FROM leads WHERE player_id LIKE '${playerPrefix}-%'"
  Assert-Eq $beforeRows.Count 0 '预览后 DB 里还没有数据'

  # ---------------------------------------------------------------- 4. 入库
  Write-Host ""
  Write-Host "=== 4. 入库 ==="
  $imp = Invoke-Upload -Path '/players/import' -Token $adminToken -Csv $csvText -Game $gameId -Template $tplId
  Assert-Status $imp 200 '玩家导入入库'
  if ($imp.Status -ne 200) { throw ("入库失败: {0}" -f $imp.Raw) }
  Assert-Eq $imp.Body.data.summary.total 2 '入库 total'
  Assert-Eq $imp.Body.data.summary.inserted 2 '入库 inserted'
  Assert-Eq $imp.Body.data.summary.skipped 0 '入库 skipped'
  Assert-Eq $imp.Body.data.summary.failed 0 '入库 failed'

  # ---------------------------------------------------------------- 5. 重复导入幂等
  Write-Host ""
  Write-Host "=== 5. 重复导入(幂等)==="
  $imp2 = Invoke-Upload -Path '/players/import' -Token $adminToken -Csv $csvText -Game $gameId -Template $tplId
  Assert-Status $imp2 200 '重复导入'
  Assert-Eq $imp2.Body.data.summary.inserted 0 '重复导入 inserted'
  Assert-Eq $imp2.Body.data.summary.skipped 2 '重复导入 skipped'
  Assert-Eq $imp2.Body.data.summary.failed 0 '重复导入 failed'

  # ---------------------------------------------------------------- 6. 玩家列表
  Write-Host ""
  Write-Host "=== 6. 玩家列表 ==="
  $pl = Invoke-Api -Method 'GET' -Path "/players?page=1&page_size=200&game_id=$gameId" -Token $adminToken
  Assert-Status $pl 200 '拉玩家列表'
  $hit = @($pl.Body.data.list) | Where-Object { $_.player_id -like "${playerPrefix}-*" }
  Assert-Eq $hit.Count 2 '玩家列表能看到导入的 2 个玩家'
  Assert-Eq @($hit | Where-Object { $_.lead_status -eq 'pending' }).Count 2 '导入的注册状态 = pending(待对接)'

  # ---------------------------------------------------------------- 7. DB 直查
  Write-Host ""
  Write-Host "=== 7. DB 直查 ==="
  $rows = Invoke-PsqlRows "SELECT player_id || '|' || player_username || '|' || status || '|' || channel || '|' || creator_id FROM leads WHERE player_id LIKE '${playerPrefix}-%' ORDER BY player_id"
  Assert-Eq $rows.Count 2 'DB 里有 2 行'
  foreach ($row in $rows) {
    $p = $row -split '\|'
    # ⚠️ ${p[0]} 会被当成"带方括号的变量名" → 空;要用 $($p[0])
    Assert-Eq $p[1] "check_player_$(if ($p[0] -like '*-P1') { '1' } else { '2' })" "DB 行 $($p[0]) 的 player_username"
    Assert-Eq $p[2] 'pending' "DB 行 $($p[0]) 的 status"
    Assert-Eq $p[4] '1' "DB 行 $($p[0]) 的 creator_id = 1(admin)"
  }
  $channels = @($rows | ForEach-Object { ($_ -split '\|')[3] } | Sort-Object)
  Assert-Eq ($channels -join ',') 'facebook,google' '两个玩家的 channel 都写进去了'

  # ---------------------------------------------------------------- 8. 模板按 entity 隔离
  Write-Host ""
  Write-Host "=== 8. 上传模板按 entity_type 隔离 ==="
  $orderTpls = Invoke-Api -Method 'GET' -Path '/upload-templates?entity_type=order' -Token $adminToken
  Assert-Status $orderTpls 200 '拉订单模板列表'
  Assert-True (@($orderTpls.Body.data | Where-Object { [int]$_.id -eq $tplId }).Count -eq 0) '玩家模板不出现在订单模板列表里'
  $playerTpls = Invoke-Api -Method 'GET' -Path '/upload-templates?entity_type=player' -Token $adminToken
  Assert-Status $playerTpls 200 '拉玩家模板列表'
  Assert-True (@($playerTpls.Body.data | Where-Object { [int]$_.id -eq $tplId }).Count -eq 1) '玩家模板出现在玩家模板列表里'
}
finally {
  # ---------------------------------------------------------------- 清理
  Write-Host ""
  Write-Host "=== 清理临时数据 ==="
  if ($tplId) {
    try {
      Invoke-Api -Method 'DELETE' -Path "/upload-templates/$tplId" -Token $adminToken | Out-Null
      Write-Host "  已删临时模板 id=$tplId"
    } catch {
      Write-Host ("  [WARN] 删临时模板失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
    }
  }
  try {
    # 硬删:GORM 软删的行会一直躺在表里,重复跑会堆积垃圾行(见 AGENTS.md 7.11)
    Invoke-Psql "DELETE FROM leads WHERE player_id LIKE '${playerPrefix}-%'; DELETE FROM upload_templates WHERE name LIKE 'UI验证-玩家模板-%';" | Out-Null
    Write-Host "  已硬删临时注册与临时模板"
  } catch {
    Write-Host ("  [WARN] 清理临时数据失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
  }
}

# 清理后复查
$leftLeads = Invoke-PsqlRows "SELECT player_id FROM leads WHERE player_id LIKE '${playerPrefix}-%'"
Assert-Eq $leftLeads.Count 0 '临时注册残留 0 行'
$leftTpls = Invoke-PsqlRows "SELECT id::text FROM upload_templates WHERE name LIKE 'UI验证-玩家模板-%'"
Assert-Eq $leftTpls.Count 0 '临时模板残留 0 行'

Write-Host ""
Write-Host ("=== 汇总:断言 {0} 项,失败 {1} 项,跳过 {2} 项 ===" -f $script:Checks, $script:Failures, $script:Skips)
if ($script:Failures -gt 0) {
  Write-Host "结果:失败" -ForegroundColor Red
  exit 1
}
Write-Host "结果:通过"
exit 0
