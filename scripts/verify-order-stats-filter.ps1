<#
  verify-order-stats-filter.ps1 —— /orders/stats 筛选口径 端到端验证

  覆盖:
    1. 总览不再恒为 0 —— 总流水 / 订单数 / 付费人数 与 DB 对账
       (修之前 db.Session(&gorm.Session{}) 复用条件会丢掉 Where,聚合直接 0)
    2. game_id / 日期筛选对所有口径生效:
       总览、付费人数、A/B 分账、趋势(day / game)都套同一套筛选
    3. 日期参数两个名字都认:start_date/end_date(订单列表那套)与 start/end(看板那套)结果完全一致
    4. 待人工绑定:pending_orders = 当前积压(不套日期),pending_orders_in_range = 区间内
    5. 权限范围:非 admin 只看到可见 lead 名下的订单,未归属订单只有 admin 看得见

  期望值全部现场用 psql 查库算出来(不写死数字),所以脚本可重复跑。
  退出码:0 = 全部通过;1 = 有断言失败或中途异常
#>
param(
  [string]$BaseUrl = 'http://127.0.0.1:8080/api/v1',
  [string]$AdminUser = 'admin',
  [string]$AdminPass = 'admin123',
  [string]$FollowUser = 'p14_wangguan',
  [string]$FollowPass = 'test123',
  [string]$PgContainer = 'crm-postgres',
  [string]$PgUser = 'crm',
  [string]$PgDb = 'crm_db'
)

$ErrorActionPreference = 'Stop'
$script:Checks = 0
$script:Failures = 0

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

