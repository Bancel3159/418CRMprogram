<#
  verify-scope-guards.ps1 —— 范围校验端到端验证

  覆盖:
    - 9 个看板接口(/stats/*)按可见范围过滤
    - 订单详情 / 人工绑定 / 删除
    - 付费标记 / 取消付费标记
    - 手动标记流失 / 激活

  做法:admin + 6 个 P14 种子账号分别登录,按 scope.go 的口径在 PowerShell 里
        独立重算"应该看到哪些 lead",再和接口返回逐项比对;写操作直接查 DB 行确认。
  副作用:插入 1 条临时订单(结束前删除)、付费标记成对抵消、流失状态测试后按原值还原。
          audit_logs 会留下本次测试的真实记录。
  退出码:0 = 全部通过;1 = 有断言失败或中途异常
#>
param(
  [string]$BaseUrl = 'http://127.0.0.1:8080/api/v1',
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

function Login {
  param([string]$Username, [string]$Password, [string]$Client)
  $r = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $Username; password = $Password; client = $Client }
  if ($r.Status -ne 200 -or $r.Body.code -ne 0) {
    throw ("登录失败 {0}(client={1}): HTTP {2} {3}" -f $Username, $Client, $r.Status, $r.Raw)
  }
  return $r.Body.data.access_token
}

function Get-AllItems {
  param([string]$Path, [string]$Token, [int]$PageSize = 100)
  $items = New-Object System.Collections.ArrayList
  $page = 1
  while ($true) {
    $sep = if ($Path.Contains('?')) { '&' } else { '?' }
    $r = Invoke-Api -Method 'GET' -Path "$Path${sep}page=$page&page_size=$PageSize" -Token $Token
    if ($r.Status -ne 200) { throw "拉取 $Path 失败: HTTP $($r.Status)" }
    $list = @($r.Body.data.list)
    foreach ($x in $list) { [void]$items.Add($x) }
    $total = [int]$r.Body.data.total
    if ($list.Count -eq 0 -or $items.Count -ge $total -or $page -ge 50) { break }
    $page++
  }
  return $items.ToArray()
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

# ---------------------------------------------------------------- 可见范围(独立重算,对照 scope.go)

function Get-Descendants {
  param([int]$RootId, $Users, [bool]$Recursive)
  $children = @{}
  foreach ($u in $Users) {
    if ($null -ne $u.superior_id -and $u.status -eq 'enabled') {
      $p = [int]$u.superior_id
      if (-not $children.ContainsKey($p)) { $children[$p] = New-Object System.Collections.ArrayList }
      [void]$children[$p].Add([int]$u.id)
    }
  }
  $out = New-Object System.Collections.ArrayList
  $visited = @{ $RootId = $true }
  $level = @($RootId)
  while ($level.Count -gt 0) {
    $next = New-Object System.Collections.ArrayList
    foreach ($p in $level) {
      if (-not $children.ContainsKey($p)) { continue }
      foreach ($c in $children[$p]) {
        if ($visited.ContainsKey($c)) { continue }
        $visited[$c] = $true
        [void]$out.Add($c)
        [void]$next.Add($c)
      }
    }
    if (-not $Recursive) { break }
    $level = @($next)
  }
  return $out.ToArray()
}

# 返回 null = 不限制(admin)
function Get-ScopeIds {
  param($User, $Users)
  if ($User.role -eq 'admin') { return $null }
  $ids = New-Object System.Collections.ArrayList
  [void]$ids.Add([int]$User.id)
  if ($User.role -eq 'a_manager' -or $User.role -eq 'b_manager') {
    $ids.AddRange([int[]](Get-Descendants -RootId ([int]$User.id) -Users $Users -Recursive $true))
  } elseif ($User.role -eq 'a_lead' -or $User.role -eq 'b_lead') {
    $ids.AddRange([int[]](Get-Descendants -RootId ([int]$User.id) -Users $Users -Recursive $false))
  }
  return $ids.ToArray()
}

function Test-InScope($Lead, $Ids) {
  if ($null -eq $Ids) { return $true }
  if ($Ids -contains [int]$Lead.creator_id) { return $true }
  if ($null -ne $Lead.claimed_by -and $Ids -contains [int]$Lead.claimed_by) { return $true }
  return $false
}

function Sum-Field($Rows, [string]$Field) {
  $s = 0
  foreach ($x in $Rows) { $s += [int]$x.$Field }
  return $s
}

# ---------------------------------------------------------------- DB 行状态读取

function Get-OrderState([int]$Id) {
  return Invoke-Psql "SELECT COALESCE(lead_id::text,'NULL') || '|' || attribution_status || '|' || COALESCE(attributed_by::text,'NULL') || '|' || COALESCE(deleted_at::text,'NULL') FROM orders WHERE id = $Id"
}

function Get-LeadPaidState([int]$Id) {
  return Invoke-Psql "SELECT paid_mark::text || '|' || COALESCE(paid_marked_by::text,'NULL') || '|' || COALESCE(paid_marked_at::text,'NULL') FROM leads WHERE id = $Id"
}

function Get-LeadLostState([int]$Id) {
  return Invoke-Psql "SELECT is_lost::text || '|' || COALESCE(lost_at::text,'NULL') || '|' || COALESCE(lost_reason,'') || '|' || COALESCE(reactivated_at::text,'NULL') FROM leads WHERE id = $Id"
}

# ================================================================ 主流程

$orderNo = $null
$restoreLead = $null

try {
  Write-Host "=== 1. 登录 ==="
  $adminToken = Login $AdminUser $AdminPass 'web'
  Write-Host "  admin 登录成功"

  $accounts = @(
    @{ u = 'p14_wangguan'; client = 'follow' },
    @{ u = 'p14_ningchuan'; client = 'follow' },
    @{ u = 'p14_guoyuan'; client = 'follow' },
    @{ u = 'p14_xingdong'; client = 'lead' },
    @{ u = 'p14_qingtian'; client = 'lead' },
    @{ u = 'p14_beike'; client = 'lead' }
  )
  $tokens = @{}
  foreach ($acc in $accounts) { $tokens[$acc.u] = Login $acc.u $StaffPass $acc.client }
  Write-Host ("  {0} 个种子账号登录成功" -f $accounts.Count)

  Write-Host ""
  Write-Host "=== 2. 拉取基准数据(admin 全量)==="
  $users = @(Get-AllItems -Path '/users' -Token $adminToken)
  $userByName = @{}
  foreach ($u in $users) { $userByName[$u.username] = $u }
  foreach ($acc in $accounts) {
    if (-not $userByName.ContainsKey($acc.u)) { throw "用户 $($acc.u) 不存在,先跑 seed_p14" }
  }
  $allLeads = @(Get-AllItems -Path '/leads' -Token $adminToken)
  $allOrders = @(Get-AllItems -Path '/orders' -Token $adminToken -PageSize 200)
  $games = Invoke-Api -Method 'GET' -Path '/games?page_size=100' -Token $adminToken
  if ($games.Status -ne 200 -or @($games.Body.data.list).Count -eq 0) { throw '拉取游戏列表失败或没有游戏' }
  $gameId = [int]@($games.Body.data.list)[0].id
  # B 部角色 id 直接查 DB:排行榜的 JOIN 不走 GORM 软删过滤
  $bRoleIds = @((Invoke-Psql "SELECT string_agg(id::text, ',') FROM users WHERE role IN ('b_staff','b_lead','b_manager')") -split ',' | Where-Object { $_ } | ForEach-Object { [int]$_ })
  # 软删用户:排行接口已补 users.deleted_at IS NULL(见 stats.go),
  # 离职同事既不占榜,也不该把他名下创建的 / 认领的 lead 算进合计
  $softUserIds = @()
  $softRows = Invoke-Psql "SELECT id::text FROM users WHERE deleted_at IS NOT NULL"
  if ($softRows) {
    $softUserIds = @($softRows -split "`r?`n" | Where-Object { $_.Trim() } | ForEach-Object { [int]$_.Trim() })
  }
  Write-Host ("  users={0} leads={1} orders={2} game_id={3} 软删用户={4}" -f $users.Count, $allLeads.Count, $allOrders.Count, $gameId, $softUserIds.Count)

  # ---------------------------------------------------------------- 3. 看板范围

  Write-Host ""
  Write-Host "=== 3. 看板范围(9 个 /stats/* 接口 × 7 个账号)==="
  $range = 'start=2020-01-01&end=2030-01-01'
  $checkList = @(@{ u = $AdminUser; t = $adminToken }) + ($accounts | ForEach-Object { @{ u = $_.u; t = $tokens[$_.u] } })

  foreach ($c in $checkList) {
    $name = $c.u
    $t = $c.t
    $user = $userByName[$name]
    $ids = Get-ScopeIds -User $user -Users $users
    $expected = @($allLeads | Where-Object { Test-InScope $_ $ids })
    $expAll = $expected.Count
    $expPending = @($expected | Where-Object { $_.status -eq 'pending' }).Count
    $expClaimed = @($expected | Where-Object { $_.status -eq 'claimed' }).Count
    $expArchived = @($expected | Where-Object { $_.status -eq 'archived' }).Count
    # 排行榜只列可见范围内、且**存活**的用户:lead 在范围内不代表 creator / claimer 在范围内,
    # 而离职同事(users.deleted_at IS NOT NULL)不占榜,名下 lead 也不计入合计
    $expStaff = @($expected | Where-Object {
        ($null -eq $ids -or $ids -contains [int]$_.creator_id) -and
        $softUserIds -notcontains [int]$_.creator_id
      }).Count
    $expMaintainer = @($expected | Where-Object {
        $null -ne $_.claimed_by -and $bRoleIds -contains [int]$_.claimed_by -and
        ($null -eq $ids -or $ids -contains [int]$_.claimed_by) -and
        $softUserIds -notcontains [int]$_.claimed_by
      }).Count
    Write-Host ("--- {0}({1}) 预期可见注册 {2} ---" -f $name, $user.role, $expAll)

    $ov = Invoke-Api -Method 'GET' -Path "/stats/overview?$range" -Token $t
    Assert-Status $ov 200 "$name /stats/overview"
    Assert-Eq $ov.Body.data.lead_count $expAll "$name overview.lead_count"
    Assert-Eq $ov.Body.data.pool_count $expPending "$name overview.pool_count"
    Assert-Eq $ov.Body.data.claimed_count $expClaimed "$name overview.claimed_count"
    Assert-Eq $ov.Body.data.archived_count $expArchived "$name overview.archived_count"

    $tr = Invoke-Api -Method 'GET' -Path "/stats/trend?$range" -Token $t
    Assert-Status $tr 200 "$name /stats/trend"
    Assert-Eq (Sum-Field @($tr.Body.data) 'count') $expAll "$name trend 合计"

    $bg = Invoke-Api -Method 'GET' -Path "/stats/by-game?$range" -Token $t
    Assert-Status $bg 200 "$name /stats/by-game"
    Assert-Eq (Sum-Field @($bg.Body.data) 'count') $expAll "$name by-game 合计"

    $bc = Invoke-Api -Method 'GET' -Path "/stats/by-channel?$range" -Token $t
    Assert-Status $bc 200 "$name /stats/by-channel"
    Assert-Eq (Sum-Field @($bc.Body.data) 'count') $expAll "$name by-channel 合计"

    $co = Invoke-Api -Method 'GET' -Path "/stats/by-country?$range" -Token $t
    Assert-Status $co 200 "$name /stats/by-country"
    $distinctCountries = @($expected | ForEach-Object { $_.player_country } | Sort-Object -Unique).Count
    if ($distinctCountries -le 20) {
      Assert-Eq (Sum-Field @($co.Body.data) 'count') $expAll "$name by-country 合计"
    } else {
      Assert-True ((Sum-Field @($co.Body.data) 'count') -le $expAll) "$name by-country 合计不超过总数(国家数 > 20,只取前 20)"
    }

    $fn = Invoke-Api -Method 'GET' -Path "/stats/funnel?$range" -Token $t
    Assert-Status $fn 200 "$name /stats/funnel"
    Assert-Eq $fn.Body.data.created $expAll "$name funnel.created"
    Assert-Eq $fn.Body.data.claimed $expClaimed "$name funnel.claimed"
    Assert-Eq $fn.Body.data.archived $expArchived "$name funnel.archived"
    Assert-Eq $fn.Body.data.active $expClaimed "$name funnel.active"

    $ts = Invoke-Api -Method 'GET' -Path "/stats/top-staff?$range&limit=100" -Token $t
    Assert-Status $ts 200 "$name /stats/top-staff"
    $tsRows = @($ts.Body.data)
    Assert-Eq (Sum-Field $tsRows 'lead_count') $expStaff "$name top-staff 合计(仅范围内 + 存活的创建人)"
    Assert-Eq @($tsRows | Where-Object { $softUserIds -contains [int]$_.user_id }).Count 0 "$name top-staff 不含软删用户"
    if ($null -ne $ids) {
      Assert-Eq @($tsRows | Where-Object { -not ($ids -contains [int]$_.user_id) }).Count 0 "$name top-staff 不含范围外用户"
    }

    $tm = Invoke-Api -Method 'GET' -Path "/stats/top-maintainer?limit=100" -Token $t
    Assert-Status $tm 200 "$name /stats/top-maintainer"
    $tmRows = @($tm.Body.data)
    Assert-Eq (Sum-Field $tmRows 'total_claimed') $expMaintainer "$name top-maintainer 合计"
    Assert-Eq @($tmRows | Where-Object { $softUserIds -contains [int]$_.user_id }).Count 0 "$name top-maintainer 不含软删用户"
    if ($null -ne $ids) {
      Assert-Eq @($tmRows | Where-Object { -not ($ids -contains [int]$_.user_id) }).Count 0 "$name top-maintainer 不含范围外用户"
    }

    $hr = Invoke-Api -Method 'GET' -Path "/stats/hourly?$range" -Token $t
    Assert-Status $hr 200 "$name /stats/hourly"
    Assert-Eq (Sum-Field @($hr.Body.data) 'count') $expAll "$name hourly 合计"
  }

  # ---------------------------------------------------------------- 4. 订单

  Write-Host ""
  Write-Host "=== 4. 订单详情 / 人工绑定 / 删除 ==="
  $bIds = Get-ScopeIds -User $userByName['p14_wangguan'] -Users $users
  $inB = @($allLeads | Where-Object { Test-InScope $_ $bIds })
  $outB = @($allLeads | Where-Object { -not (Test-InScope $_ $bIds) })
  if ($inB.Count -lt 2) { throw 'B 主管可见范围内不足 2 条注册,无法构造绑定样本' }
  if ($outB.Count -lt 1) { throw '找不到 B 主管范围外的注册,无法构造越权样本' }
  $inB1 = [int](@($inB | Where-Object { -not $_.paid_mark })[0].id)
  $inB2 = [int](@($inB | Where-Object { [int]$_.id -ne $inB1 })[0].id)
  $outB1 = [int]$outB[0].id
  Write-Host ("  样本:inB1={0} inB2={1} outB1={2}" -f $inB1, $inB2, $outB1)

  $orderNo = 'SCOPE-GUARD-' + [DateTime]::UtcNow.ToString('yyyyMMddHHmmss')
  $tmpId = [int](Invoke-Psql "INSERT INTO orders (lead_id, game_id, player_id, order_no, amount, currency, status, order_time, source, attribution_status, matched_lead_count, is_first_charge, remark, import_batch, created_at, updated_at) VALUES (NULL, $gameId, 'SCOPE-GUARD-PLAYER', '$orderNo', 1, 'CNY', 'pending', now(), 'manual', 'pending_attribution', 0, false, 'verify-scope-guards 临时行', 'verify-scope-guards', now(), now()) RETURNING id")
  Write-Host ("  临时订单 id={0} order_no={1}" -f $tmpId, $orderNo)

  $wang = $tokens['p14_wangguan']
  $ning = $tokens['p14_ningchuan']
  $guo = $tokens['p14_guoyuan']
  $beike = $tokens['p14_beike']
  $xing = $tokens['p14_xingdong']

  Assert-Status (Invoke-Api -Method 'GET' -Path "/orders/$tmpId" -Token $wang) 403 'B 主管 读未归属订单'
  Assert-Status (Invoke-Api -Method 'GET' -Path "/orders/$tmpId" -Token $adminToken) 200 'admin 读未归属订单'
  Assert-Status (Invoke-Api -Method 'PATCH' -Path "/orders/$tmpId/bind" -Token $wang -Body @{ lead_id = $inB1 }) 403 'B 主管 绑定未归属订单'
  Assert-Status (Invoke-Api -Method 'PATCH' -Path "/orders/$tmpId/bind" -Token $guo -Body @{ lead_id = $inB1 }) 403 'B 员工 绑定未归属订单'
  Assert-Eq (Get-OrderState $tmpId) 'NULL|pending_attribution|NULL|NULL' '越权绑定后订单未被改动'

  $bindOk = Invoke-Api -Method 'PATCH' -Path "/orders/$tmpId/bind" -Token $adminToken -Body @{ lead_id = $inB1 }
  Assert-Status $bindOk 200 'admin 绑定到范围内注册'
  Assert-Eq (Get-OrderState $tmpId) "$inB1|manual_attributed|$([int]$userByName[$AdminUser].id)|NULL" 'admin 绑定后 DB 行'

  Assert-Status (Invoke-Api -Method 'GET' -Path "/orders/$tmpId" -Token $ning) 200 'B 组长 读范围内订单'
  Assert-Status (Invoke-Api -Method 'GET' -Path "/orders/$tmpId" -Token $beike) 403 'A 员工 读 B 部订单'

  Assert-Status (Invoke-Api -Method 'PATCH' -Path "/orders/$tmpId/bind" -Token $ning -Body @{ lead_id = $outB1 }) 403 'B 组长 绑定到范围外注册'
  Assert-Eq (Get-OrderState $tmpId) "$inB1|manual_attributed|1|NULL" '越权改绑后订单未被改动'

  $bindOk2 = Invoke-Api -Method 'PATCH' -Path "/orders/$tmpId/bind" -Token $ning -Body @{ lead_id = $inB2 }
  Assert-Status $bindOk2 200 'B 组长 改绑到范围内注册'
  Assert-Eq (Get-OrderState $tmpId) "$inB2|manual_attributed|$([int]$userByName['p14_ningchuan'].id)|NULL" 'B 组长 改绑后 DB 行'

  $beikeIds = Get-ScopeIds -User $userByName['p14_beike'] -Users $users
  $beikeLead = @($allLeads | Where-Object { Test-InScope $_ $beikeIds })
  if ($beikeLead.Count -gt 0) {
    Assert-Status (Invoke-Api -Method 'PATCH' -Path "/orders/$tmpId/bind" -Token $beike -Body @{ lead_id = [int]$beikeLead[0].id }) 403 'A 员工 改绑 B 部订单'
  } else {
    Skip-Check 'A 员工 改绑 B 部订单' 'A 员工名下没有注册'
  }
  Assert-Status (Invoke-Api -Method 'PATCH' -Path "/orders/$tmpId/bind" -Token $adminToken -Body @{ lead_id = 99999999 }) 404 'admin 绑定到不存在的注册'

  Assert-Status (Invoke-Api -Method 'DELETE' -Path "/orders/$tmpId" -Token $wang) 403 'B 主管 删除订单'
  Assert-Eq (Get-OrderState $tmpId) "$inB2|manual_attributed|$([int]$userByName['p14_ningchuan'].id)|NULL" '越权删除后订单未被改动'
  Assert-Status (Invoke-Api -Method 'DELETE' -Path "/orders/$tmpId" -Token $adminToken) 200 'admin 删除订单'
  Assert-Like (Get-OrderState $tmpId) '*|*|*|*' 'admin 删除后 DB 行仍在(软删)'
  Assert-True ((Get-OrderState $tmpId) -notlike '*|NULL') 'admin 删除后 deleted_at 已写入'

  # 真实订单:范围外 / 范围内
  $outBLeadIds = @($outB | ForEach-Object { [int]$_.id })
  $outBOrder = @($allOrders | Where-Object { $null -ne $_.lead_id -and $outBLeadIds -contains [int]$_.lead_id })[0]
  if ($outBOrder) {
    Assert-Status (Invoke-Api -Method 'GET' -Path "/orders/$([int]$outBOrder.id)" -Token $wang) 403 "B 主管 读范围外订单 #$($outBOrder.id)"
    Assert-Status (Invoke-Api -Method 'GET' -Path "/orders/$([int]$outBOrder.id)" -Token $adminToken) 200 "admin 读范围外订单 #$($outBOrder.id)"
  } else {
    Skip-Check 'B 主管 读范围外订单' '没有归属到范围外注册的订单'
  }
  $guoIds = Get-ScopeIds -User $userByName['p14_guoyuan'] -Users $users
  $guoLeadIds = @($allLeads | Where-Object { Test-InScope $_ $guoIds } | ForEach-Object { [int]$_.id })
  $guoOrder = @($allOrders | Where-Object { $null -ne $_.lead_id -and $guoLeadIds -contains [int]$_.lead_id })[0]
  if ($guoOrder) {
    Assert-Status (Invoke-Api -Method 'GET' -Path "/orders/$([int]$guoOrder.id)" -Token $guo) 200 "B 员工 读自己认领的订单 #$($guoOrder.id)"
  } else {
    Skip-Check 'B 员工 读自己认领的订单' 'B 员工名下没有订单'
  }

  # ---------------------------------------------------------------- 5. 付费标记

  Write-Host ""
  Write-Host "=== 5. 付费标记 / 取消付费标记 ==="
  $origPaid = Get-LeadPaidState $inB1
  $outBPaid = Get-LeadPaidState $outB1
  Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$outB1/mark-paid" -Token $wang -Body @{}) 403 'B 主管 标记范围外注册'
  Assert-Eq (Get-LeadPaidState $outB1) $outBPaid '越权标记后范围外注册未被改动'
  Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$inB1/mark-paid" -Token $guo -Body @{}) 403 'B 员工 标记付费(角色不允许)'
  Assert-Eq (Get-LeadPaidState $inB1) $origPaid '员工越权后注册未被改动'
  Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$outB1/mark-paid" -Token $ning -Body @{}) 403 'B 组长 标记范围外注册(角色允许但范围不允许)'

  $markOk = Invoke-Api -Method 'POST' -Path "/leads/$inB1/mark-paid" -Token $wang -Body @{}
  Assert-Status $markOk 200 'B 主管 标记范围内注册'
  Assert-Like (Get-LeadPaidState $inB1) "true|$($userByName['p14_wangguan'].id)|*" '标记后 DB 行'

  $aIds = Get-ScopeIds -User $userByName['p14_xingdong'] -Users $users
  $outA = @($allLeads | Where-Object { -not (Test-InScope $_ $aIds) })
  if ($outA.Count -gt 0) {
    $outA1 = [int]$outA[0].id
    $outAPaid = Get-LeadPaidState $outA1
    Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$outA1/mark-paid" -Token $xing -Body @{}) 403 'A 主管 标记范围外注册'
    Assert-Eq (Get-LeadPaidState $outA1) $outAPaid 'A 主管越权后注册未被改动'
  } else {
    Skip-Check 'A 主管 标记范围外注册' '所有注册都在 A 主管范围内'
  }

  $unmarkOk = Invoke-Api -Method 'POST' -Path "/leads/$inB1/unmark-paid" -Token $wang -Body @{}
  Assert-Status $unmarkOk 200 'B 主管 取消范围内注册的付费标记'
  Assert-Eq (Get-LeadPaidState $inB1) $origPaid '取消后 DB 行回到原值'
  Assert-Status (Invoke-Api -Method 'POST' -Path '/leads/99999999/mark-paid' -Token $adminToken -Body @{}) 404 'admin 标记不存在的注册'

  # ---------------------------------------------------------------- 6. 流失 / 激活

  Write-Host ""
  Write-Host "=== 6. 手动标记流失 / 激活 ==="
  $origLost = Get-LeadLostState $inB1
  # 还原 SQL 用测试前的 DB 快照构造(is_lost|lost_at|lost_reason|reactivated_at)
  $lp = $origLost -split '\|'
  $rLostAt = if ($lp[1] -eq 'NULL') { 'NULL' } else { "'" + $lp[1] + "'" }
  $rReason = $lp[2].Replace("'", "''")
  $rReactAt = if ($lp[3] -eq 'NULL') { 'NULL' } else { "'" + $lp[3] + "'" }
  $restoreLead = @{
    id    = $inB1
    state = $origLost
    sql   = "UPDATE leads SET is_lost = $($lp[0]), lost_at = $rLostAt, lost_reason = '$rReason', reactivated_at = $rReactAt WHERE id = $inB1"
  }
  $outBLost = Get-LeadLostState $outB1
  Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$outB1/mark-lost" -Token $wang -Body @{}) 403 'B 主管 标记范围外注册流失'
  Assert-Eq (Get-LeadLostState $outB1) $outBLost '越权标记流失后范围外注册未被改动'
  Assert-Status (Invoke-Api -Method 'POST' -Path "/leads/$inB1/mark-lost" -Token $ning -Body @{}) 403 'B 组长 标记流失(角色不允许)'
  Assert-Eq (Get-LeadLostState $inB1) $origLost '组长越权后注册未被改动'

  $lostOk = Invoke-Api -Method 'POST' -Path "/leads/$inB1/mark-lost" -Token $wang -Body @{}
  Assert-Status $lostOk 200 'B 主管 标记范围内注册流失'
  Assert-Like (Get-LeadLostState $inB1) 'true|*|manual|*' '标记流失后 DB 行'

  $activeOk = Invoke-Api -Method 'POST' -Path "/leads/$inB1/mark-active" -Token $wang -Body @{}
  Assert-Status $activeOk 200 'B 主管 标记范围内注册激活'
  Assert-Like (Get-LeadLostState $inB1) 'false|NULL||*' '标记激活后 DB 行'
  Assert-Status (Invoke-Api -Method 'POST' -Path '/leads/99999999/mark-lost' -Token $adminToken -Body @{}) 404 'admin 标记不存在的注册流失'

  # ---------------------------------------------------------------- 7. 审计留痕

  Write-Host ""
  Write-Host "=== 7. 审计留痕 ==="
  $actions = Invoke-Psql "SELECT string_agg(DISTINCT action, ',') FROM audit_logs WHERE created_at > now() - interval '15 minutes' AND action IN ('order_bind','lead_paid_mark','lead_paid_unmark')"
  foreach ($a in @('order_bind', 'lead_paid_mark', 'lead_paid_unmark')) {
    Assert-True ($actions -split ',' -contains $a) "audit_logs 有 $a 记录"
  }
}
finally {
  if ($orderNo) {
    try {
      Invoke-Psql "DELETE FROM orders WHERE order_no = '$orderNo'" | Out-Null
      Write-Host ("  已清理临时订单 {0}" -f $orderNo)
    } catch {
      Write-Host ("  [WARN] 清理临时订单失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
    }
  }
  if ($restoreLead -and $restoreLead['sql']) {
    try {
      Invoke-Psql $restoreLead['sql'] | Out-Null
      Write-Host ("  已还原注册 {0} 的流失状态" -f $restoreLead['id'])
    } catch {
      Write-Host ("  [WARN] 还原流失状态失败: {0}" -f $_.Exception.Message) -ForegroundColor Yellow
    }
  }
}

if ($restoreLead) {
  Assert-Eq (Get-LeadLostState $restoreLead['id']) $restoreLead['state'] '流失状态已还原为测试前的值'
}

Write-Host ""
Write-Host ("=== 汇总:断言 {0} 项,失败 {1} 项,跳过 {2} 项 ===" -f $script:Checks, $script:Failures, $script:Skips)
if ($script:Failures -gt 0) {
  Write-Host "结果:失败" -ForegroundColor Red
  exit 1
}
Write-Host "结果:通过"
exit 0
