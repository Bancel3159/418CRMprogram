<#
  verify-import-guards.ps1 —— 订单唯一索引 / 认领行锁 / 导入上限 端到端验证

  覆盖:
    1. orders 唯一索引:同一游戏内订单号唯一(重复插入被 DB 挡住);
       软删掉的订单不占位(管理员删错后能重新导入同一笔)
    2. 认领行锁:同一条注册并发认领,只有一个人成功
    3. 导入文件大小上限:超过 20MB 返回 413
    4. 导入汇总计数:同一批里重复的订单号只算一条 inserted,另一条算 skipped

  做法:临时注册 / 临时订单 / 临时上传模板,结束前全部清理。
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

function Invoke-Upload {
  param([string]$Path, [string]$Token, [string]$Csv, [int]$Game, [int]$Template, [string]$FileName = 'orders.csv')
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
  $out = & docker exec $PgContainer psql -U $PgUser -d $PgDb -q -t -A -v ON_ERROR_STOP=1 -c $Sql
  if ($LASTEXITCODE -ne 0) { throw "psql 失败(exit=$LASTEXITCODE): $Sql" }
  return (($out | Out-String).Trim())
}

# psql 执行但不抛异常(用来断言「应该失败」)
#
# ⚠️ 必须把 ErrorActionPreference 临时降成 Continue:
#    psql 的报错走 stderr,PS 5.1 在 Stop 模式下会把原生命令的 stderr 当成终止错误,
#    脚本会在断言之前就挂掉。
function Invoke-PsqlExpectFail {
  param([Parameter(Mandatory = $true)][string]$Sql)
  $prev = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    $out = & docker exec $PgContainer psql -U $PgUser -d $PgDb -q -t -A -v ON_ERROR_STOP=1 -c $Sql 2>&1
    $code = $LASTEXITCODE
  } finally {
    $ErrorActionPreference = $prev
  }
  return [pscustomobject]@{ Exit = $code; Output = (($out | Out-String).Trim()) }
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
$player = "FC-GUARD-$stamp"
$uniqOrder = "FC-UNIQ-$stamp"
$leadId = 0
$templateId = 0

