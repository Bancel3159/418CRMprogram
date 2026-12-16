// 桌面端 CSP 端到端验证
//
// 用法: node scripts/verify-desktop-csp.js <cdpBase> [outDir] [--strict] [--api=URL] [--user=NAME] [--pass=PWD] [--client=lead|follow]
//   cdpBase  WebView2/Chrome 用 --remote-debugging-port 起的地址,如 http://127.0.0.1:9222
//   outDir   截图输出目录(默认 scripts/.shots)
//   --strict 期望**生产策略**(tauri.conf.json 的 csp)生效
//            → eval / 内联脚本 / 跨源脚本 必须被拦,内联样式 / blob: 图必须可用
//   不加 --strict = 期望 dev 策略(devCsp)生效 → eval / 内联脚本必须被允许
//
// 验证内容:
//   1. Tauri **真的把 CSP 注入进来了**(响应头或 meta 标签)—— 这是最关键的一条
//   2. 策略里关键指令齐全(script-src 'self' / object-src 'none' / base-uri 'self' ...)
//   3. 行为层面:eval、内联脚本、跨源脚本 是否按当前策略被拦/放行
//   4. 策略没有把应用打坏:内联样式(Naive UI 必需)、blob: 图片(上传预览必需)仍然可用
//   5. connect-src 放行了后端 —— 真的用页面里的 fetch 打一次 /auth/login 拿 token
//   6. 页面渲染正常(不是白屏)、控制台没有 CSP 违规
//
// ⚠️ Tauri 的 CSP 是**编译期烧进 exe**的(见 AGENTS.md 7.1 / 6.28),改完 tauri.conf.json
//    必须重新 cargo build 才能测到。
// ⚠️ Windows 桌面端 **dev 模式不套用 CSP**:dev 模式下 webview 直接加载 Vite dev server,
//    不走 tauri:// 协议(Tauri 的 PROXY_DEV_SERVER 只在 mobile 生效),
//    所以 dev 里页面里查不到 CSP —— 这是预期行为,不是 bug。
//    要验生产策略,得让应用走 tauri:// 协议(去掉 devUrl 重新 build),见 AGENTS.md 6.28。
//
// 完整复现步骤(见 scripts/csp-probe.js 头部注释):
//   copy scripts\csp-probe.js desktop-lead\dist\__csp_probe__.js
//   # 去掉 tauri.conf.json 的 build.devUrl -> cargo build -> 起 app -> 跑本脚本 --strict
//   # 验完把 devUrl 加回去 -> cargo build -> 重建 dist(去掉 __csp_probe__.js)
const fs = require('fs');
const path = require('path');

const argv = process.argv.slice(2);
const positional = argv.filter((a) => !a.startsWith('--'));
const base = (positional[0] || 'http://127.0.0.1:9222').replace(/\/+$/, '');
const outDir = positional[1] || path.join(__dirname, '.shots');
const strict = argv.includes('--strict');
const flag = (name, dflt) => {
  const hit = argv.find((a) => a.startsWith('--' + name + '='));
  return hit ? hit.slice(name.length + 3) : dflt;
};
const username = flag('user', 'admin');
const password = flag('pass', 'admin123');
const client = flag('client', 'lead');
const apiBase = flag('api', '');

fs.mkdirSync(outDir, { recursive: true });

let msgId = 0;
const pending = new Map();

function connect(wsUrl, onEvent) {
  const ws = new WebSocket(wsUrl);
  const ready = new Promise((resolve, reject) => {
    ws.onopen = () => resolve();
    ws.onerror = () => reject(new Error('ws error: ' + wsUrl));
  });
  ws.onmessage = (ev) => {
    const data = JSON.parse(ev.data);
    if (data.id && pending.has(data.id)) {
      const p = pending.get(data.id);
      pending.delete(data.id);
      if (data.error) p.reject(new Error(JSON.stringify(data.error)));
      else p.resolve(data.result);
      return;
    }
    if (data.method && onEvent) onEvent(data);
  };
  function send(method, params) {
    return new Promise((resolve, reject) => {
      const id = ++msgId;
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, method, params: params || {} }));
    });
  }
  return { ready, send };
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function evalJs(c, expression) {
  const r = await c.send('Runtime.evaluate', {
    expression,
    awaitPromise: true,
    returnByValue: true,
    userGesture: true
  });
  if (r.exceptionDetails) {
    throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text || 'eval exception');
  }
  return r.result?.value;
}

