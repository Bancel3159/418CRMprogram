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

// CI 上 Vite 是冷启动 + 共享 runner 会抖动,固定 sleep 容易在渲染完成前就断言 —— 轮询等条件成立
async function waitFor(c, expr, what, timeoutMs = 20000) {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    let ok = false;
    try { ok = await evalJs(c, expr); } catch { ok = false; }
    if (ok) return true;
    if (Date.now() > deadline) {
      console.log('  [TIMEOUT] 等不到:' + what);
      return false;
    }
    await sleep(500);
  }
}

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
  // 等首屏请求真的落地(loading 消失 + 有行或空态)——
  // 不等就点「重置」的话,首屏那条(带过滤的)响应可能后到,把重置的结果盖回去
  await waitFor(c, `(() => {
    if (document.querySelector('.n-data-table-loading-wrapper')) return false;
    return document.querySelectorAll('.n-data-table tbody tr').length > 0
      || !!document.querySelector('.n-data-table-empty');
  })()`, '订单列表首屏加载完成', 25000);

  // ⚠️ 订单列表默认过滤「归属状态 = 待人工绑定」(见 web/src/views/orders/List.vue 的
  //    filter.attribution_status 初值)。种子数据里订单全部已归属(待人工 = 0 笔),
  //    默认过滤下表是空的 —— 断言「每行都有游戏代码」就无从谈起。
  //    先点「重置」清掉过滤,再按全量订单断言(这才是「游戏代码列有值」要验的东西)。
  //
  //    判据不能用「行文本变了」—— 重渲染时文本的细微差异(空白/省略号)会提前触发,
  //    读到的还是没刷新的旧表。要等**最后一个 /orders 请求不再带 attribution_status**
  //    且 loading 消失、且有行,才算重置真的生效了。
  const resetRes = await evalJs(c, `(() => {
    const btn = [...document.querySelectorAll('button')].find(b => (b.innerText || '').trim() === '重置');
    if (!btn) return { ok: false, why: 'no 重置 button' };
    btn.click();
    return { ok: true };
  })()`);
  console.log('\n[1] 清掉默认归属过滤 =', JSON.stringify(resetRes));
  check(!!resetRes.ok, '订单列表有「重置」按钮可清掉默认过滤');
  const resetOk = await waitFor(c, `(() => {
    if (document.querySelector('.n-data-table-loading-wrapper')) return false;
    const reqs = performance.getEntriesByType('resource').map(e => e.name).filter(u => u.includes('/api/v1/orders'));
    const last = reqs.length ? reqs[reqs.length - 1] : '';
    if (last.includes('attribution_status=pending_attribution')) return false;
    return document.querySelectorAll('.n-data-table tbody tr').length > 0;
  })()`, '重置后按全量订单重新加载', 25000);
  check(resetOk, '重置后订单列表换成了全量订单(默认的「待人工绑定」过滤已清掉)');

  const orders = await evalJs(c, TABLE_PROBE);
  console.log('\n[1] 订单列表');
  console.log('  列头: ' + (orders.headers || []).join(' | '));
  const gi = (orders.headers || []).indexOf('游戏代码');
  const codeCells = gi >= 0 ? (orders.cells || []).map((r) => r[gi]) : [];
  console.log('  游戏代码列取值: ' + JSON.stringify(codeCells));
  check(gi >= 0, '订单列表有「游戏代码」列');
  check(orders.rowCount > 0, `订单列表有数据(${orders.rowCount} 行)`);
  check(codeCells.length > 0 && codeCells.every((v) => v && v !== '—'), '游戏代码列每一行都有值(不是「—」)');
  check(codeCells.some((v) => /^[A-Z0-9_]+$/.test(String(v))), '游戏代码列是游戏代码(如 P14PUBG)');
  await shot(c, 's5-orders.png');

  // ---------- 2. 注册列表:切换器不列出「对接池」 ----------
  await c.send('Page.navigate', { url: APP + '/leads?tab=list' });
  await waitFor(c, `(() => {
    if (document.querySelector('.n-data-table-loading-wrapper')) return false;
    return document.querySelectorAll('.n-data-table tbody tr').length > 0;
  })()`, '注册列表渲染出行', 25000);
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
  await waitFor(c, `(() => {
    if (document.querySelector('.n-data-table-loading-wrapper')) return false;
    const panes = [...document.querySelectorAll('.n-tab-pane')].filter(p => {
      const r = p.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    });
    return panes.length > 0 && document.querySelectorAll('.n-data-table tbody tr').length > 0;
  })()`, '游戏管理页有可见 tab 内容且有行', 25000);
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
  await waitFor(c, `(() => {
    if (document.querySelector('.n-data-table-loading-wrapper')) return false;
    return document.querySelectorAll('.n-data-table tbody tr').length > 0;
  })()`, '游戏列表渲染出行', 25000);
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