try {
  Write-Host "=== 1. 登录 + 建临时模板 / 临时注册 ==="
  $login = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = $AdminPass; client = 'web' }
  if ($login.Status -ne 200 -or $login.Body.code -ne 0) { throw "登录失败: HTTP $($login.Status) $($login.Raw)" }
  $token = $login.Body.data.access_token

  $tplResp = Invoke-Api -Method 'POST' -Path '/upload-templates' -Token $token -Body @{
    name            = "FC-GUARD-$stamp"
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

  $leadResp = Invoke-Api -Method 'POST' -Path '/leads' -Token $token -Body @{
    game_id         = $GameId
    channel         = 'verify'
    player_username = $player
    player_id       = $player
    is_target       = 'not_target'
  }
  if ($leadResp.Status -ne 200 -or $leadResp.Body.code -ne 0) { throw "创建临时注册失败: HTTP $($leadResp.Status) $($leadResp.Raw)" }
  $leadId = [int]$leadResp.Body.data.lead.id
  Write-Host ("  临时模板 id={0} 临时注册 id={1}" -f $templateId, $leadId)

  # ---------------------------------------------------------------- 2. 唯一索引

  Write-Host ""
  Write-Host "=== 2. orders 唯一索引(game_id + order_no)==="
  $idx = Invoke-Psql "SELECT indexdef FROM pg_indexes WHERE tablename='orders' AND indexname='ux_orders_game_no'"
  Assert-True ($idx -like '*UNIQUE*' -and $idx -like '*game_id, order_no*') "唯一索引存在: $idx"
  Assert-True ($idx -like '*deleted_at IS NULL*') '唯一索引是部分索引(只约束未删除的行)'

  # 2.1 先塞一条临时订单,再用同样的 (game_id, order_no) 插一次 → 必须被 DB 挡住
  Invoke-Psql "INSERT INTO orders (game_id, player_id, order_no, amount, currency, status, order_time, source, attribution_status) VALUES ($GameId, '$player', '$uniqOrder', 1, 'CNY', 'paid', '$Day 10:00:00', 'manual', 'pending_attribution')" | Out-Null
  $dup = Invoke-PsqlExpectFail "INSERT INTO orders (game_id, player_id, order_no, amount, currency, status, order_time, source, attribution_status) VALUES ($GameId, '$player', '$uniqOrder', 2, 'CNY', 'paid', '$Day 10:00:00', 'manual', 'pending_attribution')"
  Assert-True ($dup.Exit -ne 0) '重复的 (game_id, order_no) 被 DB 拒绝'
  Assert-True ($dup.Output -match '23505|duplicate key|ux_orders_game_no') "拒绝原因是唯一索引: $($dup.Output -split "`n" | Select-Object -First 1)"

  # 2.2 软删掉的订单不占位 —— 删掉后再插同样的单号应该能进
  Invoke-Psql "UPDATE orders SET deleted_at = now() WHERE game_id = $GameId AND order_no = '$uniqOrder' AND deleted_at IS NULL" | Out-Null
  $reinsert = Invoke-PsqlExpectFail "INSERT INTO orders (game_id, player_id, order_no, amount, currency, status, order_time, source, attribution_status) VALUES ($GameId, '$player', '$uniqOrder', 3, 'CNY', 'paid', '$Day 10:00:00', 'manual', 'pending_attribution')"
  Assert-Eq $reinsert.Exit 0 '软删后可以重新插入同一个订单号(删错了能重导)'
  $live = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE game_id = $GameId AND order_no = '$uniqOrder' AND deleted_at IS NULL")
  Assert-Eq $live 1 '未删除的同名订单只有 1 条'

  # ---------------------------------------------------------------- 3. 并发认领

  Write-Host ""
  Write-Host "=== 3. 认领行锁(5 个并发请求抢同一条注册)==="
  Add-Type -AssemblyName System.Net.Http
  $client = New-Object System.Net.Http.HttpClient
  try {
    $client.DefaultRequestHeaders.Authorization =
    New-Object System.Net.Http.Headers.AuthenticationHeaderValue('Bearer', $token)
    $tasks = @()
    for ($i = 0; $i -lt 5; $i++) {
      $tasks += $client.PostAsync("$BaseUrl/leads/$leadId/claim", $null)
    }
    [System.Threading.Tasks.Task]::WaitAll([System.Threading.Tasks.Task[]]$tasks)
    $codes = @()
    $bodies = @()
    foreach ($t in $tasks) {
      $codes += [int]$t.Result.StatusCode
      $bodies += $t.Result.Content.ReadAsStringAsync().Result
    }
  } finally {
    $client.Dispose()
  }
  # 认领失败也返回 HTTP 200(业务 code=1),所以要看 body 里的 code
  $okCount = 0
  $failMsgs = @()
  foreach ($b in $bodies) {
    try {
      $j = $b | ConvertFrom-Json
      if ($j.code -eq 0) { $okCount++ } else { $failMsgs += $j.message }
    } catch {
      $failMsgs += $b
    }
  }
  Write-Host ("  并发响应码: {0}" -f ($codes -join ', '))
  Write-Host ("  失败原因: {0}" -f (($failMsgs | Select-Object -Unique) -join ' / '))
  Assert-Eq $okCount 1 '只有 1 个并发请求认领成功'
  Assert-True (($failMsgs -join ' ') -match '已被认领') '其余并发请求提示「已被认领或归档」'
  $claimed = [int](Invoke-Psql "SELECT count(*) FROM leads WHERE id = $leadId AND status = 'claimed' AND claimed_by IS NOT NULL")
  Assert-Eq $claimed 1 '数据库里这条注册只被认领了一次'

  # ---------------------------------------------------------------- 4. 导入上限

  Write-Host ""
  Write-Host "=== 4. 导入文件大小上限(20MB)==="
  $before = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE player_id = '$player'")
  $big = "订单号,玩家ID`n" + ("x" * (21 * 1024 * 1024))
  $upBig = Invoke-Upload -Path '/orders/import' -Token $token -Csv $big -Game $GameId -Template $templateId -FileName 'big.csv'
  Write-Host ("  响应: HTTP {0} {1}" -f $upBig.Status, ($upBig.Raw | Out-String).Substring(0, [Math]::Min(160, ($upBig.Raw | Out-String).Length)))
  Assert-True ($upBig.Status -eq 413 -or $upBig.Status -eq 400) "超限文件被拒(HTTP $($upBig.Status))"
  Assert-True (($upBig.Raw -like '*过大*') -or ($upBig.Raw -like '*too large*')) '错误提示里说明了文件过大'
  $after = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE player_id = '$player'")
  Assert-Eq $after $before "超限文件没有写进任何订单(上传前 $before 条 → 上传后 $after 条)"

  # ---------------------------------------------------------------- 5. 导入汇总计数

  Write-Host ""
  Write-Host "=== 5. 同一批里重复订单号的计数(inserted / skipped)==="
  $csv = @(
    "订单号,玩家ID,充值金额,币种,支付状态,下单时间,支付时间,备注",
    "$player-DUP,$player,10,CNY,已支付,$Day 09:00:00,$Day 09:00:05,重复行1",
    "$player-DUP,$player,20,CNY,已支付,$Day 10:00:00,$Day 10:00:05,重复行2"
  ) -join "`n"
  $up = Invoke-Upload -Path '/orders/import' -Token $token -Csv $csv -Game $GameId -Template $templateId
  Assert-Status $up 200 'POST /orders/import(批内重复订单号)'
  if ($up.Body -and $up.Body.code -eq 0) {
    $sum = $up.Body.data.summary
    Write-Host ("  汇总: total={0} inserted={1} skipped={2} failed={3}" -f $sum.total, $sum.inserted, $sum.skipped, $sum.failed)
    Assert-Eq $sum.total 2 'summary.total'
    Assert-Eq $sum.inserted 1 'summary.inserted(只插进去一条)'
    Assert-Eq $sum.skipped 1 'summary.skipped(冲突的那条算跳过,不是已插入)'
    Assert-Eq $sum.failed 0 'summary.failed'
  } else {
    Assert-True $false "导入失败: $($up.Raw)"
  }
  $dupRows = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE player_id = '$player' AND order_no = '$player-DUP' AND deleted_at IS NULL")
  Assert-Eq $dupRows 1 '库里只有 1 条该订单号的订单'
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
  try {
    Invoke-Psql "DELETE FROM orders WHERE player_id = '$player' OR order_no = '$uniqOrder'" | Out-Null
    Invoke-Psql "DELETE FROM leads WHERE player_id = '$player'" | Out-Null
    $left = [int](Invoke-Psql "SELECT (SELECT count(*) FROM orders WHERE player_id = '$player' OR order_no = '$uniqOrder') + (SELECT count(*) FROM leads WHERE player_id = '$player')")
    Write-Host ("  已清理临时数据,残留 {0} 行" -f $left)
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