async function shot(c, file) {
  const r = await c.send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(path.join(outDir, file), Buffer.from(r.data, 'base64'));
  console.log('  截图 ->', path.join(outDir, file));
}

const failures = [];
function check(cond, what) {
  if (cond) console.log('  [PASS] ' + what);
  else {
    console.log('  [FAIL] ' + what);
    failures.push(what);
  }
}
function note(what) {
  console.log('  [注] ' + what);
}

// ---------- 页面内探针 ----------
const installListener = `(() => {
  window.__cspViolations = [];
  if (!window.__cspListenerInstalled) {
    window.__cspListenerInstalled = true;
    document.addEventListener('securitypolicyviolation', function (e) {
      window.__cspViolations.push({
        directive: e.violatedDirective,
        effective: e.effectiveDirective,
        blocked: e.blockedURI,
        source: e.sourceFile || '',
        sample: e.sample || ''
      });
    });
  }
  return true;
})()`;

const readCsp = `(async () => {
  const m = document.querySelector('meta[http-equiv="Content-Security-Policy" i]');
  const meta = m ? (m.getAttribute('content') || '') : '';
  let header = '';
  try {
    const r = await fetch(location.href, { cache: 'no-store' });
    header = r.headers.get('content-security-policy') || '';
  } catch (e) {
    header = 'ERR:' + ((e && e.message) || e);
  }
  return { meta: meta, header: header, url: location.href };
})()`;

const evalProbe = `(() => {
  try { new Function('return 1')(); return { blocked: false }; }
  catch (e) { return { blocked: true, err: String((e && e.message) || e).slice(0, 160) }; }
})()`;

const inlineScriptProbe = `(() => {
  window.__inlineRan = false;
  const s = document.createElement('script');
  s.textContent = 'window.__inlineRan = true;';
  document.head.appendChild(s);
  s.remove();
  return { ran: window.__inlineRan === true };
})()`;

const externalScriptProbe = `(async () => {
  window.__extState = 'pending';
  const s = document.createElement('script');
  s.src = 'http://127.0.0.1:8080/__csp_probe__.js';
  s.onload = function () { window.__extState = 'loaded'; };
  s.onerror = function () { window.__extState = 'error'; };
  document.head.appendChild(s);
  await new Promise(function (r) { setTimeout(r, 1500); });
  return { state: window.__extState };
})()`;

const styleProbe = `(() => {
  const d = document.createElement('div');
  d.setAttribute('style', 'color: rgb(1, 2, 3)');
  document.body.appendChild(d);
  const attrColor = getComputedStyle(d).color;
  const st = document.createElement('style');
  st.textContent = '.__csp_probe_el { position: absolute; left: 7px; }';
  document.head.appendChild(st);
  const d2 = document.createElement('div');
  d2.className = '__csp_probe_el';
  document.body.appendChild(d2);
  const styleLeft = getComputedStyle(d2).left;
  d.remove(); d2.remove(); st.remove();
  return { attrColor: attrColor, styleLeft: styleLeft };
})()`;

const blobImgProbe = `(async () => {
  try {
    const canvas = document.createElement('canvas');
    canvas.width = 4; canvas.height = 4;
    canvas.getContext('2d').fillRect(0, 0, 4, 4);
    const blob = await new Promise(function (res) { canvas.toBlob(res, 'image/png'); });
    if (!blob) return { ok: false, err: 'toBlob returned null' };
    const url = URL.createObjectURL(blob);
    const ok = await new Promise(function (res) {
      const img = new Image();
      img.onload = function () { res(true); };
      img.onerror = function () { res(false); };
      img.src = url;
    });
    URL.revokeObjectURL(url);
    return { ok: ok };
  } catch (e) { return { ok: false, err: String((e && e.message) || e) }; }
})()`;

const dataImgProbe = `(async () => {
  const img = new Image();
  const ok = await new Promise(function (res) {
    img.onload = function () { res(true); };
    img.onerror = function () { res(false); };
    img.src = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7';
  });
  return { ok: ok };
})()`;

const apiProbe = `(async () => {
  const bases = ${JSON.stringify(
    [
      ...(apiBase ? [apiBase.replace(/\/+$/, '') + '/api/v1'] : []),
      'http://127.0.0.1:8080/api/v1',
      'http://localhost:8080/api/v1',
      '/api/v1'
    ].filter((v, i, a) => a.indexOf(v) === i)
  )};
  const attempts = [];
  for (const b of bases) {
    try {
      const r = await fetch(b + '/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username: ${JSON.stringify(username)}, password: ${JSON.stringify(password)}, client: ${JSON.stringify(client)} })
      });
      const txt = await r.text();
      let token = '';
      try {
        const j = JSON.parse(txt);
        token = (j.data && (j.data.access_token || j.data.token)) || '';
      } catch (e) { /* 非 JSON */ }
      attempts.push({ base: b, status: r.status, token: !!token });
      if (r.ok && token) return { ok: true, base: b, status: r.status, attempts: attempts };
    } catch (e) {
      attempts.push({ base: b, err: String((e && e.message) || e).slice(0, 120) });
    }
  }
  return { ok: false, attempts: attempts };
})()`;

const domLoginProbe = `(async () => {
  const card = document.querySelector('.login-card');
  if (!card) return { skipped: true, reason: '当前不在登录页(可能已登录)' };
  const inputs = document.querySelectorAll('input');
  if (inputs.length < 2) return { ok: false, err: '登录表单输入框数量异常: ' + inputs.length };
  function setVal(el, v) {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
    setter.call(el, v);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  }
  setVal(inputs[0], ${JSON.stringify(username)});
  setVal(inputs[1], ${JSON.stringify(password)});
  await new Promise(function (r) { setTimeout(r, 250); });
  const btn = document.querySelector('.login-btn') || document.querySelector('button');
  if (!btn) return { ok: false, err: '找不到登录按钮' };
  btn.click();
  await new Promise(function (r) { setTimeout(r, 3000); });
  const token = localStorage.getItem('access_token') || '';
  return { ok: !!token, hasToken: !!token, path: location.pathname, stillOnLogin: !!document.querySelector('.login-card') };
})()`;

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find((t) => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) {
    console.error('找不到 CDP page target(应用没起来?端口对不对?)');
    process.exit(2);
  }

  const consoleErrors = [];
  const logEntries = [];
  const docResponses = [];

  const c = connect(page.webSocketDebuggerUrl, (data) => {
    if (data.method === 'Runtime.consoleAPICalled' && data.params?.type === 'error') {
      consoleErrors.push((data.params.args || []).map((a) => a.value ?? a.description ?? '').join(' '));
    }
    if (data.method === 'Runtime.exceptionThrown') {
      consoleErrors.push(data.params?.exceptionDetails?.exception?.description || 'exception');
    }
    if (data.method === 'Log.entryAdded') {
      const e = data.params?.entry || {};
      logEntries.push({ source: e.source, level: e.level, text: e.text || '' });
    }
    if (data.method === 'Network.responseReceived') {
      const r = data.params?.response || {};
      if (data.params?.type === 'Document' || r.mimeType === 'text/html') {
        docResponses.push({ url: r.url, status: r.status, headers: r.headers || {} });
      }
    }
  });
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');
  await c.send('Log.enable');
  await c.send('Network.enable');

  // 清掉历史登录态 + 重新加载,让文档响应(带 CSP 头)重新走一遍
  await evalJs(c, `(() => { try { localStorage.removeItem('access_token'); } catch (e) {} return true; })()`);
  await c.send('Page.reload', { ignoreCache: true });
  await sleep(2500);

  // 应用自己加载这一段有没有违规 —— 要在探针跑之前定格
  // (后面探针是**故意**要触发违规的:内联脚本 / 跨源脚本 / eval)
  const loadLog = logEntries.slice();

  console.log('\n==== 页面 ====');
  const pageInfo = await evalJs(c, `(() => ({ url: location.href, title: document.title }))()`);
  console.log('  ', JSON.stringify(pageInfo));

  // ---------- 1. CSP 有没有被注入 ----------
  console.log('\n==== 1. CSP 是否注入 ====');
  const csp = await evalJs(c, readCsp);
  const headerCsp = docResponses
    .map((r) => r.headers['content-security-policy'] || r.headers['Content-Security-Policy'] || '')
    .filter(Boolean)[0] || '';
  const metaCsp = csp.meta || '';
  const fetchCsp = (csp.header || '').startsWith('ERR:') ? '' : csp.header;
  const effective = headerCsp || metaCsp || fetchCsp;

  console.log('  文档响应头 CSP :', JSON.stringify(headerCsp));
  console.log('  meta CSP       :', JSON.stringify(metaCsp));
  console.log('  fetch 回读 CSP :', JSON.stringify(fetchCsp));

  if (strict) {
    check(!!effective, '生产策略: CSP 真的被 Tauri 注入(响应头/meta 至少有一处)');
    check(/script-src[^;]*'self'/.test(effective), "script-src 含 'self'");
    check(!/script-src[^;]*'unsafe-inline'/.test(effective), 'script-src 不含 unsafe-inline');
    check(!/script-src[^;]*'unsafe-eval'/.test(effective), 'script-src 不含 unsafe-eval');
    check(/default-src[^;]*'self'/.test(effective), "default-src 含 'self'");
    check(/object-src[^;]*'none'/.test(effective), "object-src 是 'none'");
    check(/base-uri[^;]*'self'/.test(effective), "base-uri 是 'self'");
    check(/img-src[^;]*blob:/.test(effective), 'img-src 放行 blob:(上传预览要用)');
    check(/connect-src[^;]*ipc:/.test(effective), 'connect-src 放行 ipc:(Tauri IPC)');
  } else {
    if (effective) {
      note('dev 模式也检测到 CSP:' + effective.slice(0, 120));
    } else {
      note('dev 模式没有 CSP —— 预期行为:Windows 桌面端 dev 走 Vite dev server,不过 tauri:// 协议');
    }
  }

  // ---------- 2. 页面内探针(同源脚本,受 CSP 正常约束) ----------
  // ⚠️ CDP 的 Runtime.evaluate 会被 V8 inspector 放行(eval 拦不住),
  //    所以 eval / 内联脚本必须用**页面自己的同源脚本**(__csp_probe__.js)来测。
  console.log('\n==== 2. 页面内探针(同源脚本)===');
  await evalJs(c, installListener);
  const probe = (await evalJs(c, `(async () => {
    await new Promise(function (r) { setTimeout(r, 300); });
    // ⚠️ Tauri 的资源协议找不到文件时会回落到 index.html(200 + text/html)——
    //    直接 <script src> 加载它,浏览器会把 HTML 当 JS 解析 → 控制台多一条
    //    "Unexpected token '<'",那是**探针自己制造的**噪音,不是应用的错。
    //    所以先看内容类型,不是 JS 就不注入。
    try {
      const head = await fetch('/__csp_probe__.js', { cache: 'no-store' });
      const ct = head.headers.get('content-type') || '';
      if (!/javascript|ecmascript/i.test(ct)) {
        return { skipped: true, reason: '包里没有探针文件(它返回了 ' + ct + ')' };
      }
    } catch (e) {
      return { skipped: true, reason: '探测探针文件失败:' + ((e && e.message) || e) };
    }
    return await new Promise(function (resolve) {
      const s = document.createElement('script');
      s.src = '/__csp_probe__.js';
      s.onload = function () { setTimeout(function () { resolve(window.__cspProbe || null); }, 500); };
      s.onerror = function () { resolve(null); };
      document.head.appendChild(s);
      setTimeout(function () { resolve(window.__cspProbe || null); }, 3000);
    });
  })()`)) || {};
  console.log('  探针结果:', JSON.stringify(probe));
  const hasProbe = !!probe.loaded;
  if (!hasProbe) {
    note('页面内探针没加载上(' + (probe.reason || 'dist/__csp_probe__.js 不在包里') + ')—— eval / 内联脚本判定不可靠');
  }

  if (hasProbe) {
    if (strict) {
      check(probe.evalBlocked === true, '生产策略下 eval 被拦(页面内同源脚本实测)' + (probe.evalErr ? ' — ' + probe.evalErr : ''));
      check(probe.inlineRan === false, "生产策略下内联 <script> 被拦(script-src 只有 'self')");
    } else {
      check(probe.evalBlocked === false, 'dev 策略下 eval 允许(devCsp 带 unsafe-eval)');
      check(probe.inlineRan === true, 'dev 策略下内联 <script> 允许');
    }
  } else {
    const evalRes = await evalJs(c, evalProbe);
    console.log('  eval(CDP 直评,V8 inspector 会放行,仅供参考):', JSON.stringify(evalRes));
  }

  const extRes = await evalJs(c, externalScriptProbe);
  const violations = (await evalJs(c, `(() => window.__cspViolations || [])()`)) || [];
  console.log('  跨源脚本:', JSON.stringify(extRes));
  console.log('  违规事件:', JSON.stringify(violations));
  check(
    violations.some((v) => /script-src/.test(v.directive || '')),
    '跨源脚本被 script-src 拦下(有 securitypolicyviolation 记录)'
  );

  // ---------- 3. 策略没把应用打坏 ----------
  console.log('\n==== 3. 样式 / 图片 ====');
  const styleRes = await evalJs(c, styleProbe);
  console.log('  样式:', JSON.stringify(styleRes));
  check(styleRes.attrColor === 'rgb(1, 2, 3)', '内联 style 属性可用(style-src unsafe-inline)');
  check(styleRes.styleLeft === '7px', '内联 <style> 块可用(Naive UI 动态样式依赖)');

  const blobRes = await evalJs(c, blobImgProbe);
  console.log('  blob 图:', JSON.stringify(blobRes));
  check(blobRes.ok === true, 'blob: 图片可加载(上传截图预览依赖)');

  const dataRes = await evalJs(c, dataImgProbe);
  console.log('  data 图:', JSON.stringify(dataRes));
  check(dataRes.ok === true, 'data: 图片可加载');

  // ---------- 4. connect-src:真的打后端 ----------
  console.log('\n==== 4. 后端连通(connect-src) ====');
  const apiRes = await evalJs(c, apiProbe);
  console.log('  ', JSON.stringify(apiRes));
  check(apiRes.ok === true, '页面里 fetch 登录接口成功拿到 token(connect-src 放行了后端)');

  // ---------- 5. 真登录一次(走应用自己的表单) ----------
  console.log('\n==== 5. 应用内真实登录 ====');
  const domRes = await evalJs(c, domLoginProbe);
  console.log('  ', JSON.stringify(domRes));
  if (domRes.skipped) {
    note('跳过:' + domRes.reason);
  } else {
    check(domRes.ok === true, '在 CSP 下用登录表单真实登录成功');
    check(!domRes.stillOnLogin, '登录后已离开登录页');
  }

  // ---------- 6. 渲染 + 控制台 ----------
  console.log('\n==== 6. 渲染 / 控制台 ====');
  const app = await evalJs(c, `(() => {
    const el = document.getElementById('app');
    return {
      exists: !!el,
      children: el ? el.children.length : 0,
      text: el ? (el.innerText || '').trim().replace(/\\s+/g, ' ').slice(0, 80) : '',
      path: location.pathname
    };
  })()`);
  console.log('  ', JSON.stringify(app));
  check(app.exists && app.children > 0, '#app 有子节点(渲染出来了,不是白屏)');
  check(app.text.length > 0, '页面上有文字');

  // Log 域会**回放**本次连接之前就缓冲在本页面里的条目(上一轮跑测试留下的也在里面),
  // 所以不能只看"有没有违规",要看"有没有**不是探针故意触发**的违规"。
  const isProbeViolation = (t) =>
    /Executing inline script violates|__csp_probe__\.js|Evaluating a string as JavaScript/.test(t || '');
  const allCspLog = logEntries.filter(
    (e) => /Content Security Policy|Refused to/i.test(e.text) || e.source === 'security'
  );
  const unexpected = allCspLog.filter((e) => !isProbeViolation(e.text));
  const probeHits = allCspLog.filter((e) => isProbeViolation(e.text));
  check(unexpected.length === 0, '应用加载时没有非预期的 CSP 违规' + (unexpected.length ? ': ' + unexpected.slice(0, 3).map((e) => e.text).join(' | ') : ''));
  check(probeHits.length >= 2, '探针故意触发的违规都被拦下并记录(' + probeHits.length + ' 条)');
  const runtimeCspErrors = consoleErrors.filter((e) => /Content Security Policy|Refused to/i.test(e));
  check(runtimeCspErrors.length === 0, 'Runtime 没有 CSP 报错' + (runtimeCspErrors.length ? ': ' + runtimeCspErrors.slice(0, 3).join(' | ') : ''));
  const otherErrors = consoleErrors.filter((e) => !/Content Security Policy|Refused to/i.test(e));
  check(otherErrors.length === 0, '控制台无其他报错' + (otherErrors.length ? ': ' + otherErrors.slice(0, 3).join(' | ') : ''));

  await shot(c, strict ? 'csp-strict.png' : 'csp-dev.png');

  console.log('\n================ 结果 ================');
  if (failures.length) {
    console.log('FAIL (' + failures.length + ')');
    failures.forEach((f) => console.log('  - ' + f));
    process.exit(1);
  }
  console.log('PASS 全部通过');
  process.exit(0);
})().catch((e) => {
  console.error('脚本异常:', e.message);
  process.exit(9);
});
