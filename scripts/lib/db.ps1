# scripts/lib/db.ps1 —— 验证脚本共用的数据库 / Redis 调用
#
# dot-source 用法(每个脚本开头一行):
#   . (Join-Path $PSScriptRoot 'lib\db.ps1')
#
# 两种模式:
#   1) 本机默认:docker exec crm-postgres psql -U crm -d crm_db ...
#      (PG / Redis 都跑在 docker-compose 的容器里)
#   2) 直连模式(CI / 没有 docker CLI 的环境):设 CRM_PSQL_MODE=direct,
#      再给 CRM_PGHOST / CRM_PGPORT / CRM_PGUSER / CRM_PGPASSWORD / CRM_PGDATABASE
#      (以及可选的 CRM_REDIS_HOST / CRM_REDIS_PORT)
#
# ⚠️ CI 里 service 容器没有 docker CLI,只能走直连模式。

# Get-PsqlCommand 组出 psql 的可执行文件 + 参数
function Get-PsqlCommand {
  param(
    [string]$Container = 'crm-postgres',
    [string]$User = 'crm',
    [string]$DbName = 'crm_db',
    [string]$Separator = ''
  )
  $common = @('-q', '-t', '-A')
  if ($Separator) { $common += @('-F', $Separator) }
  $common += @('-v', 'ON_ERROR_STOP=1')

  if ($env:CRM_PSQL_MODE -eq 'direct') {
    $env:PGPASSWORD = $env:CRM_PGPASSWORD
    return @{
      Exe  = 'psql'
      Args = @('-h', $env:CRM_PGHOST, '-p', $env:CRM_PGPORT, '-U', $env:CRM_PGUSER, '-d', $env:CRM_PGDATABASE) + $common
    }
  }
  return @{
    Exe  = 'docker'
    Args = @('exec', $Container, 'psql', '-U', $User, '-d', $DbName) + $common
  }
}

# Invoke-CrmPsql 执行一条 SQL(失败就抛)
function Invoke-CrmPsql {
  param(
    [Parameter(Mandatory = $true)][string]$Sql,
    [string]$Container = 'crm-postgres',
    [string]$User = 'crm',
    [string]$DbName = 'crm_db',
    [string]$Separator = ''
  )
  $cmd = Get-PsqlCommand -Container $Container -User $User -DbName $DbName -Separator $Separator
  $out = & $cmd.Exe @($cmd.Args) -c $Sql
  if ($LASTEXITCODE -ne 0) { throw "psql 失败(exit=$LASTEXITCODE): $Sql" }
  return (($out | Out-String).Trim())
}

# Invoke-CrmPsqlExpectFail 执行一条**应该失败**的 SQL,不抛异常
#
# ⚠️ 必须把 ErrorActionPreference 临时降成 Continue:
#    psql 的报错走 stderr,PS 5.1 在 Stop 模式下会把原生命令的 stderr 当成终止错误,
#    脚本会在断言之前就挂掉。
function Invoke-CrmPsqlExpectFail {
  param(
    [Parameter(Mandatory = $true)][string]$Sql,
    [string]$Container = 'crm-postgres',
    [string]$User = 'crm',
    [string]$DbName = 'crm_db',
    [string]$Separator = ''
  )
  $prev = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    $cmd = Get-PsqlCommand -Container $Container -User $User -DbName $DbName -Separator $Separator
    $out = & $cmd.Exe @($cmd.Args) -c $Sql 2>&1
    $code = $LASTEXITCODE
    return [pscustomobject]@{ ExitCode = $code; Output = (($out | Out-String).Trim()) }
  } finally {
    $ErrorActionPreference = $prev
  }
}

# Remove-CrmRedisKeys 删掉若干 Redis key(登录限流清理用)
function Remove-CrmRedisKeys {
  param(
    [string[]]$Keys,
    [string]$Container = 'crm-redis'
  )
  foreach ($k in $Keys) {
    if (-not $k) { continue }
    if ($env:CRM_PSQL_MODE -eq 'direct') {
      & redis-cli -h $env:CRM_REDIS_HOST -p $env:CRM_REDIS_PORT DEL $k | Out-Null
    } else {
      & docker exec $Container redis-cli DEL $k | Out-Null
    }
  }
}
