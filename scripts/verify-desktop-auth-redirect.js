// verify-desktop-auth-redirect.js —— 桌面端 401 跳转验证(lead / follow 通用)
//
// 背景:
//   打包版(Tauri)里前端 origin 是 tauri://localhost,
//   `window.location.href = '/login'` 会**离开应用**去访问一个不存在的地址 → 白屏。
//   修复:401 走 Vue Router 的 router.replace('/login')。
//
// 怎么测到"打包版语义":
//   debug 版 Tauri exe 默认连 Vite dev server(devUrl),而 Vite 有 history fallback,
//   /login 照样返回 index.html → 旧写法在 dev 下看不出问题。
//   所以这里让 Tauri 连一个**没有 history fallback** 的静态服务器(scripts/static-server.js),
//   它的 /login 会 404 —— 和打包版的内置协议行为一致。
//
// 流程:
//   1. 打开应用 → 登录页
//   2. 真实登录(填表单 + 点登录)→ 进入应用
//   3. 把 localStorage 里的 access_token 换成无效值
//   4. 点一个会发请求的菜单 → 接口返回 401 → 拦截器 → router.replace('/login')
//   5. 断言:URL 变成 /login,且登录表单真的渲染出来了(不是白屏)
//   6. 对照:在同一环境执行旧写法 location.href='/login' → 断言变成 404 空白页
//
// 用法: node verify-desktop-auth-redirect.js <cdpBase> <outDir> <label> <rootUrl> <menuText> [user] [pass]
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9222';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const label = process.argv[4] || 'desktop';
const rootUrl = process.argv[5] || 'http://localhost:5276';
const menuText = process.argv[6] || '看板';
const username = process.argv[7] || 'admin';
const password = process.argv[8] || 'admin123';

fs.mkdirSync(outDir, { recursive: true });

let msgId = 0;
const pending = new Map();
let failures = 0;
let checks = 0;

function connect(wsUrl) {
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
    }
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

const sleep = (ms) => new Promise(r => setTimeout(r, ms));

async function evalJs(c, expression) {
  const r = await c.send('Runtime.evaluate', {
    expression, awaitPromise: true, returnByValue: true, userGesture: true
  });
  if (r.exceptionDetails) {
    throw new Error(r.exceptionDetails.exception?.description || 'eval exception');
  }
  return r.result?.value;
}

async function evalWithRetry(c, expression, tries = 12) {
  let lastErr = null;
  for (let i = 0; i < tries; i++) {
    try {
      return await evalJs(c, expression);
    } catch (e) {
      lastErr = e;
      await sleep(500);
    }
  }
  throw lastErr;
}

function check(cond, what, extra) {
  checks++;
  if (cond) {
    console.log('  [PASS] ' + what);
  } else {
    failures++;
    console.log('  [FAIL] ' + what + (extra ? '  ' + extra : ''));
  }
}

async function shot(c, file) {
  const r = await c.send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(path.join(outDir, file), Buffer.from(r.data, 'base64'));
  console.log('  saved ' + file);
}

const PAGE_STATE = `(() => ({
  href: location.href,
  pathname: location.pathname,
  inputCount: document.querySelectorAll('input').length,
  textLen: (document.body ? document.body.innerText : '').trim().length
}))()`;

// 填表单并登录
const FILL_AND_LOGIN = `(() => {
  const setValue = (el, v) => {
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
    setter.call(el, v);
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  };
  const inputs = [...document.querySelectorAll('input')];
  const user = inputs.find(i => i.type !== 'password');
  const pass = inputs.find(i => i.type === 'password');
  if (!user || !pass) return { ok: false, reason: 'input not found', count: inputs.length };
  setValue(user, ${JSON.stringify(username)});
  setValue(pass, ${JSON.stringify(password)});
  const btn = [...document.querySelectorAll('button')].find(b => (b.innerText || '').replace(/\\s+/g, '') === '登录');
  if (!btn) return { ok: false, reason: 'button not found' };
  btn.click();
  return { ok: true };
})()`;

