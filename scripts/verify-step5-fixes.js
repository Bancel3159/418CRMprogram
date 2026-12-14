// 步骤 5 修复的端到端渲染验证
//
// 用法: node verify-step5-fixes.js <cdpBase> <outDir>
//   cdpBase  Chrome --remote-debugging-port 起的地址,如 http://127.0.0.1:9333
//   outDir   截图输出目录
//
// 验证内容:
//   1. 订单列表「游戏代码」列有值(之前取数路径错,整列都是「—」)
//   2. 注册列表的视图切换器不再列出「对接池」(它有自己的 tab,切了也没反应)
//   3. /system/partners 旧链接跳到游戏管理后有内容(之前 ?tab=partners 无对应 tab → 白屏)
//   4. 控制台无报错
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const APP = 'http://127.0.0.1:5273';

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
    throw new Error(r.exceptionDetails.exception?.description || 'eval exception');
  }
  return r.result?.value;
}

async function shot(c, file) {
  const r = await c.send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(path.join(outDir, file), Buffer.from(r.data, 'base64'));
  console.log('  saved', file);
}

const failures = [];
function check(cond, what) {
  if (cond) console.log('  [PASS] ' + what);
  else {
    console.log('  [FAIL] ' + what);
    failures.push(what);
  }
}

const TABLE_PROBE = `(() => {
  const ths = [...document.querySelectorAll('.n-data-table thead th')].map(t => (t.innerText || '').trim());
  const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
  const cells = rows.slice(0, 8).map(r => [...r.querySelectorAll('td')].map(td => (td.innerText || '').trim()));
  return { headers: ths, rowCount: rows.length, cells };
})()`;

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find((t) => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) { console.error('no page target'); process.exit(2); }

  const consoleErrors = [];
  const c = connect(page.webSocketDebuggerUrl, (data) => {
    if (data.method === 'Runtime.consoleAPICalled' && data.params?.type === 'error') {
      consoleErrors.push((data.params.args || []).map((a) => a.value ?? a.description ?? '').join(' '));
    }
    if (data.method === 'Runtime.exceptionThrown') {
      consoleErrors.push(data.params?.exceptionDetails?.exception?.description || 'exception');
    }
  });
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');
  await c.send('Log.enable');

  // ---------- 登录 ----------
  await c.send('Page.navigate', { url: APP + '/login' });
  await sleep(1500);
  const login = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'admin', password: 'admin123', client: 'web' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 200) };
    localStorage.setItem('access_token', j.data.access_token);
    localStorage.setItem('refresh_token', j.data.refresh_token);
    return { ok: true };
  })()`);
  console.log('login =', JSON.stringify(login));
  if (!login || !login.ok) process.exit(3);

  // ---------- 1. 订单列表:游戏代码列有值 ----------
  await c.send('Page.navigate', { url: APP + '/orders' });
  await sleep(3000);
  const orders = await evalJs(c, TABLE_PROBE);
  console.log('\n[1] 订单列表');
  console.log('  列头: ' + (orders.headers || []).join(' | '));
  const gi = (orders.headers || []).indexOf('游戏代码');
  const codeCells = gi >= 0 ? (orders.cells || []).map((r) => r[gi]) : [];
  console.log('  游戏代码列取值: ' + JSON.stringify(codeCells));
  check(gi >= 0, '订单列表有「游戏代码」列');
  check(codeCells.length > 0 && codeCells.every((v) => v && v !== '—'), '游戏代码列每一行都有值(不是「—」)');
  check(codeCells.some((v) => /^[A-Z0-9_]+$/.test(String(v))), '游戏代码列是游戏代码(如 P14PUBG)');
  await shot(c, 's5-orders.png');

  // ---------- 2. 注册列表:切换器不列出「对接池」 ----------
  await c.send('Page.navigate', { url: APP + '/leads?tab=list' });
  await sleep(3000);
  const sw = await evalJs(c, `(() => {
    const el = document.querySelector('.view-switcher');
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
    return {
      present: !!el,
      text: el ? (el.innerText || '').replace(/\\s+/g, ' ').trim() : '',
      hasSelect: !!(el && el.querySelector('.n-base-selection')),
      rowCount: rows.length,
      firstRow: rows[0] ? (rows[0].innerText || '').replace(/\\s+/g, ' ').trim().slice(0, 120) : ''
    };
  })()`);
  console.log('\n[2] 注册列表');
  console.log('  切换器: ' + JSON.stringify(sw));
  check(sw.present, '注册列表有视图切换器');
  check(!sw.text.includes('对接池'), '切换器里没有「对接池」');
  check(sw.rowCount > 0, `注册列表有数据(${sw.rowCount} 行)`);
  await shot(c, 's5-leads-list.png');

  // ---------- 3. 旧链接 /system/partners 不再白屏 ----------
  await c.send('Page.navigate', { url: APP + '/system/partners' });
  await sleep(3200);
  const partners = await evalJs(c, `(() => {
    const tabs = [...document.querySelectorAll('.n-tabs .n-tabs-tab')].map(t => (t.innerText || '').trim());
    const active = [...document.querySelectorAll('.n-tabs .n-tabs-tab--active')].map(t => (t.innerText || '').trim());
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
    const panes = [...document.querySelectorAll('.n-tab-pane')].filter(p => {
      const r = p.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    });
    return {
      href: location.href,
      tabs,
      active,
      rowCount: rows.length,
      visiblePanes: panes.length,
      paneText: panes.map(p => (p.innerText || '').replace(/\\s+/g, ' ').trim().slice(0, 80))
    };
  })()`);
  console.log('\n[3] /system/partners');
  console.log('  ' + JSON.stringify(partners));
  check(!partners.href.includes('tab=partners'), '旧链接不再带 ?tab=partners');
  check(partners.visiblePanes > 0, '页面有可见的 tab 内容(不是白屏)');
  check(partners.rowCount > 0, `游戏列表有数据(${partners.rowCount} 行)`);
  await shot(c, 's5-partners-redirect.png');

  // 3.1 直接手输 ?tab=partners 也必须回落,不能白屏
  await c.send('Page.navigate', { url: APP + '/system/games?tab=partners' });
  await sleep(3200);
  const badTab = await evalJs(c, `(() => {
    const active = [...document.querySelectorAll('.n-tabs .n-tabs-tab--active')].map(t => (t.innerText || '').trim());
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
    return { active, rowCount: rows.length };
  })()`);
  console.log('\n[3.1] /system/games?tab=partners');
  console.log('  ' + JSON.stringify(badTab));
  check(badTab.active.includes('游戏列表'), '未知 tab 回落到「游戏列表」');
  check(badTab.rowCount > 0, `游戏列表有数据(${badTab.rowCount} 行)`);
  await shot(c, 's5-bad-tab.png');

  // ---------- 4. 控制台 ----------
  check(consoleErrors.length === 0, '控制台无报错' + (consoleErrors.length ? ': ' + consoleErrors.slice(0, 3).join(' | ') : ''));

  console.log('\n================ 结果 ================');
  if (failures.length) {
    console.log('FAIL');
    failures.forEach((f) => console.log('  - ' + f));
    process.exit(1);
  }
  console.log('PASS 全部通过');
  process.exit(0);
})().catch((e) => {
  console.error('脚本异常:', e.message);
  process.exit(9);
});
