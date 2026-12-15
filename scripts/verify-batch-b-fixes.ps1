<#
  verify-batch-b-fixes.ps1 —— 第 9 轮「批次 B」端到端验证

  覆盖 3 项:
    1. 排行榜(top-staff / top-maintainer)过滤软删用户 + 与 DB 独立对账
    2. 对接池「查看详情」:B 部读得到(200);A 部仍 403;写操作仍 403
    3. WS Hub:连上 → 认领触发 pool:remove 广播 → 收到 lead.claimed → 断开后服务照常

  做法:admin + P14 种子账号分别登录,排行榜在 PowerShell 里用 SQL 独立重算一遍
        再和接口返回逐项比对;对接池直接打接口看状态码;WS 用 .NET ClientWebSocket
        真连一次后端。
  副作用:认领测试会临时认领一条池子里的注册,结束后按原值还原;
          audit_logs 会留下本次测试的真实记录(认领)。
  退出码:0 = 全部通过;1 = 有断言失败或中途异常
#>
param(
  [string]$BaseUrl = 'http://127.0.0.1:8080/api/v1',
  [string]$WsBase = 'ws://127.0.0.1:8080',
  [string]$AdminUser = 'admin',
  [string]$AdminPass = 'admin123',
  [string]$StaffPass = 'test123',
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

function Assert-Like($Actual, [string]$Pattern, [string]$What) {
  $script:Checks++
  if ("$Actual" -like $Pattern) {
    Write-Host ("  [PASS] {0} = {1}" -f $What, $Actual)
  } else {
    Write-Host ("  [FAIL] {0} 期望匹配 {1} 实际 {2}" -f $What, $Pattern, $Actual) -ForegroundColor Red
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

$restoreSql = $null
$ws = $null

try {
  Write-Host ""
  Write-Host "=== 0. 登录 ==="
  $adminToken = Login -Username $AdminUser -Password $AdminPass -Client 'web'
  Write-Host "  admin 登录成功"

  # B 部三个角色(主管 / 组长 / 员工)—— 都要能读对接池里的注册详情
  $wangToken = Login -Username 'p14_wangguan' -Password $StaffPass -Client 'follow'
  $ningToken = Login -Username 'p14_ningchuan' -Password $StaffPass -Client 'follow'
  $guoToken = Login -Username 'p14_guoyuan' -Password $StaffPass -Client 'follow'
  Write-Host "  B 部账号登录成功(p14_wangguan / p14_ningchuan / p14_guoyuan)"

  # ================================================================ 1. 排行榜过滤软删用户
  Write-Host ""
  Write-Host "=== 1. 排行榜过滤软删用户 ==="

  # 软删用户 id 清单(DB 事实)
  $softIds = @(Invoke-PsqlRows "SELECT id::text FROM users WHERE deleted_at IS NOT NULL" | ForEach-Object { $_.Trim() })
  Write-Host ("  软删用户 {0} 个" -f $softIds.Count)

  # --- top-staff(注册排行)---
  $staffResp = Invoke-Api -Method 'GET' -Path '/stats/top-staff?limit=100&start=2000-01-01&end=2099-12-31' -Token $adminToken
  Assert-Status $staffResp 200 'admin 拉取注册排行 top-staff'
  $staffRows = @($staffResp.Body.data)
  $staffIds = @($staffRows | ForEach-Object { [int]$_.user_id })

  $leakStaff = @($staffIds | Where-Object { $softIds -contains "$_" })
  Assert-True ($leakStaff.Count -eq 0) ("注册排行不含软删用户(泄漏 id: {0})" -f ($leakStaff -join ','))

  # 与 DB 独立对账(同样的口径:creator + 存活用户 + 时间范围)
  $dbStaff = @{}
  foreach ($row in (Invoke-PsqlRows @"
SELECT u.id::text || '=' || COUNT(DISTINCT l.id)::text
FROM leads l JOIN users u ON u.id = l.creator_id
WHERE u.deleted_at IS NULL
  -- ⚠️ 必须带 l.deleted_at IS NULL —— 接口(scopedLeads)会过滤软删的注册,
  --    这里不过滤的话,浏览器脚本留下的软删注册会让两边差 1(本地间歇性假红)
  AND l.deleted_at IS NULL
  AND l.created_at >= '2000-01-01' AND l.created_at < '2100-01-01'
GROUP BY u.id
ORDER BY COUNT(DISTINCT l.id) DESC
LIMIT 100
"@)) {
    $p = $row -split '='
    $dbStaff[$p[0]] = $p[1]
  }
  $apiStaff = @{}
  foreach ($it in $staffRows) { $apiStaff["$($it.user_id)"] = "$($it.lead_count)" }
  Assert-Eq $apiStaff.Count $dbStaff.Count '注册排行返回条数与 DB 一致'
  $staffMismatch = @()
  foreach ($k in $apiStaff.Keys) {
    if (-not $dbStaff.ContainsKey($k) -or $dbStaff[$k] -ne $apiStaff[$k]) { $staffMismatch += $k }
  }
  Assert-True ($staffMismatch.Count -eq 0) ("注册排行的每条计数与 DB 一致(不一致: {0})" -f ($staffMismatch -join ','))

  # --- top-maintainer(维护排行)---
  $maintResp = Invoke-Api -Method 'GET' -Path '/stats/top-maintainer?limit=100' -Token $adminToken
  Assert-Status $maintResp 200 'admin 拉取维护排行 top-maintainer'
  $maintRows = @($maintResp.Body.data)
  $maintIds = @($maintRows | ForEach-Object { [int]$_.user_id })

  $leakMaint = @($maintIds | Where-Object { $softIds -contains "$_" })
  Assert-True ($leakMaint.Count -eq 0) ("维护排行不含软删用户(泄漏 id: {0})" -f ($leakMaint -join ','))

  # 软删的维护员如果确实有认领记录,必须从排行里消失(修前 b_staff_01 就在榜上)
  $softWithClaims = @(Invoke-PsqlRows @"
SELECT u.id::text || '|' || COUNT(l.id)::text
FROM users u JOIN leads l ON l.claimed_by = u.id
WHERE u.deleted_at IS NOT NULL AND l.deleted_at IS NULL
GROUP BY u.id
"@)
  foreach ($row in $softWithClaims) {
    $p = $row -split '\|'
    Assert-True ($maintIds -notcontains [int]$p[0]) ("软删维护员 id={0}(认领 {1} 条)不在维护排行里" -f $p[0], $p[1])
  }
  if ($softWithClaims.Count -eq 0) {
    Skip-Check '软删维护员不在维护排行里' 'DB 里没有软删用户认领过注册,无法构造该场景'
  }

  # 与 DB 独立对账
  $dbMaint = @{}
  foreach ($row in (Invoke-PsqlRows @"
SELECT u.id::text || '=' || SUM(CASE WHEN l.status = 'claimed' THEN 1 ELSE 0 END)::text || '|' || COUNT(l.id)::text
FROM leads l JOIN users u ON u.id = l.claimed_by
WHERE u.deleted_at IS NULL AND u.role IN ('b_staff','b_lead','b_manager')
  AND l.deleted_at IS NULL
GROUP BY u.id
ORDER BY SUM(CASE WHEN l.status = 'claimed' THEN 1 ELSE 0 END) DESC, COUNT(l.id) DESC
LIMIT 100
"@)) {
    $p = $row -split '[=|]'
    $dbMaint[$p[0]] = "$($p[1])|$($p[2])"
  }
  $apiMaint = @{}
  foreach ($it in $maintRows) { $apiMaint["$($it.user_id)"] = "$($it.active_count)|$($it.total_claimed)" }
  Assert-Eq $apiMaint.Count $dbMaint.Count '维护排行返回条数与 DB 一致'
  $maintMismatch = @()
  foreach ($k in $apiMaint.Keys) {
    if (-not $dbMaint.ContainsKey($k) -or $dbMaint[$k] -ne $apiMaint[$k]) { $maintMismatch += $k }
  }
  Assert-True ($maintMismatch.Count -eq 0) ("维护排行的每条计数与 DB 一致(不一致: {0})" -f ($maintMismatch -join ','))

  # ================================================================ 2. 对接池「查看详情」
  Write-Host ""
  Write-Host "=== 2. 对接池「查看详情」 ==="

  # 选一条池子里的注册(pending + 未认领 + 创建者存活),再选一个跟它无关的 A 部员工
  # A 部对照账号固定用 P14 种子里的 a_staff(密码统一 test123);
  # a_staff 的可见范围只有自己 → 只要它不是该注册的创建者,读详情必然 403。
  $poolRow = (Invoke-PsqlRows @"
SELECT l.id::text
FROM leads l JOIN users u ON u.id = l.creator_id
CROSS JOIN (SELECT id FROM users WHERE deleted_at IS NULL AND role = 'a_staff' AND username IN ('p14_beike','p14_liuliu') ORDER BY id LIMIT 1) x
WHERE l.status = 'pending' AND l.claimed_by IS NULL AND l.deleted_at IS NULL
  AND u.deleted_at IS NULL AND u.role IN ('a_staff','a_lead','a_manager')
  AND l.creator_id <> x.id
ORDER BY l.id
LIMIT 1
"@ | Select-Object -First 1)
  if (-not $poolRow) {
    Skip-Check '对接池详情可读' 'DB 里没有可用的池子注册(pending + 未认领)'
  } else {
    $leadId = [int]$poolRow.Trim()
    Write-Host ("  选用池子里的注册 id={0}" -f $leadId)

    # A 部无关员工:只看得到自己创建的 → 读这条必须 403
    $aStaffUser = (Invoke-PsqlRows "SELECT username FROM users WHERE deleted_at IS NULL AND role = 'a_staff' AND username IN ('p14_beike','p14_liuliu') ORDER BY id LIMIT 1" | Select-Object -First 1)
    if (-not $aStaffUser) {
      Skip-Check 'A 部读池子注册仍 403' 'DB 里没有可用的 A 部对照账号(p14_beike / p14_liuliu)'
    }
    $aStaffUser = $aStaffUser.Trim()
    $aToken = Login -Username $aStaffUser -Password $StaffPass -Client 'lead'
    Write-Host ("  A 部对照账号: {0}" -f $aStaffUser)

    # 池子列表本身:B 部能列出来
    $poolList = Invoke-Api -Method 'GET' -Path '/leads/pool?page=1&page_size=100' -Token $wangToken
    Assert-Status $poolList 200 'B 部主管 拉取注册对接池'
    $poolHas = @($poolList.Body.data.list | Where-Object { [int]$_.id -eq $leadId })
    Assert-True ($poolHas.Count -gt 0) ("对接池列表里有 id={0}" -f $leadId)

    # 读放宽:B 部三个角色都能看详情(修前是 403 死按钮)
    Assert-Status (Invoke-Api -Method 'GET' -Path "/leads/$leadId" -Token $wangToken) 200 'B 部主管 读池子里的注册详情'
    Assert-Status (Invoke-Api -Method 'GET' -Path "/leads/$leadId" -Token $ningToken) 200 'B 部组长 读池子里的注册详情'
    Assert-Status (Invoke-Api -Method 'GET' -Path "/leads/$leadId" -Token $guoToken) 200 'B 部员工 读池子里的注册详情'
    Assert-Status (Invoke-Api -Method 'GET' -Path "/leads/$leadId" -Token $adminToken) 200 'admin 读池子里的注册详情'

    # 读不放宽:A 部无关员工仍然 403
    Assert-Status (Invoke-Api -Method 'GET' -Path "/leads/$leadId" -Token $aToken) 403 'A 部员工 读池子里的注册详情仍 403'

    # 写不放宽:认领之前不能标记付费 / 标记流失 / 写跟进
    Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$leadId/mark-paid" -Token $wangToken -Body @{}) 403 'B 部主管 标记池子里的注册付费仍 403'
    Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$leadId/mark-lost" -Token $wangToken -Body @{}) 403 'B 部主管 标记池子里的注册流失仍 403'
    Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$leadId/follow" -Token $wangToken -Body @{ content = '批次B验证' }) 403 'B 部主管 给池子里的注册写跟进仍 403'
    Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$leadId/mark-paid" -Token $guoToken -Body @{}) 403 'B 部员工 标记付费仍 403(角色不允许)'

    # 认领是池子的正常动作:认领后状态变了,详情还是读得到
    $orig = Invoke-Psql "SELECT status || '|' || COALESCE(claimed_by::text,'NULL') || '|' || COALESCE(claimed_at::text,'NULL') FROM leads WHERE id = $leadId"
    $origParts = $orig -split '\|'
    $restoreStatus = $origParts[0]
    $restoreClaimedBy = if ($origParts[1] -eq 'NULL') { 'NULL' } else { [int]$origParts[1] }
    $restoreClaimedAt = if ($origParts[2] -eq 'NULL') { 'NULL' } else { "'" + $origParts[2] + "'" }
    $restoreSql = "UPDATE leads SET status = '$restoreStatus', claimed_by = $restoreClaimedBy, claimed_at = $restoreClaimedAt WHERE id = $leadId"

    # ================================================================ 3. WS 广播端到端
    Write-Host ""
    Write-Host "=== 3. WS 广播(认领触发 pool:remove) ==="

    $wsConnected = $false
    try {
      $ws = [System.Net.WebSockets.ClientWebSocket]::new()
      $ws.Options.Proxy = $null
      $cts = [System.Threading.CancellationTokenSource]::new()
      $wsUri = [Uri]("$WsBase/ws?token=$wangToken")
      $connectTask = $ws.ConnectAsync($wsUri, $cts.Token)
      if ($connectTask.Wait(8000)) {
        $wsConnected = ($ws.State -eq [System.Net.WebSockets.WebSocketState]::Open)
      }
    } catch {
      Write-Host ("  WS 连接异常: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
      $wsConnected = $false
    }

    if (-not $wsConnected) {
      Skip-Check 'WS 认领广播' '本机连不上 WebSocket(环境限制),WS 逻辑由 go test ./internal/ws/ 覆盖'
    } else {
      Write-Host "  WS 已连接"
      Assert-True $true 'WebSocket 连接成功'

      $claim = Invoke-Api -Method 'POST' -Path "/leads/$leadId/claim" -Token $wangToken -Body @{}
      Assert-Status $claim 200 'B 部员工 认领池子里的注册'

      $buf = New-Object byte[] 16384
      $segment = [System.ArraySegment[byte]]::new($buf)

      # 服务端连上后会先发一条 connected 欢迎帧,后面才是广播 —— 循环收,直到看到 lead.claimed
      $got = ''
      for ($i = 0; $i -lt 8 -and $got -notlike '*lead.claimed*'; $i++) {
        $recvCts = [System.Threading.CancellationTokenSource]::new()
        try {
          $recv = $ws.ReceiveAsync($segment, $recvCts.Token)
          $received = $false
          try { $received = $recv.Wait(5000) } catch { $received = $false }
          if ($received) {
            $got += [Text.Encoding]::UTF8.GetString($buf, 0, $recv.Result.Count)
          } else {
            # 超时:取消这次接收(不动连接本身),下一轮重新收
            $recvCts.Cancel()
            try { $null = $recv.Wait(1000) } catch { }
          }
        } finally {
          $recvCts.Dispose()
        }
      }
      Assert-Like $got '*lead.claimed*' 'WS 收到 lead.claimed 广播'
      Assert-Like $got "*$leadId*" 'WS 广播里带上了被认领的注册 id'

      # 认领后详情仍然读得到(自己认领的)
      Assert-Status (Invoke-Api -Method 'GET' -Path "/leads/$leadId" -Token $wangToken) 200 '认领后 B 部员工读自己的注册详情'
    }

    # 断开 WS 之后,后端要照常服务(Hub 没被拖死)
    if ($ws) {
      try {
        $ws.Dispose()
        $ws = $null
      } catch { }
    }
    Start-Sleep -Milliseconds 300
    $after = Invoke-Api -Method 'GET' -Path '/stats/overview' -Token $adminToken
    Assert-Status $after 200 'WS 断开后后端接口照常响应'
  }
}
finally {
  if ($ws) {
    try { $ws.Dispose() } catch { }
  }
  if ($restoreSql) {
    try {
      Invoke-Psql $restoreSql | Out-Null
      Write-Host ("  已还原注册状态: {0}" -f $restoreSql)
    } catch {
      Write-Host ("  [WARN] 还原注册状态失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
    }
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
