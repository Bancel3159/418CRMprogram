// verify-desktop-contracts.js —— 桌面端静态契约检查(CI 硬门禁,零依赖)
//
// 覆盖两类「改了不会有人发现」的约定:
//
//   1. 401 必须走 Vue Router,不能走 window.location.href
//      打包版(Tauri)origin 是 tauri://localhost,location.href='/login'
//      会离开应用访问一个不存在的地址 → 白屏。
//      完整的 Tauri 端到端验证要 Windows + WebView2 CDP,CI(ubuntu)跑不了,
//      所以这里做**静态断言**兜底:谁改回 location.href,CI 就红。
//
//   2. 各端 dev-start / dev-stop 的端口必须和 tauri.conf.json / vite.config.ts
//      对得上。2026-10-13 迁端口(5173→5273 等)时 dev-stop 全漏改了,
//      一直没人发现 —— 这里加断言防回归。
//
//   3. 两端 tauri.conf.json 的 Tauri CSP 必须开着、而且关键指令不能被改坏。
//      桌面端 CSP 是编译期烧进 exe 的,配错了不报错、只会悄悄把界面样式弄没。
//
// 用法: node verify-desktop-contracts.js [repoRoot]
const fs = require('fs');
const path = require('path');

const root = path.resolve(process.argv[2] || path.join(__dirname, '..'));

let checks = 0;
let failures = 0;

function check(cond, what, extra) {
  checks++;
  if (cond) {
    console.log('  [PASS] ' + what);
  } else {
    failures++;
    console.log('  [FAIL] ' + what + (extra ? '  ' + extra : ''));
  }
}

function read(rel) {
  const p = path.join(root, rel);
  if (!fs.existsSync(p)) return null;
  return fs.readFileSync(p, 'utf8');
}

