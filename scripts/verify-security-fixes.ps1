<#
  verify-security-fixes.ps1 —— 安全 4 项端到端验证(2026-12-14)

  覆盖:
    1. /uploads:必须带 JWT 才能下载;目录一律 404(不列目录);路径穿越拿不到文件
    2. CORS:白名单外的 Origin 拿不到 CORS 头(预检 403);白名单内的正常放行
    3. 登录限流:连续失败到上限就锁(429);登录成功清零;Redis 键最后清干净
    4. webhook:负数金额拒收、状态识别不出拒收(不再默认 paid);正常订单照收

  副作用:临时上传文件与临时订单在结束前删掉;登录限流用的 Redis 键也删掉
  (不清的话会把 admin 锁 15 分钟,后面的验证脚本全部登不进去)。
  退出码:0 = 全部通过;1 = 有断言失败或中途异常
#>
param(
  [string]$BaseUrl = 'http://127.0.0.1:8080/api/v1',
  [string]$AdminUser = 'admin',
  [string]$AdminPass = 'admin123',
  [string]$PgContainer = 'crm-postgres',
  [string]$PgUser = 'crm',
  [string]$PgDb = 'crm_db',
  [string]$RedisContainer = 'crm-redis'
)

$ErrorActionPreference = 'Stop'

# 共用的 DB / Redis 调用(本机走 docker,CI 走直连)
. (Join-Path $PSScriptRoot 'lib\db.ps1')
$script:Checks = 0
$script:Failures = 0

# ---------------------------------------------------------------- HTTP / DB / Redis

function Invoke-Api {
  param(
    [Parameter(Mandatory = $true)][string]$Method,
    [Parameter(Mandatory = $true)][string]$Path,
    [string]$Token,
    $Body,
    [hashtable]$Headers,
    # /uploads 不在 /api/v1 下面(与上传器返回的 URL 前缀一致),要单独指定根地址
    [string]$RootBase
  )
  $base = if ($RootBase) { $RootBase } else { $BaseUrl }
  $hdr = @{}
  if ($Token) { $hdr['Authorization'] = "Bearer $Token" }
  if ($Headers) { foreach ($k in $Headers.Keys) { $hdr[$k] = $Headers[$k] } }
  $reqArgs = @{
    Uri             = "$base$Path"
    Method          = $Method
    Headers         = $hdr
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
    return [pscustomobject]@{ Status = [int]$resp.StatusCode; Body = $obj; Raw = $resp.Content; Headers = $resp.Headers }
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
    $h = @{}
    if ($ex.Response -and $ex.Response.Headers) {
      foreach ($k in $ex.Response.Headers.Keys) { $h[$k] = $ex.Response.Headers[$k] }
    }
    return [pscustomobject]@{ Status = $code; Body = $obj; Raw = $raw; Headers = $h }
  }
}

function Invoke-Psql {
  param([Parameter(Mandatory = $true)][string]$Sql)
  return Invoke-CrmPsql -Sql $Sql -Container $PgContainer -User $PgUser -DbName $PgDb
}

function Remove-RedisKeys {
  param([string[]]$Keys)
  Remove-CrmRedisKeys -Keys $Keys -Container $RedisContainer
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

# ================================================================== 主流程

$stamp = [DateTime]::UtcNow.ToString('yyyyMMddHHmmss')
$limitUser = "SEC-LIMIT-$stamp"
$uploadedPath = ''
$uploadedPath2 = ''
$tmpOrders = @()
$redisKeys = @(
  "crm:login:fail:user:$limitUser", "crm:login:lock:user:$limitUser",
  "crm:login:fail:user:$limitUser-x", "crm:login:lock:user:$limitUser-x",
  "crm:login:fail:user:$($AdminUser.ToLower())", "crm:login:lock:user:$($AdminUser.ToLower())",
  "crm:login:fail:ip:127.0.0.1", "crm:login:lock:ip:127.0.0.1"
)

try {
  Write-Host "=== 1. 登录 ==="
  $login = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = $AdminPass; client = 'web' }
  if ($login.Status -ne 200 -or $login.Body.code -ne 0) { throw "登录失败: HTTP $($login.Status) $($login.Raw)" }
  $token = $login.Body.data.access_token
  Write-Host "  admin 登录成功"

  # ---------------------------------------------------------------- 2. /uploads 鉴权

  Write-Host ""
  Write-Host "=== 2. /uploads 必须鉴权 + 不列目录 ==="

  # 上传一张 1x1 PNG 当测试文件
  # ⚠️ 用 GetTempPath() 而不是 $env:TEMP —— 后者在 Linux(CI)上不存在
  $png = [Convert]::FromBase64String('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==')
  $tmpPng = Join-Path ([System.IO.Path]::GetTempPath()) "sec-upload-$stamp.png"
  [System.IO.File]::WriteAllBytes($tmpPng, $png)
  # ⚠️ 不用 curl.exe(Linux 上没有),用 HttpClient 发 multipart(两边都能跑)
  Add-Type -AssemblyName System.Net.Http
  $client = New-Object System.Net.Http.HttpClient
  try {
    $client.DefaultRequestHeaders.Authorization = New-Object System.Net.Http.Headers.AuthenticationHeaderValue('Bearer', $token)
    $form = New-Object System.Net.Http.MultipartFormDataContent
    $bytes = [System.IO.File]::ReadAllBytes($tmpPng)
    $fileContent = New-Object System.Net.Http.ByteArrayContent(, $bytes)
    $fileContent.Headers.ContentType = New-Object System.Net.Http.Headers.MediaTypeHeaderValue('image/png')
    $form.Add($fileContent, 'file', 'sec.png')
    $resp = $client.PostAsync("$BaseUrl/upload/single", $form).Result
    $up = $resp.Content.ReadAsStringAsync().Result
  } finally {
    $client.Dispose()
  }
  $upObj = $up | ConvertFrom-Json
  if (-not $upObj -or $upObj.code -ne 0) { throw "上传失败: $up" }
  $uploadedPath = $upObj.data.path
  Write-Host "  临时上传文件: $uploadedPath"

  # ---- 上传地址是**配置驱动**的 ----
  # 配了 CRM_SERVER_BASE_URL → 返回带域名的完整地址(外部消费方能直接用)
  # 没配 → 返回 /uploads 相对路径(同源客户端照旧能用,不多一次跨域预检)
  $expectBase = ''
  if ($env:CRM_SERVER_BASE_URL) { $expectBase = $env:CRM_SERVER_BASE_URL.TrimEnd('/') }
  $upUrl = [string]$upObj.data.url
  Assert-True ([bool]$upUrl) '上传响应里有 url'
  Assert-True (-not ([string]$upObj.data.path).StartsWith('http')) 'path 是相对路径(存库用)'
  if ($expectBase) {
    Assert-True ($upUrl.StartsWith("$expectBase/uploads/")) "url 带域名($upUrl)"
  } else {
    Assert-True ($upUrl.StartsWith('/uploads/')) "url 是相对路径($upUrl)"
  }

  # ---- naive-ui 的 n-upload 默认表单字段名是 "file"(单数),web 端用 "files"(复数) ----
  # 后端两个都要收,不然桌面端拖拽上传永远「没有文件」
  $client2 = New-Object System.Net.Http.HttpClient
  try {
    $client2.DefaultRequestHeaders.Authorization = New-Object System.Net.Http.Headers.AuthenticationHeaderValue('Bearer', $token)
    $form2 = New-Object System.Net.Http.MultipartFormDataContent
    $bc2 = New-Object System.Net.Http.ByteArrayContent(, $bytes)
    $bc2.Headers.ContentType = New-Object System.Net.Http.Headers.MediaTypeHeaderValue('image/png')
    $form2.Add($bc2, 'file', 'sec-single-field.png')
    $resp2 = $client2.PostAsync("$BaseUrl/upload", $form2).Result
    $up2 = ($resp2.Content.ReadAsStringAsync().Result) | ConvertFrom-Json
  } finally {
    $client2.Dispose()
  }
  Assert-Eq $up2.code 0 '上传接口也收 "file" 字段(naive-ui 默认字段名)'
  if ($up2 -and $up2.code -eq 0) { $uploadedPath2 = [string]$up2.data.files[0].path }

  # ---- 静态:写盘有重试;URL 前缀由配置拼(不是写死 "/uploads") ----
  $repoRoot = Split-Path -Parent $PSScriptRoot
  $uploadGo = Get-Content (Join-Path $repoRoot 'backend/internal/storage/upload.go') -Raw
  Assert-True ($uploadGo -match 'writeWithRetry') '写盘失败会重试(writeWithRetry)'
  Assert-True ($uploadGo -match 'saveRetryAttempts\s*=\s*[0-9]') '重试次数是常量(可调)'
  $mainGo = Get-Content (Join-Path $repoRoot 'backend/cmd/server/main.go') -Raw
  Assert-True ($mainGo -match 'storage\.URLPrefix\(cfg\.Server\.BaseURL') '上传 URL 前缀由 CRM_SERVER_BASE_URL 拼'
  Assert-True ($mainGo -notmatch 'NewUploader\("\./uploads",\s*"/uploads"\)') '不再写死 "/uploads" 前缀'
  $uploadApiGo = Get-Content (Join-Path $repoRoot 'backend/internal/api/upload.go') -Raw
  Assert-True ($uploadApiGo -match 'form\.File\["files"\]') '多文件上传收 "files" 字段'
  Assert-True ($uploadApiGo -match 'form\.File\["file"\]') '多文件上传也收 "file" 字段'

  # /uploads 不在 /api/v1 下面(与上传器返回的 URL 前缀一致)
  $rootBase = $BaseUrl -replace '/api/v1$', ''

  $noAuth = Invoke-Api -Method 'GET' -Path "/uploads/$uploadedPath" -RootBase $rootBase
  Assert-Status $noAuth 401 '不带 token 下载文件被拒'
  $withAuth = Invoke-Api -Method 'GET' -Path "/uploads/$uploadedPath" -Token $token -RootBase $rootBase
  Assert-Status $withAuth 200 '带 token 下载文件成功'
  Assert-True ($withAuth.Raw.Length -gt 0) "文件内容非空($($withAuth.Raw.Length) 字节)"

  $dirList = Invoke-Api -Method 'GET' -Path '/uploads/' -Token $token -RootBase $rootBase
  Assert-Status $dirList 404 '目录列举被拒(/uploads/ → 404)'

  $subDir = ((Split-Path $uploadedPath -Parent) -replace '\\', '/')
  $subDirList = Invoke-Api -Method 'GET' -Path "/uploads/$subDir/" -Token $token -RootBase $rootBase
  Assert-Status $subDirList 404 '子目录列举被拒'

  # 路径穿越:编码过的 ../ 绕不过去
  $traversal = Invoke-Api -Method 'GET' -Path '/uploads/%2e%2e%2f%2e%2e%2f.env' -Token $token -RootBase $rootBase
  Assert-True ($traversal.Status -ne 200) "路径穿越拿不到文件(HTTP $($traversal.Status))"
  Assert-True (-not ("$($traversal.Raw)" -like '*CRM_JWT_SECRET*')) '路径穿越没泄漏 .env 内容'

  # ---------------------------------------------------------------- 3. CORS 白名单

  Write-Host ""
  Write-Host "=== 3. CORS 白名单 ==="
  $evil = Invoke-Api -Method 'GET' -Path '/auth/me' -Token $token -Headers @{ Origin = 'https://evil.example.com' }
  $evilOrigin = $evil.Headers['Access-Control-Allow-Origin']
  Assert-True ([string]::IsNullOrEmpty($evilOrigin)) "白名单外的 Origin 拿不到 CORS 头(实际 '$evilOrigin')"

  $evilPre = Invoke-Api -Method 'OPTIONS' -Path '/orders' -Headers @{ Origin = 'https://evil.example.com'; 'Access-Control-Request-Method' = 'GET' }
  Assert-Status $evilPre 403 '白名单外的预检被拒(403)'

  $good = Invoke-Api -Method 'GET' -Path '/auth/me' -Token $token -Headers @{ Origin = 'http://127.0.0.1:5273' }
  Assert-Eq $good.Headers['Access-Control-Allow-Origin'] 'http://127.0.0.1:5273' '白名单内的 Origin 正常放行'
  Assert-Eq $good.Headers['Access-Control-Allow-Credentials'] 'true' '白名单内带 Allow-Credentials'

  $goodPre = Invoke-Api -Method 'OPTIONS' -Path '/orders' -Headers @{ Origin = 'http://127.0.0.1:5273'; 'Access-Control-Request-Method' = 'GET' }
  Assert-Status $goodPre 204 '白名单内的预检通过(204)'

  # ---------------------------------------------------------------- 4. 登录限流

  Write-Host ""
  Write-Host "=== 4. 登录限流 ==="
  $failLimit = 5
  $lastStatus = 0
  for ($i = 1; $i -le $failLimit; $i++) {
    $r = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $limitUser; password = 'wrong-password' }
    $lastStatus = $r.Status
  }
  Assert-True ($lastStatus -eq 200) "前 $failLimit 次失败仍是 HTTP 200(业务失败)(实际 $lastStatus)"

  $locked = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $limitUser; password = 'wrong-password' }
  Assert-Status $locked 429 "第 $($failLimit + 1) 次被锁(429)"

  # IP 维度不应该这么快触发(阈值 30)
  $ipLocked = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = "$limitUser-x"; password = 'wrong-password' }
  Assert-True ($ipLocked.Status -ne 429) "IP 维度没被误触发(HTTP $($ipLocked.Status))"

  # 登录成功要清零:admin 错 1 次 → 正确密码登录 → 再错 4 次都不该被锁
  $adminFail1 = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = 'wrong-password' }
  Assert-True ($adminFail1.Status -eq 200) 'admin 错一次密码没被拒(第 1 次)'
  $adminOk = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = $AdminPass; client = 'web' }
  Assert-Status $adminOk 200 'admin 正确密码登录成功(计数清零)'
  $stillOk = $true
  for ($i = 1; $i -le ($failLimit - 1); $i++) {
    $r = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = 'wrong-password' }
    if ($r.Status -eq 429) { $stillOk = $false }
  }
  Assert-True $stillOk '登录成功清零后,再错几次也不会被锁'

  # ---------------------------------------------------------------- 5. webhook 金额 / 状态

  Write-Host ""
  Write-Host "=== 5. webhook:负数金额 / 状态识别 ==="
  # 动态找一个配了 webhook 密钥的游戏(本机是 TEST,CI 里是 P14 那几个)
  $whRow = Invoke-Psql "SELECT code || '|' || (partner_config->>'hmac_secret') FROM games WHERE partner_type = 'webhook' AND deleted_at IS NULL AND partner_config->>'hmac_secret' IS NOT NULL ORDER BY id LIMIT 1"
  if (-not $whRow) { throw "找不到配了 webhook 密钥的游戏" }
  $whParts = $whRow -split '\|'
  $whCode = $whParts[0]
  $secret = $whParts[1]
  Write-Host "  用游戏 $whCode 做 webhook 验证"

  # HMAC 必须签在**真正发出去的字节**上,所以这里自己拼字节直接发
  function Invoke-WebhookRaw([string]$Json) {
    $bytes = [Text.Encoding]::UTF8.GetBytes($Json)
    $hmac = [System.Security.Cryptography.HMACSHA256]::new([Text.Encoding]::UTF8.GetBytes($secret))
    $sig = ([BitConverter]::ToString($hmac.ComputeHash($bytes))).Replace('-', '').ToLower()
    $hdr = @{ 'X-Signature' = "sha256=$sig" }
    try {
      $resp = Invoke-WebRequest -Uri "$BaseUrl/orders/webhook/$whCode" -Method POST -Body $bytes -ContentType 'application/json; charset=utf-8' -Headers $hdr -UseBasicParsing -TimeoutSec 30
      $obj = $resp.Content | ConvertFrom-Json
      return [pscustomobject]@{ Status = [int]$resp.StatusCode; Body = $obj; Raw = $resp.Content }
    } catch {
      $code = 0
      $raw = ''
      if ($_.Exception.Response) {
        $code = [int]$_.Exception.Response.StatusCode
        try {
          $reader = New-Object System.IO.StreamReader($_.Exception.Response.GetResponseStream(), [Text.Encoding]::UTF8)
          $raw = $reader.ReadToEnd()
          $reader.Dispose()
        } catch { $raw = $_.Exception.Message }
      } else { $raw = $_.Exception.Message }
      $obj = $null
      try { if ($raw) { $obj = $raw | ConvertFrom-Json } } catch { $obj = $null }
      return [pscustomobject]@{ Status = $code; Body = $obj; Raw = $raw }
    }
  }

  # 5.1 负数金额
  $negNo = "SEC-NEG-$stamp"
  $tmpOrders += $negNo
  $negJson = (@{ orders = @(@{ order_no = $negNo; player_id = "SEC-PLAYER-$stamp"; amount = -50; status = 'paid'; order_time = '2026-12-14 10:00:00' }) } | ConvertTo-Json -Depth 6 -Compress)
  $neg = Invoke-WebhookRaw $negJson
  Assert-Status $neg 200 'webhook 负数金额请求本身返回 200'
  Assert-Eq $neg.Body.data.failed 1 '负数金额:failed = 1'
  Assert-True (("$($neg.Body.data.errors)" -like '*负数*')) "负数金额:错误信息说明了原因($($neg.Body.data.errors))"
  $negRows = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE order_no = '$negNo' AND deleted_at IS NULL")
  Assert-Eq $negRows 0 '负数金额:库里没有这一行'

  # 5.2 状态识别不出
  $badNo = "SEC-BADSTATUS-$stamp"
  $tmpOrders += $badNo
  $badJson = (@{ orders = @(@{ order_no = $badNo; player_id = "SEC-PLAYER-$stamp"; amount = 30; status = '已支付'; order_time = '2026-12-14 10:00:00' }) } | ConvertTo-Json -Depth 6 -Compress)
  $bad = Invoke-WebhookRaw $badJson
  Assert-Status $bad 200 'webhook 状态异常请求本身返回 200'
  Assert-Eq $bad.Body.data.failed 1 '状态识别不出:failed = 1'
  Assert-True (("$($bad.Body.data.errors)" -like '*status*')) "状态识别不出:错误信息说明了原因($($bad.Body.data.errors))"
  $badRows = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE order_no = '$badNo' AND deleted_at IS NULL")
  Assert-Eq $badRows 0 '状态识别不出:库里没有这一行'

  # 5.3 正常订单照收
  $okNo = "SEC-OK-$stamp"
  $tmpOrders += $okNo
  $okJson = (@{ orders = @(@{ order_no = $okNo; player_id = "SEC-PLAYER-$stamp"; amount = 66; status = 'paid'; order_time = '2026-12-14 10:00:00' }) } | ConvertTo-Json -Depth 6 -Compress)
  $ok = Invoke-WebhookRaw $okJson
  Assert-Eq $ok.Body.data.inserted 1 '正常订单照收(inserted = 1)'
  $okRows = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE order_no = '$okNo' AND deleted_at IS NULL")
  Assert-Eq $okRows 1 '正常订单已入库'

  # ---------------------------------------------------------------- 6. 清理

  Write-Host ""
  Write-Host "=== 6. 清理临时数据 ==="
  if ($tmpOrders.Count -gt 0) {
    $list = ($tmpOrders | ForEach-Object { "'$_'" }) -join ','
    Invoke-Psql "DELETE FROM orders WHERE order_no IN ($list)" | Out-Null
    Write-Host "  已删除临时订单 $($tmpOrders.Count) 笔"
  }
  if ($uploadedPath) {
    # 上传目录在仓库的 backend/uploads 下(跟着脚本位置走,CI 里也是同一个相对路径)
    $uploadRoot = Join-Path (Split-Path -Parent $PSScriptRoot) 'backend/uploads'
    Remove-Item -LiteralPath (Join-Path $uploadRoot $uploadedPath) -ErrorAction SilentlyContinue
    Write-Host "  已删除临时上传文件"
  }
  if ($uploadedPath2) {
    $uploadRoot2 = Join-Path (Split-Path -Parent $PSScriptRoot) 'backend/uploads'
    Remove-Item -LiteralPath (Join-Path $uploadRoot2 $uploadedPath2) -ErrorAction SilentlyContinue
    Write-Host "  已删除临时上传文件(单字段名那次)"
  }
  # 登录限流的 Redis 键必须清掉,否则 admin 会被锁 15 分钟
  Remove-RedisKeys $redisKeys
  Write-Host "  已清掉登录限流的 Redis 键"

  # ---------------------------------------------------------------- 7. 收尾断言

  Write-Host ""
  $after = Invoke-Api -Method 'POST' -Path '/auth/login' -Body @{ username = $AdminUser; password = $AdminPass; client = 'web' }
  Assert-Status $after 200 '清理后 admin 仍能正常登录(限流没留下坑)'

  $left = [int](Invoke-Psql "SELECT count(*) FROM orders WHERE order_no LIKE 'SEC-%-$stamp' AND deleted_at IS NULL")
  Assert-Eq $left 0 '临时订单残留 0 行'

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
  # 出异常也要清 Redis 键,别把 admin 锁住
  try { Remove-RedisKeys $redisKeys } catch {}
  exit 1
}