// 点菜单项(触发一次接口请求)
// lead 端的菜单藏在"花名下拉"里,找不到时先点开触发元素(.user-tag),下一轮再点菜单项
const CLICK_MENU = `(() => {
  const target = ${JSON.stringify(menuText)};
  const pick = () => {
    const nodes = [...document.querySelectorAll('.n-menu-item-content, .n-dropdown-option-body, .n-dropdown-option, li, a, span, div')]
      .filter(e => (e.innerText || '').trim() === target);
    return nodes.length ? nodes[nodes.length - 1] : null;
  };
  const el = pick();
  if (el) {
    el.click();
    return { ok: true };
  }
  const trigger = document.querySelector('.user-tag') || document.querySelector('.n-tag');
  if (trigger) {
    trigger.click();
    return { ok: false, opened: true };
  }
  return { ok: false, reason: 'menu item not found: ' + target };
})()`;

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) {
    console.error('no page target; targets =', JSON.stringify(list.map(t => ({ type: t.type, url: t.url }))));
    process.exit(2);
  }
  console.log('target url =', page.url);

  const c = connect(page.webSocketDebuggerUrl);
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');

  console.log('\n=== ' + label + ' 端 401 跳转 ===');

  // 1. 环境确认:必须不是 Vite dev server(否则 history fallback 会掩盖问题)
  const origin = new URL(page.url).origin;
  check(!/5273|5274|5275/.test(origin), 'Tauri 加载的是静态资源源(非 Vite dev server)', 'origin=' + origin);

  // 2. 打开应用根路径 → 登录页
  await c.send('Page.navigate', { url: rootUrl + '/' });
  let state = null;
  for (let i = 0; i < 20; i++) {
    await sleep(600);
    try {
      state = await evalWithRetry(c, PAGE_STATE);
    } catch (e) { continue; }
    if (state && state.pathname === '/login' && state.inputCount >= 2) break;
  }
  console.log('  登录页状态: ' + JSON.stringify(state));
  check(!!state && state.pathname === '/login' && state.inputCount >= 2, '应用启动后停在登录页且表单已渲染');

  // 3. 真实登录
  const filled = await evalWithRetry(c, FILL_AND_LOGIN);
  check(!!filled && filled.ok, '填写账号密码并点击登录', JSON.stringify(filled));
  let logged = null;
  for (let i = 0; i < 20; i++) {
    await sleep(600);
    try {
      logged = await evalWithRetry(c, PAGE_STATE);
    } catch (e) { continue; }
    if (logged && logged.pathname !== '/login') break;
  }
  console.log('  登录后状态: ' + JSON.stringify(logged));
  check(!!logged && logged.pathname !== '/login', '登录成功并进入应用', logged ? logged.pathname : '');

  // 4. 把 token 换掉 → 下一个接口请求必然 401
  await evalWithRetry(c, `(() => { localStorage.setItem('access_token', 'invalid-token-for-401-test'); return true; })()`);

  // 5. 点一个会发请求的菜单 → 触发 401
  let clicked = null;
  for (let i = 0; i < 4; i++) {
    clicked = await evalWithRetry(c, CLICK_MENU);
    if (clicked && clicked.ok) break;
    await sleep(800);
  }
  check(!!clicked && clicked.ok, '点击菜单触发接口请求', JSON.stringify(clicked));

  let after = null;
  for (let i = 0; i < 20; i++) {
    await sleep(600);
    try {
      after = await evalWithRetry(c, PAGE_STATE);
    } catch (e) { continue; }
    if (after && after.pathname === '/login' && after.inputCount > 0) break;
  }
  console.log('  401 后页面状态: ' + JSON.stringify(after));
  check(!!after && after.pathname === '/login', '401 后 URL 变成 /login', after ? after.pathname : '');
  check(!!after && after.inputCount > 0, '登录表单真的渲染出来了(有输入框)', after ? 'inputCount=' + after.inputCount : '');
  check(!!after && after.textLen > 20, '页面不是白屏(有可见文本)', after ? 'textLen=' + after.textLen : '');
  await shot(c, label + '-auth-redirect-login.png');

  // 6. 对照:旧写法(window.location.href = '/login')在同一环境里会离开应用 → 404 空白页
  await evalWithRetry(c, `(() => { localStorage.removeItem('access_token'); return true; })()`);
  await evalWithRetry(c, `(() => { location.href = '/login'; return true; })()`);
  await sleep(2500);
  let oldState = null;
  try {
    oldState = await evalWithRetry(c, PAGE_STATE);
  } catch (e) { oldState = null; }
  console.log('  旧写法(location.href)后的页面状态: ' + JSON.stringify(oldState));
  check(!!oldState && oldState.inputCount === 0 && oldState.textLen < 200,
    '对照:旧写法 location.href 离开应用 → 表单消失(空白/404)',
    oldState ? 'inputCount=' + oldState.inputCount + ' textLen=' + oldState.textLen : 'no state');
  await shot(c, label + '-auth-redirect-old-behavior.png');

  console.log('\n断言 ' + checks + ' 项,失败 ' + failures + ' 项');
  process.exit(failures > 0 ? 1 : 0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });
