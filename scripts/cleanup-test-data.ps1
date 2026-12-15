<#
  cleanup-test-data.ps1 —— 清掉验证脚本产生的测试残留(硬删)

  为什么需要:
    验证脚本删临时模板 / 视图 / 注册走的是 API DELETE,而那是**软删**
    (GORM DeletedAt)—— 行还躺在表里,重复跑就堆积垃圾行(见 AGENTS.md 7.11)。
    本机跑几轮之后:upload_templates 软删 17 行、list_views 软删 24 行。
    这里按**测试前缀**硬删,只动验证脚本造出来的数据。

  清理范围(全部是验证脚本用的固定前缀):
    upload_templates : FC- / UI验证- / UI% / PROBE- / ZZ日期验证-
    list_views       : FC- / ZZ日期验证- / PROBE-
    leads            : FC-TEST- / UI-CHECK- / UIVRFY- / UPLIMG- / SCOPE
    orders           : FC-TEST- / SCOPE- / SEC-

  ⚠️ 真实数据不会命中这些前缀;脚本跑完会打印各表剩余的软删行数,便于核对。

  用法: pwsh ./scripts/cleanup-test-data.ps1
  退出码:0 = 清理完成;1 = 清理失败
#>
param(
  [string]$PgContainer = 'crm-postgres',
  [string]$PgUser = 'crm',
  [string]$PgDb = 'crm_db'
)

$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot 'lib\db.ps1')

$targets = @(
  @{ Table = 'upload_templates'; Where = "name LIKE 'FC-%' OR name LIKE 'UI验证-%' OR name LIKE 'UI%' OR name LIKE 'PROBE-%' OR name LIKE 'ZZ日期验证-%'" },
  @{ Table = 'list_views';       Where = "name LIKE 'FC-%' OR name LIKE 'ZZ日期验证-%' OR name LIKE 'PROBE-%'" },
  @{ Table = 'leads';            Where = "player_id LIKE 'FC-TEST-%' OR player_id LIKE 'UI-CHECK-%' OR player_id LIKE 'UIVRFY-%' OR player_id LIKE 'UPLIMG-%' OR player_id LIKE 'SCOPE%'" },
  @{ Table = 'orders';           Where = "order_no LIKE 'FC-TEST-%' OR order_no LIKE 'SCOPE-%' OR order_no LIKE 'SEC-%' OR player_id LIKE 'FC-TEST-%'" }
)

Write-Host ""
Write-Host "=== 清理验证脚本残留 ==="

foreach ($t in $targets) {
  try {
    $before = Invoke-CrmPsql -Sql "SELECT count(*) FROM $($t.Table) WHERE $($t.Where)" -Container $PgContainer -User $PgUser -DbName $PgDb
    if ([int]$before -gt 0) {
      Invoke-CrmPsql -Sql "DELETE FROM $($t.Table) WHERE $($t.Where)" -Container $PgContainer -User $PgUser -DbName $PgDb | Out-Null
      $after = Invoke-CrmPsql -Sql "SELECT count(*) FROM $($t.Table) WHERE $($t.Where)" -Container $PgContainer -User $PgUser -DbName $PgDb
      Write-Host ("  {0}: 删掉 {1} 行(剩 {2})" -f $t.Table, $before, $after)
    } else {
      Write-Host ("  {0}: 无残留" -f $t.Table)
    }
  } catch {
    Write-Host ("  [WARN] 清理 {0} 失败: {1}" -f $t.Table, $_.Exception.Message) -ForegroundColor Yellow
    exit 1
  }
}

# 汇总:各表还剩多少软删行(提示用,不算失败)
Write-Host ""
Write-Host "=== 清理后各表状态(总数 / 未软删)==="
foreach ($table in @('users', 'leads', 'orders', 'upload_templates', 'list_views')) {
  $row = Invoke-CrmPsql -Sql "SELECT count(*) || ' / ' || count(*) FILTER (WHERE deleted_at IS NULL) FROM $table" -Container $PgContainer -User $PgUser -DbName $PgDb
  Write-Host ("  {0}: {1}" -f $table, $row)
}

Write-Host ""
Write-Host "结果:通过"
exit 0