function Invoke-Psql {
  param([Parameter(Mandatory = $true)][string]$Sql)
  $out = & docker exec $PgContainer psql -U $PgUser -d $PgDb -q -t -A -F '|' -v ON_ERROR_STOP=1 -c $Sql
  if ($LASTEXITCODE -ne 0) { throw "psql 失败(exit=$LASTEXITCODE): $Sql" }
  return (($out | Out-String).Trim())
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

# ---------------------------------------------------------------- 期望值(现场查库)

# Get-OrdersWhere 拼出与接口同口径的 orders 过滤条件
function Get-OrdersWhere {
  param(
    [string]$GameId = '',
    [string]$Start = '',
    [string]$End = '',
    [string]$ScopeIds = '',
    [string]$Status = 'paid'
  )
  $w = "status = '$Status' AND deleted_at IS NULL"
  if ($GameId -ne '') { $w += " AND game_id = $GameId" }
  if ($Start -ne '') { $w += " AND order_time >= '$Start 00:00:00'" }
  # 接口的 end_date 是含当天(内部用 < end+1day)
  if ($End -ne '') { $w += " AND order_time < ('$End'::date + 1)" }
  if ($ScopeIds -ne '') {
    $w += " AND lead_id IN (SELECT id FROM leads WHERE deleted_at IS NULL AND (creator_id IN ($ScopeIds) OR claimed_by IN ($ScopeIds)))"
  }
  return $w
}

# Get-DbStats 查库算出接口该返回的数字
function Get-DbStats {
  param(
    [string]$GameId = '',
    [string]$Start = '',
    [string]$End = '',
    [string]$ScopeIds = ''
  )
  $w = Get-OrdersWhere -GameId $GameId -Start $Start -End $End -ScopeIds $ScopeIds
  $row = (Invoke-Psql "SELECT count(*)::text || '|' || COALESCE(SUM(amount),0)::text || '|' || count(DISTINCT player_id)::text || '|' || count(*) FILTER (WHERE lead_id IS NOT NULL)::text FROM orders WHERE $w") -split '\|'
  $aRow = (Invoke-Psql "SELECT count(*)::text || '|' || COALESCE(SUM(amount),0)::text FROM orders WHERE $w AND lead_id IS NOT NULL AND is_first_charge") -split '\|'
  $bRow = (Invoke-Psql "SELECT count(*)::text || '|' || COALESCE(SUM(amount),0)::text FROM orders WHERE $w AND lead_id IS NOT NULL AND NOT is_first_charge") -split '\|'
  return @{
    total_orders = [int]$row[0]
    total_revenue = [double]$row[1]
    paid_players = [int]$row[2]
    attributed_orders = [int]$row[3]
    a_team_orders = [int]$aRow[0]
    a_team_revenue = [double]$aRow[1]
    b_team_orders = [int]$bRow[0]
    b_team_revenue = [double]$bRow[1]
  }
}

# ================================================================ 主流程

try {
  Write-Host "=== 1. 登录 ==="
  $login = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = $AdminPass; client = 'web' }
  if ($login.Status -ne 200 -or $login.Body.code -ne 0) { throw "登录失败: HTTP $($login.Status) $($login.Raw)" }
  $token = $login.Body.data.access_token
  Write-Host "  admin 登录成功"

  # ---------------------------------------------------------------- 2. 无筛选对账

  Write-Host ""
  Write-Host "=== 2. 无筛选:总览与 DB 对账 ==="
  $db = Get-DbStats
  $st = Invoke-Api -Method 'GET' -Path '/orders/stats' -Token $token
  Assert-Status $st 200 'GET /orders/stats'
  $ov = $st.Body.data.overview
  Assert-Eq $ov.total_orders $db.total_orders 'total_orders'
  Assert-Eq ([math]::Round([double]$ov.total_revenue, 2)) ([math]::Round($db.total_revenue, 2)) 'total_revenue'
  Assert-Eq $ov.paid_players $db.paid_players 'paid_players(去重玩家)'
  Assert-Eq $ov.a_team_orders $db.a_team_orders 'a_team_orders'
  Assert-Eq ([math]::Round([double]$ov.a_team_revenue, 2)) ([math]::Round($db.a_team_revenue, 2)) 'a_team_revenue'
  Assert-Eq $ov.b_team_orders $db.b_team_orders 'b_team_orders'
  Assert-Eq ([math]::Round([double]$ov.b_team_revenue, 2)) ([math]::Round($db.b_team_revenue, 2)) 'b_team_revenue'
  Assert-True ([double]$ov.total_revenue -gt 0) 'total_revenue > 0(修之前恒为 0)'
  Assert-Eq ([math]::Round([double]$ov.arpu, 4)) ([math]::Round($db.total_revenue / $db.paid_players, 4)) 'arpu = 总流水 / 付费玩家'

  # ---------------------------------------------------------------- 3. game_id 筛选

  Write-Host ""
  Write-Host "=== 3. game_id 筛选:所有口径都跟着筛 ==="
  $gameRow = (Invoke-Psql "SELECT game_id::text FROM orders WHERE status='paid' AND deleted_at IS NULL GROUP BY game_id ORDER BY count(*) DESC LIMIT 1")
  $gameId = [int]$gameRow
  $dbG = Get-DbStats -GameId "$gameId"
  $stG = Invoke-Api -Method 'GET' -Path "/orders/stats?game_id=$gameId" -Token $token
  Assert-Status $stG 200 'GET /orders/stats?game_id'
  $ovG = $stG.Body.data.overview
  Assert-Eq $ovG.total_orders $dbG.total_orders "game_id=$gameId total_orders"
  Assert-Eq ([math]::Round([double]$ovG.total_revenue, 2)) ([math]::Round($dbG.total_revenue, 2)) "game_id=$gameId total_revenue"
  Assert-Eq $ovG.paid_players $dbG.paid_players "game_id=$gameId paid_players"
  Assert-Eq $ovG.a_team_orders $dbG.a_team_orders "game_id=$gameId a_team_orders(分账跟着筛)"
  Assert-Eq $ovG.b_team_orders $dbG.b_team_orders "game_id=$gameId b_team_orders(分账跟着筛)"
  Assert-Eq ([int]$ovG.a_team_orders + [int]$ovG.b_team_orders) $dbG.attributed_orders "game_id=$gameId a+b 分账笔数 = 已归属的已支付订单数"

  # ---------------------------------------------------------------- 4. 日期筛选

  Write-Host ""
  Write-Host "=== 4. 日期筛选(start_date / end_date)==="
  $dayRow = (Invoke-Psql "SELECT to_char(order_time,'YYYY-MM-DD') FROM orders WHERE status='paid' AND deleted_at IS NULL GROUP BY 1 ORDER BY count(*) DESC LIMIT 1")
  $day = $dayRow.Trim()
  $dbD = Get-DbStats -Start $day -End $day
  $stD = Invoke-Api -Method 'GET' -Path "/orders/stats?start_date=$day&end_date=$day" -Token $token
  Assert-Status $stD 200 'GET /orders/stats 带日期'
  $ovD = $stD.Body.data.overview
  Assert-Eq $ovD.total_orders $dbD.total_orders "$day total_orders"
  Assert-Eq ([math]::Round([double]$ovD.total_revenue, 2)) ([math]::Round($dbD.total_revenue, 2)) "$day total_revenue"
  Assert-Eq $ovD.paid_players $dbD.paid_players "$day paid_players(付费人数跟着筛)"
  Assert-Eq $ovD.a_team_orders $dbD.a_team_orders "$day a_team_orders(分账跟着筛)"
  Assert-Eq $ovD.b_team_orders $dbD.b_team_orders "$day b_team_orders(分账跟着筛)"

  # ---------------------------------------------------------------- 5. 别名 start / end

  Write-Host ""
  Write-Host "=== 5. 别名 start / end(看板那套参数)==="
  $stA = Invoke-Api -Method 'GET' -Path "/orders/stats?start=$day&end=$day" -Token $token
  Assert-Status $stA 200 'GET /orders/stats 带 start/end'
  $ovA = $stA.Body.data.overview
  foreach ($k in @('total_orders', 'total_revenue', 'paid_players', 'arpu', 'a_team_orders', 'a_team_revenue', 'b_team_orders', 'b_team_revenue')) {
    Assert-Eq ("$($ovA.$k)") ("$($ovD.$k)") "start/end 与 start_date/end_date 的 $k 一致"
  }

  # ---------------------------------------------------------------- 6. game + 日期

  Write-Host ""
  Write-Host "=== 6. game_id + 日期组合 ==="
  $combo = (Invoke-Psql "SELECT game_id::text || '|' || to_char(order_time,'YYYY-MM-DD') FROM orders WHERE status='paid' AND deleted_at IS NULL GROUP BY game_id, to_char(order_time,'YYYY-MM-DD') HAVING count(*) > 1 ORDER BY count(*) DESC LIMIT 1") -split '\|'
  $comboGame = [int]$combo[0]
  $comboDay = $combo[1]
  $dbC = Get-DbStats -GameId "$comboGame" -Start $comboDay -End $comboDay
  $stC = Invoke-Api -Method 'GET' -Path "/orders/stats?game_id=$comboGame&start_date=$comboDay&end_date=$comboDay" -Token $token
  Assert-Status $stC 200 'GET /orders/stats game+日期'
  $ovC = $stC.Body.data.overview
  Assert-Eq $ovC.total_orders $dbC.total_orders "game=$comboGame $comboDay total_orders"
  Assert-Eq ([math]::Round([double]$ovC.total_revenue, 2)) ([math]::Round($dbC.total_revenue, 2)) "game=$comboGame $comboDay total_revenue"
  Assert-Eq $ovC.paid_players $dbC.paid_players "game=$comboGame $comboDay paid_players"
  Assert-Eq $ovC.a_team_orders $dbC.a_team_orders "game=$comboGame $comboDay a_team_orders"
  Assert-Eq $ovC.b_team_orders $dbC.b_team_orders "game=$comboGame $comboDay b_team_orders"

  # ---------------------------------------------------------------- 7. 趋势

  Write-Host ""
  Write-Host "=== 7. 趋势(按天 / 按游戏)==="
  $stT = Invoke-Api -Method 'GET' -Path "/orders/stats?group_by=day&start_date=$day&end_date=$day" -Token $token
  Assert-Status $stT 200 'GET /orders/stats group_by=day'
  $trends = @($stT.Body.data.trends)
  Assert-Eq $trends.Count 1 '按天趋势只返回区间内的天数'
  if ($trends.Count -ge 1) {
    Assert-Eq $trends[0].date $day '趋势日期 = 筛选日'
    Assert-Eq ([int]$trends[0].count) $dbD.total_orders '趋势 count = 区间订单数'
    Assert-Eq ([math]::Round([double]$trends[0].amount, 2)) ([math]::Round($dbD.total_revenue, 2)) '趋势 amount = 区间流水'
  }

  $stG2 = Invoke-Api -Method 'GET' -Path '/orders/stats?group_by=game' -Token $token
  Assert-Status $stG2 200 'GET /orders/stats group_by=game'
  $gTrends = @($stG2.Body.data.trends)
  $dbGames = (Invoke-Psql "SELECT game_id::text FROM orders WHERE status='paid' AND deleted_at IS NULL GROUP BY game_id ORDER BY game_id") -split "\r?\n" | Where-Object { $_ }
  Assert-Eq $gTrends.Count $dbGames.Count '按游戏趋势行数 = 有已支付订单的游戏数'
  $sumGameAmount = 0.0
  foreach ($t in $gTrends) { $sumGameAmount += [double]$t.amount }
  Assert-Eq ([math]::Round($sumGameAmount, 2)) ([math]::Round($db.total_revenue, 2)) '按游戏趋势金额合计 = 总流水'

  # ---------------------------------------------------------------- 8. 待人工绑定

  Write-Host ""
  Write-Host "=== 8. 待人工绑定(积压 / 区间)==="
  $dbPending = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE attribution_status='pending_attribution' AND deleted_at IS NULL")
  Assert-Eq $ov.pending_orders $dbPending 'pending_orders = 当前积压(不套日期)'
  Assert-Eq $ov.pending_orders_in_range $dbPending 'pending_orders_in_range 在无日期筛选时 = 全部待绑定'
  $dbPendingIn = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE attribution_status='pending_attribution' AND deleted_at IS NULL AND order_time >= '$day 00:00:00' AND order_time < ('$day'::date + 1)")
  Assert-Eq $ovD.pending_orders_in_range $dbPendingIn 'pending_orders_in_range = 区间内待绑定'
  Assert-Eq $ovD.pending_orders $dbPending '带日期时 pending_orders 仍是全局积压'

  # ---------------------------------------------------------------- 9. 权限范围

  Write-Host ""
  Write-Host "=== 9. 权限范围(非 admin)==="
  $flogin = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $FollowUser; password = $FollowPass; client = 'follow' }
  if ($flogin.Status -ne 200 -or $flogin.Body.code -ne 0) { throw "follow 端登录失败: HTTP $($flogin.Status) $($flogin.Raw)" }
  $ftoken = $flogin.Body.data.access_token
  $uid = [int](Invoke-Psql "SELECT id FROM users WHERE username = '$FollowUser'")
  $scopeIds = (Invoke-Psql "WITH RECURSIVE sub AS (SELECT id FROM users WHERE id = $uid UNION ALL SELECT u.id FROM users u JOIN sub s ON u.superior_id = s.id) SELECT string_agg(id::text, ',') FROM sub")
  Write-Host "  $FollowUser 可见用户 id: $scopeIds"

  $dbS = Get-DbStats -ScopeIds $scopeIds
  $stS = Invoke-Api -Method 'GET' -Path '/orders/stats' -Token $ftoken
  Assert-Status $stS 200 'GET /orders/stats(非 admin)'
  $ovS = $stS.Body.data.overview
  Assert-Eq $ovS.total_orders $dbS.total_orders '非 admin total_orders = 可见范围内'
  Assert-Eq $ovS.paid_players $dbS.paid_players '非 admin paid_players = 可见范围内'
  Assert-Eq $ovS.a_team_orders $dbS.a_team_orders '非 admin a_team_orders = 可见范围内'
  Assert-Eq $ovS.pending_orders 0 '非 admin pending_orders = 0(未归属订单只有 admin 看得见)'
  Assert-True ([int]$ovS.total_orders -le [int]$ov.total_orders) '非 admin 看到的订单数不超过 admin'

  Write-Host ""
  if ($script:Failures -eq 0) {
    Write-Host ("全部通过:{0} 项断言" -f $script:Checks) -ForegroundColor Green
    exit 0
  } else {
    Write-Host ("失败 {0} / {1} 项断言" -f $script:Failures, $script:Checks) -ForegroundColor Red
    exit 1
  }
} catch {
  Write-Host ("异常: {0}" -f $_.Exception.Message) -ForegroundColor Red
  exit 1
}