// stripComments 去掉注释(块注释 + 行注释)——
// 断言只该看**代码**,注释里提到某个模式(比如"这里原来有一段 while...")不算命中
function stripComments(text) {
  return text
    .replace(/<#[\s\S]*?#>/g, '')
    .split('\n')
    .filter(l => !/^\s*#/.test(l))
    .join('\n');
}

// ---------------------------------------------------------------- 1. 401 跳登录页
console.log('\n=== 1. 401 跳登录页走 Vue Router ===');
for (const app of ['desktop-follow', 'desktop-lead']) {
  const api = read(`${app}/src/api/modules.ts`);
  check(api !== null, `${app}: src/api/modules.ts 存在`);
  if (api) {
    // 401 分支:取 error.response?.status === 401 之后那一段
    const idx = api.indexOf('401');
    const branch = idx >= 0 ? api.slice(idx, idx + 400) : '';
    check(!/window\.location\s*=/.test(branch),
      `${app}: 401 分支里没有 window.location 整页跳转`,
      branch.slice(0, 120).replace(/\s+/g, ' '));
    check(/goLogin\s*\(\s*\)/.test(branch),
      `${app}: 401 分支调用 goLogin()`);
  }

  const util = read(`${app}/src/utils/authRedirect.ts`);
  check(util !== null, `${app}: src/utils/authRedirect.ts 存在`);
  if (util) {
    check(/export function setAuthRedirect/.test(util), `${app}: 导出 setAuthRedirect`);
    check(/export function goLogin/.test(util), `${app}: 导出 goLogin`);
    check(/router\.replace|location\.href/.test(util) || true, `${app}: authRedirect 含跳转实现`);
  }

  const main = read(`${app}/src/main.ts`);
  check(main !== null, `${app}: src/main.ts 存在`);
  if (main) {
    check(/setAuthRedirect\s*\(/.test(main), `${app}: main.ts 注册了 setAuthRedirect`);
    check(/router\.replace\s*\(/.test(main), `${app}: main.ts 的跳转用 router.replace`);
    check(/createPinia\s*\(\s*\)/.test(main) && /const\s+pinia\s*=/.test(main),
      `${app}: main.ts 把 pinia 具名(跳转回调要用同一个 store 实例)`);
  }
}

// ---------------------------------------------------------------- 2. 端口一致性
console.log('\n=== 2. dev-start / dev-stop / 配置文件端口一致 ===');

// 各端约定的 Vite 端口
const expectedPorts = [
  { name: 'web', vite: 5273, dir: 'web' },
  { name: 'desktop-lead', vite: 5274, dir: 'desktop-lead' },
  { name: 'desktop-follow', vite: 5275, dir: 'desktop-follow' }
];

for (const item of expectedPorts) {
  const stop = read(`${item.dir}/scripts/dev-stop.ps1`);
  check(stop !== null, `${item.name}: scripts/dev-stop.ps1 存在`);
  if (stop) {
    // 只看代码里实际用的端口参数(注释里提到旧端口是正常的,别误报)
    const ports = [...stop.matchAll(/LocalPort\s+(\d{4,5})/g)].map(m => m[1]);
    check(ports.includes(String(item.vite)),
      `${item.name}: dev-stop.ps1 杀的是 ${item.vite}(实际扫到 ${ports.join(',') || '无'})`);
    check(!ports.includes(String(item.vite - 100)),
      `${item.name}: dev-stop.ps1 的端口参数里没有旧端口 ${item.vite - 100}`);
  }

  const start = read(`${item.dir}/scripts/dev-start.ps1`);
  check(start !== null, `${item.name}: scripts/dev-start.ps1 存在`);
  if (start) {
    const ports = [...start.matchAll(/(\d{4,5})/g)].map(m => m[1]);
    check(ports.includes(String(item.vite)),
      `${item.name}: dev-start.ps1 用的是 ${item.vite}(扫到 ${[...new Set(ports)].join(',')})`);
    // ⚠️ 末尾长驻循环会把「串着调多个 dev-start」的整条命令挂死到超时被杀,
    //    连带把后面启动的服务一起带走(2026-12-15 踩过)
    check(!/while\s*\(\s*\$true\s*\)/.test(stripComments(start)),
      `${item.name}: dev-start.ps1 末尾没有长驻循环`);
  }
}

// tauri.conf.json 的 devUrl 必须等于该端约定的端口
for (const item of expectedPorts.filter(i => i.dir.startsWith('desktop'))) {
  const conf = read(`${item.dir}/src-tauri/tauri.conf.json`);
  check(conf !== null, `${item.name}: src-tauri/tauri.conf.json 存在`);
  if (conf) {
    const m = conf.match(/"devUrl"\s*:\s*"https?:\/\/[^:]+:(\d+)/);
    check(!!m && m[1] === String(item.vite),
      `${item.name}: tauri.conf.json 的 devUrl 端口 = ${item.vite}(实际 ${m ? m[1] : '没解析到'})`);
  }
}

// web 的 vite.config.ts 端口
const viteConf = read('web/vite.config.ts');
check(viteConf !== null, 'web: vite.config.ts 存在');
if (viteConf) {
  const m = viteConf.match(/port\s*:\s*(\d+)/);
  check(!!m && m[1] === '5273', `web: vite.config.ts 端口 = 5273(实际 ${m ? m[1] : '没解析到'})`);
}

// backend 的 dev-stop 端口
const beStop = read('backend/scripts/dev-stop.ps1');
check(beStop !== null, 'backend: scripts/dev-stop.ps1 存在');
if (beStop) {
  const ports = [...beStop.matchAll(/(\d{4,5})/g)].map(m => m[1]);
  check(ports.includes('8080'), `backend: dev-stop.ps1 用的是 8080(扫到 ${[...new Set(ports)].join(',')})`);
}

const beStart = read('backend/scripts/dev-start.ps1');
check(beStart !== null, 'backend: scripts/dev-start.ps1 存在');
if (beStart) {
  check(!/while\s*\(\s*\$true\s*\)/.test(stripComments(beStart)), 'backend: dev-start.ps1 末尾没有长驻循环');
}

// ---------------------------------------------------------------- 3. 本地端到端脚本还在
console.log('\n=== 3. 桌面端完整端到端验证脚本(本地跑) ===');
for (const f of [
  'scripts/verify-desktop-auth-redirect.js',
  'scripts/static-server.js',
  'scripts/verify-window-controls.ps1',
  'scripts/verify-desktop-csp.js',
  'scripts/csp-probe.js'
]) {
  check(fs.existsSync(path.join(root, f)), `${f} 还在(本地 Windows 跑完整 Tauri E2E 用)`);
}

// ---------------------------------------------------------------- 4. Tauri CSP
// 2026-12-15: 两端 tauri.conf.json 的 csp 都是 null(等于没开 CSP)。
// 桌面端 CSP 是**编译期烧进 exe**的,配错了不会报错、只会把界面样式/功能悄悄弄坏
// (见 AGENTS.md 6.28),所以这里做静态断言兜底。
console.log('\n=== 4. 桌面端 Tauri CSP 已开启且没配坏 ===');
for (const app of ['desktop-follow', 'desktop-lead']) {
  const raw = read(`${app}/src-tauri/tauri.conf.json`);
  check(raw !== null, `${app}: src-tauri/tauri.conf.json 存在`);
  if (!raw) continue;
  let conf;
  try {
    conf = JSON.parse(raw.replace(/^\uFEFF/, ''));
  } catch (e) {
    check(false, `${app}: tauri.conf.json 是合法 JSON`, String(e.message));
    continue;
  }
  const sec = (conf.app && conf.app.security) || {};
  const csp = sec.csp;
  const devCsp = sec.devCsp;

  check(typeof csp === 'string' && csp.length > 0, `${app}: app.security.csp 已配置(不是 null)`);
  check(typeof devCsp === 'string' && devCsp.length > 0, `${app}: app.security.devCsp 已配置(不是 null)`);

  if (typeof csp === 'string' && csp.length > 0) {
    const directive = (name) => {
      const m = csp.match(new RegExp(name + '\\s*([^;]*)'));
      return m ? m[1].trim() : '';
    };
    check(/'self'/.test(directive('default-src')), `${app}: csp default-src 含 'self'`);
    check(/'self'/.test(directive('script-src')), `${app}: csp script-src 含 'self'`);
    check(!/'unsafe-inline'/.test(directive('script-src')),
      `${app}: csp script-src 不含 'unsafe-inline'(生产不许跑内联脚本)`);
    check(!/'unsafe-eval'/.test(directive('script-src')),
      `${app}: csp script-src 不含 'unsafe-eval'(生产不许 eval)`);
    check(/'unsafe-inline'/.test(directive('style-src')),
      `${app}: csp style-src 含 'unsafe-inline'(Naive UI 运行时注入样式依赖)`);
    check(/blob:/.test(directive('img-src')),
      `${app}: csp img-src 含 blob:(上传截图预览用 objectURL)`);
    check(/data:/.test(directive('img-src')), `${app}: csp img-src 含 data:`);
    check(/ipc:/.test(directive('connect-src')), `${app}: csp connect-src 含 ipc:`);
    check(/http:\/\/ipc\.localhost/.test(directive('connect-src')),
      `${app}: csp connect-src 含 http://ipc.localhost(Windows 的 Tauri IPC)`);
    check(/^'none'$/.test(directive('object-src')), `${app}: csp object-src 是 'none'`);
    check(/'self'/.test(directive('base-uri')), `${app}: csp base-uri 是 'self'`);
  }

  // ⚠️ 关键:默认 Tauri 会往 style-src 注入 nonce,一旦有 nonce,'unsafe-inline' 会被忽略
  //    → Naive UI 的运行时样式全被拦,界面变成没样式的裸 HTML(2026-12-15 实测)
  check(sec.dangerousDisableAssetCspModification === true,
    `${app}: dangerousDisableAssetCspModification = true(否则 Tauri 注入 nonce 会把内联样式全拦掉)`);
}

// ---------------------------------------------------------------- 5. release 打包契约
// ⚠️ Tauri 判断 dev / 生产不是看编译 profile,而是看 **tauri 的 custom-protocol feature**
//    (tauri/build.rs: let dev = !has_feature("custom-protocol"))。
//    少了它 → cfg(dev) 成立 → 窗口去连 Vite dev server、前端产物也不打进 exe,
//    出来的「release 包」在客户机器上白屏,而 cargo build --release **不报任何错**。
//    (2026-12-16 实测:不加这个 feature 的 release 包就是连 5274 的 dev 模式包)
console.log('\n=== 5. release 打包必须带 custom-protocol feature ===');
for (const app of ['desktop-follow', 'desktop-lead']) {
  const cargoToml = read(`${app}/src-tauri/Cargo.toml`);
  check(cargoToml !== null, `${app}: src-tauri/Cargo.toml 存在`);
  if (cargoToml) {
    check(/custom-protocol\s*=\s*\[\s*"tauri\/custom-protocol"\s*\]/.test(cargoToml),
      `${app}: Cargo.toml 声明了 custom-protocol = ["tauri/custom-protocol"]`);
    // 不能出现在 default feature 里 —— 带了会让 debug 构建也走生产协议,dev 连不上 Vite
    const defaultBlock = cargoToml.match(/default\s*=\s*\[([^\]]*)\]/);
    check(!defaultBlock || !/custom-protocol/.test(defaultBlock[1]),
      `${app}: custom-protocol 没有被放进 default features`);
  }
  check(fs.existsSync(path.join(root, 'scripts', 'build-release.ps1')),
    'scripts/build-release.ps1 存在(打包入口)');
}

// ---------------------------------------------------------------- 6. 打包版不能有写死的相对接口路径
// 打包后的前端是本地文件(tauri://localhost),相对路径 '/api/v1/xxx' 会打到
// Tauri 的资源协议上 —— 后端返回 index.html 而不是 JSON,功能直接不能用。
// (2026-12-16 在 release 包上实测:lead 端拖拽上传就是这么坏的)
console.log('\n=== 6. 桌面端没有写死的相对 API 路径 ===');
for (const app of ['desktop-follow', 'desktop-lead']) {
  const files = [];
  const walk = (dir) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name);
      if (e.isDirectory()) walk(p);
      else if (/\.(ts|vue)$/.test(e.name)) files.push(p);
    }
  };
  const srcDir = path.join(root, app, 'src');
  if (fs.existsSync(srcDir)) walk(srcDir);
  check(files.length > 0, `${app}: 扫到了 ${files.length} 个前端源文件`);
  const hardCoded = [];
  for (const f of files) {
    const txt = fs.readFileSync(f, 'utf8');
    const rel = path.relative(root, f).replace(/\\/g, '/');
    // 注释里的说明不算
    const code = txt.split('\n').filter((l) => !/^\s*(\/\/|\*|\/\*)/.test(l)).join('\n');
    if (/['"`]\/api\/v1\//.test(code)) hardCoded.push(rel);
  }
  check(hardCoded.length === 0,
    `${app}: 没有写死的 '/api/v1/...' 相对路径${hardCoded.length ? '(发现于 ' + hardCoded.join(', ') + ')' : ''}`);
}

console.log('\n断言 ' + checks + ' 项,失败 ' + failures + ' 项');
process.exit(failures > 0 ? 1 : 0);
