<#
  verify-order-import-fixes.ps1 —— 首单标记 / 日期时区 / 视图日期单位 端到端验证

  覆盖:
    1. 批量入库的首单标记:同一批里同一玩家的多笔已支付订单,只有 order_time 最早的那笔算首单
    2. 日期时区:不带时区的时间按服务端本地时区解析(订单时间入库、订单 / 看板的日期筛选)
    3. 视图日期单位:视图筛选的日期值(字符串 / 毫秒时间戳 / 秒时间戳)都能筛出数据,
       并且订单 / 注册 / 对接池三个列表的视图筛选可用(修之前带筛选的视图直接 500)

  做法:建一条临时注册 + 一个临时上传模板 → 上传一份 4 行的 CSV(文件里行顺序故意打乱)→ 查 DB 行 + 打列表 / 统计接口。
  副作用:临时注册与订单在结束前用 SQL 硬删除,临时模板 / 临时视图走接口软删;audit_logs 留下本次导入的真实记录。
  退出码:0 = 全部通过;1 = 有断言失败或中途异常
#>
param(
  [string]$BaseUrl = 'http://127.0.0.1:8080/api/v1',
  [string]$AdminUser = 'admin',
  [string]$AdminPass = 'admin123',
  [string]$PgContainer = 'crm-postgres',
  [string]$PgUser = 'crm',
  [string]$PgDb = 'crm_db',
  [int]$GameId = 3,
  [string]$Day = '2026-11-05'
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
    TimeoutSec      = 30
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

# multipart 上传(内存里拼,不落临时文件)
function Invoke-Upload {
  param([string]$Path, [string]$Token, [string]$Csv, [int]$Game, [int]$Template)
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
    $form.Add($fileContent, 'file', 'orders.csv')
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

# ================================================================ 主流程

$stamp = [DateTime]::UtcNow.ToString('yyyyMMddHHmmss')
$player = "FC-TEST-$stamp"
$nextDay = ([DateTime]::ParseExact($Day, 'yyyy-MM-dd', $null)).AddDays(1).ToString('yyyy-MM-dd')
$viewId = 0
$viewId2 = 0
$templateId = 0

try {
  Write-Host "=== 1. 登录 + 建临时上传模板 + 建临时注册 ==="
  $login = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = $AdminPass; client = 'web' }
  if ($login.Status -ne 200 -or $login.Body.code -ne 0) { throw "登录失败: HTTP $($login.Status) $($login.Raw)" }
  $token = $login.Body.data.access_token

  # 自建模板(现有模板都挂在已软删的游戏上,不能直接用)
  $tplResp = Invoke-Api -Method 'POST' -Path '/upload-templates' -Token $token -Body @{
    name            = "FC-TEST-$stamp"
    game_id         = $GameId
    entity_type     = 'order'
    column_mappings = @{
      order_no   = '订单号'
      player_id  = '玩家ID'
      amount     = '充值金额'
      currency   = '币种'
      status     = '支付状态'
      order_time = '下单时间'
      paid_at    = '支付时间'
      remark     = '备注'
    }
    time_format    = '2006-01-02 15:04:05'
    status_mapping = @{ '已支付' = 'paid'; '待支付' = 'pending'; '已退款' = 'refunded'; '已取消' = 'cancelled' }
    currency       = 'CNY'
  }
  if ($tplResp.Status -ne 200 -or $tplResp.Body.code -ne 0) { throw "创建临时上传模板失败: HTTP $($tplResp.Status) $($tplResp.Raw)" }
  $templateId = [int]$tplResp.Body.data.id
  Write-Host ("  临时上传模板 id={0} game_id={1}" -f $templateId, $GameId)

  $leadResp = Invoke-Api -Method 'POST' -Path '/leads' -Token $token -Body @{
    game_id         = $GameId
    channel         = 'verify'
    player_username = $player
    player_id       = $player
    is_target       = 'not_target'
  }
  if ($leadResp.Status -ne 200 -or $leadResp.Body.code -ne 0) { throw "创建临时注册失败: HTTP $($leadResp.Status) $($leadResp.Raw)" }
  $leadId = [int]$leadResp.Body.data.lead.id
  Write-Host ("  临时注册 id={0} player_id={1}" -f $leadId, $player)

  # ---------------------------------------------------------------- 2. 批量导入

  Write-Host ""
  Write-Host "=== 2. 批量导入(同一玩家 4 笔已支付,文件行顺序故意打乱)==="
  $csv = @(
    "订单号,玩家ID,充值金额,币种,支付状态,下单时间,支付时间,备注",
    "$player-B,$player,20,CNY,已支付,$Day 09:00:00,$Day 09:00:05,B",
    "$player-A,$player,10,CNY,已支付,$Day 01:00:00,$Day 01:00:05,A 最早",
    "$player-C,$player,30,CNY,已支付,$Day 15:00:00,$Day 15:00:05,C",
    "$player-D,$player,40,CNY,已支付,$nextDay 00:30:00,$nextDay 00:30:05,D 次日"
  ) -join "`n"

  $up = Invoke-Upload -Path '/orders/import' -Token $token -Csv $csv -Game $GameId -Template $templateId
  Assert-Status $up 200 'POST /orders/import'
  if (-not $up.Body -or $up.Body.code -ne 0) { throw "导入失败: $($up.Raw)" }
  $sum = $up.Body.data.summary
  Assert-Eq $sum.total 4 '导入 summary.total'
  Assert-Eq $sum.inserted 4 '导入 summary.inserted'
  Assert-Eq $sum.skipped 0 '导入 summary.skipped'
  Assert-Eq $sum.auto_attributed 4 '导入 summary.auto_attributed'
  Assert-Eq $sum.pending_attribution 0 '导入 summary.pending_attribution'

  $rows = (Invoke-Psql "SELECT order_no || '|' || to_char(order_time, 'YYYY-MM-DD HH24:MI:SS') || '|' || is_first_charge::text || '|' || lead_id::text || '|' || attribution_status FROM orders WHERE player_id = '$player' AND deleted_at IS NULL ORDER BY order_time") -split "\r?\n"
  Write-Host "  DB 行(order_no|order_time(本地)|is_first_charge|lead_id|attribution):"
  foreach ($r in $rows) { Write-Host "    $r" }
  Assert-Eq $rows.Count 4 '入库行数'
  Assert-Eq $rows[0] "$player-A|$Day 01:00:00|true|$leadId|auto_attributed" '最早的一笔(A 01:00)是首单'
  Assert-Eq $rows[1] "$player-B|$Day 09:00:00|false|$leadId|auto_attributed" 'B 09:00 不是首单'
  Assert-Eq $rows[2] "$player-C|$Day 15:00:00|false|$leadId|auto_attributed" 'C 15:00 不是首单'
  Assert-Eq $rows[3] "$player-D|$nextDay 00:30:00|false|$leadId|auto_attributed" 'D 次日 00:30 不是首单'
  Assert-Eq ([int](Invoke-Psql "SELECT count(*) FROM orders WHERE player_id = '$player' AND is_first_charge = true AND deleted_at IS NULL")) 1 '首单只有 1 笔'

  # ---------------------------------------------------------------- 3. 首单落到接口层

  Write-Host ""
  Write-Host "=== 3. 首单标记落到接口层(订单列表 + A/B 分账)==="
  $l0 = Invoke-Api -Method 'GET' -Path "/orders?player_id=$player&page_size=50" -Token $token
  Assert-Status $l0 200 'GET /orders?player_id'
  $firstNos = @($l0.Body.data.list | Where-Object { $_.is_first_charge } | ForEach-Object { $_.order_no })
  Assert-Eq $firstNos.Count 1 '列表里首单只有 1 笔'
  Assert-Eq $firstNos[0] "$player-A" '列表里首单是最早的 A'

  # A/B 分账按「同一套筛选下库内的数」断言:
  # /orders/stats 的分账 / 付费人数 / 趋势现在跟总览一样套 game_id + 日期筛选(2026-12-14 修),
  # 所以期望值要带上同样的 game_id 与日期条件,现场查库算。
  $dbA = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE status = 'paid' AND lead_id IS NOT NULL AND is_first_charge = true AND deleted_at IS NULL AND game_id=$GameId AND order_time >= '$Day 00:00:00' AND order_time < '$nextDay 00:00:00'")
  $dbB = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE status = 'paid' AND lead_id IS NOT NULL AND is_first_charge = false AND deleted_at IS NULL AND game_id=$GameId AND order_time >= '$Day 00:00:00' AND order_time < '$nextDay 00:00:00'")
  $dbP = [int](Invoke-Psql "SELECT count(DISTINCT player_id) FROM orders WHERE status = 'paid' AND deleted_at IS NULL AND game_id=$GameId AND order_time >= '$Day 00:00:00' AND order_time < '$nextDay 00:00:00'")
  $st = Invoke-Api -Method 'GET' -Path "/orders/stats?game_id=$GameId&start_date=$Day&end_date=$Day" -Token $token
  Assert-Status $st 200 'GET /orders/stats'
  $ov = $st.Body.data.overview
  Assert-Eq $ov.total_orders 3 "$Day 当天订单数(日期筛选生效)"
  Assert-Eq $ov.total_revenue 60 "$Day 当天流水(日期筛选生效)"
  Assert-Eq $ov.paid_players $dbP 'paid_players = 该游戏当天去重玩家数'
  Assert-Eq $ov.a_team_orders $dbA 'a_team_orders = 该游戏当天已归属的首单数'
  Assert-Eq $ov.b_team_orders $dbB 'b_team_orders = 该游戏当天已归属的后续单数'

  # ---------------------------------------------------------------- 4. 日期筛选

  Write-Host ""
  Write-Host "=== 4. 订单列表日期筛选(按本地整天边界)==="
  $l1 = Invoke-Api -Method 'GET' -Path "/orders?player_id=$player&start_date=$Day&end_date=$Day&page_size=50" -Token $token
  Assert-Status $l1 200 'GET /orders 带日期'
  Assert-Eq $l1.Body.data.total 3 "$Day 当天(应含 01:00 那笔)"
  $l2 = Invoke-Api -Method 'GET' -Path "/orders?player_id=$player&start_date=$nextDay&end_date=$nextDay&page_size=50" -Token $token
  Assert-Eq $l2.Body.data.total 1 "$nextDay 当天(00:30 那笔)"
  $l3 = Invoke-Api -Method 'GET' -Path "/orders?player_id=$player&page_size=50" -Token $token
  Assert-Eq $l3.Body.data.total 4 '不带日期 = 全部 4 笔'

  # ---------------------------------------------------------------- 5. 视图日期单位

  Write-Host ""
  Write-Host "=== 5. 视图筛选的日期值(字符串 / 毫秒 / 秒)==="
  $cv = Invoke-Api -Method 'POST' -Path '/list-views' -Token $token -Body @{
    entity_type = 'order'
    name        = "FC-TEST-$stamp"
    filters     = @(@{ code = 'order_time'; operator = 'on'; value = $Day })
  }
  Assert-Status $cv 200 'POST /list-views'
  if (-not $cv.Body -or $cv.Body.code -ne 0) { throw "创建临时视图失败: $($cv.Raw)" }
  $viewId = [int]$cv.Body.data.id
  $v1 = Invoke-Api -Method 'GET' -Path "/orders?view_id=$viewId&player_id=$player&page_size=50" -Token $token
  Assert-Eq $v1.Body.data.total 3 '视图 on = yyyy-MM-dd 字符串'

  $ms = [DateTimeOffset]::ParseExact("$Day`T00:00:00+08:00", 'yyyy-MM-ddTHH:mm:sszzz', [Globalization.CultureInfo]::InvariantCulture).ToUnixTimeMilliseconds()
  $uv1 = Invoke-Api -Method 'PUT' -Path "/list-views/$viewId" -Token $token -Body @{ filters = @(@{ code = 'order_time'; operator = 'on'; value = $ms }) }
  Assert-Status $uv1 200 'PUT /list-views 改成毫秒时间戳'
  $v2 = Invoke-Api -Method 'GET' -Path "/orders?view_id=$viewId&player_id=$player&page_size=50" -Token $token
  Assert-Eq $v2.Body.data.total 3 "视图 on = 毫秒时间戳($ms)"

  $sec = [DateTimeOffset]::ParseExact("$Day`T00:00:00+08:00", 'yyyy-MM-ddTHH:mm:sszzz', [Globalization.CultureInfo]::InvariantCulture).ToUnixTimeSeconds()
  $uv2 = Invoke-Api -Method 'PUT' -Path "/list-views/$viewId" -Token $token -Body @{ filters = @(@{ code = 'order_time'; operator = 'on'; value = $sec }) }
  Assert-Status $uv2 200 'PUT /list-views 改成秒时间戳'
  $v3 = Invoke-Api -Method 'GET' -Path "/orders?view_id=$viewId&player_id=$player&page_size=50" -Token $token
  Assert-Eq $v3.Body.data.total 3 "视图 on = 秒时间戳($sec)"

  # 注册列表 / 对接池走同一个 applyViewFiltersGORM,一并确认不再 500
  $cv2 = Invoke-Api -Method 'POST' -Path '/list-views' -Token $token -Body @{
    entity_type = 'lead'
    name        = "FC-TEST-LEAD-$stamp"
    filters     = @(@{ code = 'player_id'; operator = 'eq'; value = $player })
  }
  Assert-Status $cv2 200 'POST /list-views(lead)'
  if (-not $cv2.Body -or $cv2.Body.code -ne 0) { throw "创建临时注册视图失败: $($cv2.Raw)" }
  $viewId2 = [int]$cv2.Body.data.id
  $v4 = Invoke-Api -Method 'GET' -Path "/leads?view_id=$viewId2&page_size=50" -Token $token
  Assert-Status $v4 200 'GET /leads?view_id'
  Assert-Eq $v4.Body.data.total 1 '注册列表视图筛选命中临时注册'
  $v5 = Invoke-Api -Method 'GET' -Path "/leads/pool?view_id=$viewId2&page_size=50" -Token $token
  Assert-Status $v5 200 'GET /leads/pool?view_id'
  Assert-Eq $v5.Body.data.total 1 '对接池视图筛选命中临时注册'

  # ---------------------------------------------------------------- 6. 幂等

  Write-Host ""
  Write-Host "=== 6. 重复上传幂等 ==="
  $up2 = Invoke-Upload -Path '/orders/import' -Token $token -Csv $csv -Game $GameId -Template $templateId
  Assert-Status $up2 200 '重复 POST /orders/import'
  Assert-Eq $up2.Body.data.summary.inserted 0 '重复导入 inserted'
  Assert-Eq $up2.Body.data.summary.skipped 4 '重复导入 skipped'

  # ---------------------------------------------------------------- 7. 看板日期

  Write-Host ""
  Write-Host "=== 7. 看板日期范围(用真实注册数据,挑一天 0-8 点有注册的日期)==="
  $statsDay = Invoke-Psql "SELECT to_char(created_at, 'YYYY-MM-DD') FROM leads WHERE extract(hour from created_at) < 8 AND deleted_at IS NULL ORDER BY id LIMIT 1"
  if (-not $statsDay) {
    Skip-Check '看板日期范围' '没有任何注册落在 0-8 点,时区断言没有区分度'
  } else {
    $expAll = [int](Invoke-Psql "SELECT count(*) FROM leads WHERE created_at >= '$statsDay'::date AND created_at < ('$statsDay'::date + 1)")
    $expEarly = [int](Invoke-Psql "SELECT count(*) FROM leads WHERE created_at >= '$statsDay'::date AND created_at < ('$statsDay'::date + interval '8 hours')")
    $so = Invoke-Api -Method 'GET' -Path "/stats/overview?start=$statsDay&end=$statsDay" -Token $token
    Assert-Status $so 200 "GET /stats/overview?start=$statsDay&end=$statsDay"
    Assert-True ($expEarly -gt 0) "$statsDay 0-8 点有 $expEarly 条注册(样本有效)"
    Assert-Eq $so.Body.data.lead_count $expAll "$statsDay 看板 lead_count(含 0-8 点)"
  }
}
finally {
  if ($templateId -gt 0 -and $token) {
    try {
      $dt = Invoke-Api -Method 'DELETE' -Path "/upload-templates/$templateId" -Token $token
      Write-Host ("  已删除临时上传模板 id={0}(HTTP {1})" -f $templateId, $dt.Status)
    } catch {
      Write-Host ("  [WARN] 删除临时上传模板失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
    }
  }
  if ($viewId -gt 0) {
    try {
      $dv = Invoke-Api -Method 'DELETE' -Path "/list-views/$viewId" -Token $token
      Write-Host ("  已删除临时视图 id={0}(HTTP {1})" -f $viewId, $dv.Status)
    } catch {
      Write-Host ("  [WARN] 删除临时视图失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
    }
  }
  if ($viewId2 -gt 0) {
    try {
      $dv2 = Invoke-Api -Method 'DELETE' -Path "/list-views/$viewId2" -Token $token
      Write-Host ("  已删除临时视图 id={0}(HTTP {1})" -f $viewId2, $dv2.Status)
    } catch {
      Write-Host ("  [WARN] 删除临时视图失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
    }
  }
  try {
    Invoke-Psql "DELETE FROM orders WHERE player_id = '$player'" | Out-Null
    Invoke-Psql "DELETE FROM leads WHERE player_id = '$player'" | Out-Null
    # 模板 / 视图上面走的是 API DELETE —— 那是**软删**,行还躺在表里。
    # 这里按名字硬删,别让测试垃圾一行行堆积(见 AGENTS.md 7.11)
    Invoke-Psql "DELETE FROM upload_templates WHERE id = $templateId" | Out-Null
    Invoke-Psql "DELETE FROM list_views WHERE id IN ($viewId, $viewId2)" | Out-Null
    $left = [int](Invoke-Psql "SELECT (SELECT count(*) FROM orders WHERE player_id = '$player') + (SELECT count(*) FROM leads WHERE player_id = '$player')")
    Write-Host ("  已清理临时订单与注册,残留 {0} 行" -f $left)
  } catch {
    Write-Host ("  [WARN] 清理临时数据失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
  }
}

Write-Host ""
Write-Host ("=== 汇总:断言 {0} 项,失败 {1} 项,跳过 {2} 项 ===" -f $script:Checks, $script:Failures, $script:Skips)
if ($script:Failures -gt 0) {
  Write-Host "结果:失败" -ForegroundColor Red
  exit 1
}
Write-Host "结果:通过"
exit 0
