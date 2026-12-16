<#
.SYNOPSIS
  打包桌面端 release 产物(生产包)。
.DESCRIPTION
  流程:
    1. 校验 VITE_API_BASE(生产后端地址)—— **必填**。
       打包后的前端是本地文件(tauri://localhost),相对路径打不到后端,
       不设 VITE_API_BASE 出来的包会「登录不了 / 接口全 404」。
    2. 构建前端(pnpm build),把 VITE_API_BASE 编译进产物
    3. cargo build --release --features custom-protocol(Tauri 的配置是编译期烧进 exe 的,改配置必须重编译;
#       --features custom-protocol 不能少,少了出来的是 dev 模式包 —— 见下面第 2 步的注释)
    4. 把 exe 复制到 dist-release\<app>\,并**校验产物里真的带着那个 API 地址**
    5. 装了 cargo-tauri CLI 的话可以加 -Bundle 顺便出安装包(MSI/NSIS)

  用法:
    pwsh scripts\build-release.ps1 -App lead   -ApiBase https://crm.example.com
    pwsh scripts\build-release.ps1 -App follow -ApiBase https://crm.example.com
    pwsh scripts\build-release.ps1 -App lead   -ApiBase https://crm.example.com -Bundle

.NOTES
  - VITE_API_BASE 也可以用环境变量 CRM_API_BASE 给,二选一。
  - 生产 CSP 见 tauri.conf.json 的 app.security.csp(编译期生效,改完要重编译)。
  - 本机没装 cargo-tauri CLI 时只出 exe(够内网直接分发);
    要出安装包先 `cargo install tauri-cli --version "^2"`。
#>
param(
  [ValidateSet('lead', 'follow')][string]$App = 'lead',
  [string]$ApiBase = '',
  [switch]$Bundle,
  [switch]$SkipFrontend
)

$ErrorActionPreference = 'Continue'
$RepoRoot = Split-Path -Parent $PSScriptRoot

$AppDir = if ($App -eq 'lead') { 'desktop-lead' } else { 'desktop-follow' }
$ExeName = if ($App -eq 'lead') { 'crm-desktop-lead' } else { 'crm-desktop-follow' }
$ProjectDir = Join-Path $RepoRoot $AppDir
$TauriDir = Join-Path $ProjectDir 'src-tauri'
$OutDir = Join-Path $RepoRoot (Join-Path 'dist-release' $App)

function Write-Step($msg) {
  Write-Host ("`n[" + (Get-Date -Format 'HH:mm:ss') + "] " + $msg) -ForegroundColor Cyan
}
function Write-Fail($msg) {
  Write-Host $msg -ForegroundColor Red
  exit 1
}

# ---------------------------------------------------------------- 0. 参数校验
Write-Step ("=== 打包 " + $AppDir + " (release) ===")

if ([string]::IsNullOrWhiteSpace($ApiBase)) { $ApiBase = $env:CRM_API_BASE }
if ([string]::IsNullOrWhiteSpace($ApiBase)) {
  Write-Fail "缺少后端地址:请用 -ApiBase https://crm.example.com 指定(或设环境变量 CRM_API_BASE)。`n  打包后的前端走绝对地址,没这个值出来的包连不上后端。"
}
$ApiBase = $ApiBase.TrimEnd('/')
Write-Host ("  后端地址(VITE_API_BASE): " + $ApiBase) -ForegroundColor DarkGray

foreach ($tool in @('node', 'cargo')) {
  if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
    Write-Fail ("环境缺少 " + $tool)
  }
}

# ---------------------------------------------------------------- 1. 前端
if (-not $SkipFrontend) {
  Write-Step "构建前端(把 VITE_API_BASE 编译进去)"
  $env:VITE_API_BASE = $ApiBase
  Push-Location $ProjectDir
  cmd /c pnpm build
  $code = $LASTEXITCODE
  Pop-Location
  if ($code -ne 0) { Write-Fail ("前端构建失败,exit=" + $code) }

  # 产物校验:API 地址必须真的在里面,否则出来的是个连不上后端的包
  $assets = Get-ChildItem (Join-Path $ProjectDir 'dist\assets') -Filter '*.js' -ErrorAction SilentlyContinue
  if (-not $assets) { Write-Fail "dist\assets 里没有 js 产物,前端构建没成功?" }
  $hit = $assets | Select-String -SimpleMatch -Pattern $ApiBase -List -ErrorAction SilentlyContinue
  if (-not $hit) { Write-Fail ("产物里找不到 " + $ApiBase + " —— VITE_API_BASE 没生效,别发这个包") }
  Write-Host ("  产物已确认带上后端地址(" + $hit.Count + " 个 js 命中)") -ForegroundColor Green

  # ⚠️ 必须让 cargo 重新编译,否则 exe 里还是**上一次**的前端。
  #    tauri-build 的 cargo:rerun-if-changed 只跟踪 tauri.conf.json 和 capabilities,
  #    **不跟踪 frontendDist 目录** → 只改 dist/ 的话 cargo 认为没变化,不会重编,
  #    资源是旧的(实测:改了 dist 再 build,exe 里还是旧资源)。
  #    做法:touch 一下 tauri.conf.json,让 build script 重跑、重新嵌入资源。
  $conf = Join-Path $TauriDir 'tauri.conf.json'
  if (-not (Test-Path $conf)) { Write-Fail ("找不到 " + $conf) }
  (Get-Item $conf).LastWriteTime = Get-Date
  Write-Host "  已 touch tauri.conf.json(强制 cargo 重新嵌入前端资源)" -ForegroundColor DarkGray
} else {
  Write-Step "跳过前端构建(-SkipFrontend),直接用现有的 dist"
}

# ---------------------------------------------------------------- 2. Rust
Write-Step "cargo build --release --features custom-protocol(首次构建 5-15 分钟)"
# ⚠️ --features custom-protocol 不能少:
#    Tauri 靠这个 feature 判断 dev / 生产(tauri/build.rs: let dev = !has_feature("custom-protocol"))。
#    少了它 → cfg(dev) 成立 → 窗口去连 Vite dev server、前端产物也不打进 exe,
#    出来的「release 包」在客户机器上就是白屏,而 cargo **不会报任何错**。
Push-Location $TauriDir
# ⚠️ 走 cmd 包一层:cargo 的进度输出走 stderr,PowerShell 5.1 会把它渲染成
#    红色的 NativeCommandError 记录(其实不是错)。2>&1 合并到 stdout 就干净了。
cmd /c "cargo build --release --features custom-protocol 2>&1"
$code = $LASTEXITCODE
Pop-Location
if ($code -ne 0) { Write-Fail ("cargo build --release 失败,exit=" + $code) }

# 校验:这次构建不能带 cfg(dev)(带了就不是生产包)
# ⚠️ target\release\build 里会**留着上一次构建的输出目录**(换了 feature 就是新目录),
#    老的那个还写着 rustc-cfg=dev —— 所以只看**最新**的那个 output。
$devHit = $false
$newest = $null
Get-ChildItem (Join-Path $TauriDir 'target\release\build') -Directory -ErrorAction SilentlyContinue |
  Where-Object { $_.Name -like 'crm-desktop-*' } |
  ForEach-Object {
    $outFile = Join-Path $_.FullName 'output'
    if (Test-Path $outFile) {
      if (-not $newest -or (Get-Item $outFile).LastWriteTime -gt (Get-Item $newest).LastWriteTime) { $newest = $outFile }
    }
  }
if ($newest) {
  if (Select-String -Path $newest -Pattern 'rustc-cfg=dev' -SimpleMatch -ErrorAction SilentlyContinue) { $devHit = $true }
  Write-Host ("  构建输出: " + $newest) -ForegroundColor DarkGray
}
if ($devHit) {
  Write-Fail "这次构建带了 cfg(dev) —— 这不是生产包(检查 --features custom-protocol 有没有真的生效)"
}
Write-Host "  已确认:这次构建没有 cfg(dev)(是生产包)" -ForegroundColor Green

$ExePath = Join-Path $TauriDir (Join-Path 'target\release' ($ExeName + '.exe'))
if (-not (Test-Path $ExePath)) { Write-Fail ("没找到产物:" + $ExePath) }

# ---------------------------------------------------------------- 3. 拷贝产物
Write-Step ("收集产物到 " + $OutDir)
if (-not (Test-Path $OutDir)) { New-Item -ItemType Directory -Path $OutDir -Force | Out-Null }
Get-Process -Name $ExeName -ErrorAction SilentlyContinue | ForEach-Object {
  Write-Host ("  - 先关掉正在运行的 " + $ExeName + "(PID " + $_.Id + "),否则拷不动" + $ExeName + ".exe") -ForegroundColor DarkYellow
  Stop-Process -Id $_.Id -Force
}
Copy-Item $ExePath -Destination $OutDir -Force
$size = [Math]::Round((Get-Item (Join-Path $OutDir ($ExeName + '.exe'))).Length / 1MB, 1)
Write-Host ("  " + $ExeName + ".exe  " + $size + " MB") -ForegroundColor Green

# ---------------------------------------------------------------- 4. 安装包(可选)
if ($Bundle) {
  $hasTauri = $false
  cmd /c "cargo tauri --version" 2>&1 | Out-Null
  if ($LASTEXITCODE -eq 0) { $hasTauri = $true }
  if (-not $hasTauri) {
    Write-Host "没装 cargo-tauri CLI,出不了安装包。" -ForegroundColor Yellow
    Write-Host "  装它:cargo install tauri-cli --version `"^2`"(第一次要编好几分钟)" -ForegroundColor Yellow
    Write-Host "  装完再跑一次本脚本加 -Bundle" -ForegroundColor Yellow
  } else {
    Write-Step "cargo tauri build(出安装包:MSI / NSIS)"
    $env:VITE_API_BASE = $ApiBase
    Push-Location $TauriDir
    cmd /c "cargo tauri build 2>&1"
    $code = $LASTEXITCODE
    Pop-Location
    if ($code -ne 0) { Write-Fail ("cargo tauri build 失败,exit=" + $code) }
    $bundleDir = Join-Path $TauriDir 'target\release\bundle'
    if (Test-Path $bundleDir) {
      Get-ChildItem $bundleDir -Recurse -Include '*.exe', '*.msi' | ForEach-Object {
        Write-Host ("  安装包: " + $_.FullName + "  " + [Math]::Round($_.Length / 1MB, 1) + " MB") -ForegroundColor Green
      }
    }
  }
}

Write-Host ""
Write-Host "[OK] 打包完成" -ForegroundColor Green
Write-Host ("  产物: " + (Join-Path $OutDir ($ExeName + '.exe'))) -ForegroundColor DarkGray
Write-Host "  注意:" -ForegroundColor DarkYellow
Write-Host "   1. 这个包里的前端已经写死了后端地址 " + $ApiBase -ForegroundColor DarkYellow
Write-Host "   2. CSP 见 tauri.conf.json 的 app.security.csp —— 编译期生效,改了要重编译" -ForegroundColor DarkYellow
Write-Host "   3. 后端 CRM_CORS_ORIGINS 要放行打包应用的 Origin(http://tauri.localhost / https://tauri.localhost)" -ForegroundColor DarkYellow
exit 0
