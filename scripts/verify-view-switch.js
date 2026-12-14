// P19 多维表格：视图切换器 + 视图筛选/排序 端到端验证
//
// 用法: node verify-view-switch.js <cdpBase> <outDir>
//   cdpBase  Chrome --remote-debugging-port 起的地址,如 http://127.0.0.1:9333
//   outDir   截图输出目录
//
// 验证内容:
//   1. 视图编排页出现「筛选条件」「排序」两张卡片
//   2. 带筛选/排序的视图在编排页能正确回显
//   3. 玩家列表出现「视图」切换器,切过去后列头跟着变
//   4. 切过去的视图确实按自己的筛选/排序出数（条数变少、金额降序）
//   5. 控制台无报错
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const APP = 'http://127.0.0.1:5273';
// 每次跑用不重名的临时视图（软删的同名会挡住新建）
const VIEW_NAME = 'ZZ视图验证-' + Date.now().toString().slice(-6);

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

const sleep = (ms) => new Promise(r => setTimeout(r, ms));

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

const TABLE_PROBE = `(() => {
  const ths = [...document.querySelectorAll('.n-data-table thead th')].map(t => (t.innerText || '').trim());
  const rows = [...document.querySelectorAll('.n-data-table tbody tr')];
  const cells = rows.slice(0, 8).map(r => [...r.querySelectorAll('td')].map(td => (td.innerText || '').trim()));
  return { headers: ths, rowCount: rows.length, cells };
})()`;

const SWITCHER_PROBE = `(() => {
  const el = [...document.querySelectorAll('.view-switcher')][0];
  if (!el) return { present: false };
  const sel = el.querySelector('.n-base-selection');
  return { present: true, text: (el.innerText || '').replace(/\\s+/g, ' ').trim(), value: sel ? (sel.innerText || '').trim() : '' };
})()`;

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) { console.error('no page target'); process.exit(2); }

  const consoleErrors = [];
  const c = connect(page.webSocketDebuggerUrl, (data) => {
    if (data.method === 'Runtime.consoleAPICalled' && data.params?.type === 'error') {
      consoleErrors.push((data.params.args || []).map(a => a.value ?? a.description ?? '').join(' '));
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
    window.__adminToken = j.data.access_token;
    return { ok: true };
  })()`);
  console.log('login =', JSON.stringify(login));
  if (!login || !login.ok) process.exit(3);
  // 记下 admin token —— 后面跑 follow 端时 localStorage 里是后端账号的 token,
  // 删视图必须用 admin 的
  const adminToken = await evalJs(c, `localStorage.getItem('access_token')`);

  // ---------- 1. 视图编排页：筛选条件 / 排序 卡片 ----------
  await c.send('Page.navigate', { url: APP + '/system/config?tab=views' });
  await sleep(2800);
  const editorProbe = await evalJs(c, `(() => {
    const txt = (document.body.innerText || '');
    return {
      hasFilterCard: txt.includes('筛选条件'),
      hasSortCard: txt.includes('排序（按什么排）'),
      hasAddFilter: txt.includes('添加条件'),
      hasAddSort: txt.includes('添加排序')
    };
  })()`);
  console.log('\n[1] 视图编排页');
  console.log('  ', JSON.stringify(editorProbe));
  await shot(c, 'vs-view-config.png');

  // ---------- 2. 建一个带筛选 + 排序的视图 ----------
  const created = await evalJs(c, `(async () => {
    const token = localStorage.getItem('access_token');
    const h = { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token };
    const body = {
      entity_type: 'player', name: '${VIEW_NAME}', view_kind: 'table', client: 'web',
      fields: [
        { code: 'player_id', width: 160, align: 'left' },
        { code: 'player_game_name', width: 120, align: 'left' },
        { code: 'total_order_amount', width: 110, align: 'right' }
      ],
      filters: [{ code: 'total_order_amount', operator: 'gte', value: 100 }],
      sorts: [{ code: 'total_order_amount', order: 'desc' }]
    };
    const r = await fetch('/api/v1/list-views', { method: 'POST', headers: h, body: JSON.stringify(body) });
    const j = await r.json();
    return { code: j.code, id: j.data && j.data.id, msg: j.message || '' };
  })()`);
  console.log('\n[2] 新建视图 =', JSON.stringify(created));
  if (!created || created.code !== 0) process.exit(4);
  const viewId = created.id;

  // ---------- 3. 编排页回显 ----------
  await c.send('Page.navigate', { url: APP + '/system/config?tab=views' });
  await sleep(2600);
  const clicked = await evalJs(c, `(() => {
    const items = [...document.querySelectorAll('.view-item')];
    const hit = items.find(i => (i.innerText || '').includes('${VIEW_NAME}'));
    if (!hit) return false;
    hit.click();
    return true;
  })()`);
  await sleep(1800);
  const echo = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.rule-row')].map(r => (r.innerText || '').replace(/\\s+/g, ' ').trim());
    const txt = (document.body.innerText || '');
    return { rows, hasTotalAmount: txt.includes('总金额') };
  })()`);
  console.log('\n[3] 编排页回显（点击=' + clicked + '）');
  console.log('  规则行:', JSON.stringify(echo.rows));
  // 滚到页面底部,拍筛选/排序两张卡片
  await evalJs(c, `(() => {
    const els = [...document.querySelectorAll('*')].filter(e => e.scrollHeight > e.clientHeight + 60 && e.clientHeight > 200);
    const t = els[els.length - 1];
    if (t) t.scrollTop = t.scrollHeight;
    else window.scrollTo(0, document.body.scrollHeight);
    return true;
  })()`);
  await sleep(900);
  await shot(c, 'vs-editor-rules.png');

  // ---------- 4. 玩家列表：切换器 ----------
  await c.send('Page.navigate', { url: APP + '/players' });
  await sleep(3000);
  const before = await evalJs(c, TABLE_PROBE);
  const swBefore = await evalJs(c, SWITCHER_PROBE);
  console.log('\n[4] 玩家列表（切换前）');
  console.log('  切换器:', JSON.stringify(swBefore));
  console.log('  列头:', (before.headers || []).join(' | '));
  console.log('  行数:', before.rowCount);
  await shot(c, 'vs-players-before.png');

  // 打开下拉并选中新视图
  const opened = await evalJs(c, `(() => {
    const el = document.querySelector('.view-switcher .n-base-selection');
    if (!el) return false;
    el.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    el.click();
    return true;
  })()`);
  await sleep(900);
  const picked = await evalJs(c, `(() => {
    const opts = [...document.querySelectorAll('.n-base-select-option')];
    const hit = opts.find(o => (o.innerText || '').includes('${VIEW_NAME}'));
    if (!hit) return { ok: false, count: opts.length, texts: opts.map(o => (o.innerText || '').trim()) };
    hit.click();
    return { ok: true };
  })()`);
  console.log('  下拉打开=' + opened + ' 选中=' + JSON.stringify(picked));
  await sleep(3000);
  const after = await evalJs(c, TABLE_PROBE);
  const swAfter = await evalJs(c, SWITCHER_PROBE);
  console.log('\n[5] 玩家列表（切换后）');
  console.log('  切换器:', JSON.stringify(swAfter));
  console.log('  列头:', (after.headers || []).join(' | '));
  console.log('  行数:', after.rowCount);
  console.log('  前 5 行:', JSON.stringify((after.cells || []).slice(0, 5)));
  await shot(c, 'vs-players-after.png');

  // ---------- 5. 其他页面的切换器 + 字段库 ----------
  const pageChecks = [];
  for (const p of [
    { name: '订单列表', url: '/orders', expect: true },
    { name: '注册列表', url: '/leads?tab=list', expect: true },
    { name: '注册对接池', url: '/leads?tab=pool', expect: false }
  ]) {
    await c.send('Page.navigate', { url: APP + p.url });
    await sleep(2600);
    const sw = await evalJs(c, SWITCHER_PROBE);
    pageChecks.push({ name: p.name, expect: p.expect, present: sw.present, text: sw.text });
  }
  console.log('\n[6] 各页面视图切换器');
  pageChecks.forEach(p => console.log(`  ${p.name}: 期望${p.expect ? '有' : '无'} → ${p.present ? '有' : '无'}  ${p.text || ''}`));

  // 字段库:玩家角色名 应该在「按字段概念」里出现,并标注落在哪些数据表
  await c.send('Page.navigate', { url: APP + '/system/config?tab=fields' });
  await sleep(2800);
  const lib = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table tbody tr')].map(r => (r.innerText || '').replace(/\\s+/g, ' ').trim());
    const hit = rows.find(r => r.startsWith('玩家角色名'));
    return { found: !!hit, text: hit || '', total: rows.length };
  })()`);
  console.log('\n[7] 字段库「玩家角色名」');
  console.log('  ', JSON.stringify(lib));
  await shot(c, 'vs-field-library.png');

  // ---------- 6. follow 端「我的玩家」 ----------
  await c.send('Page.navigate', { url: 'http://127.0.0.1:5275/login' });
  await sleep(2000);
  const followLogin = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'p14_ningchuan', password: 'test123', client: 'follow' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 200) };
    localStorage.setItem('access_token', j.data.access_token);
    return { ok: true };
  })()`);
  console.log('\n[8] follow 端登录 =', JSON.stringify(followLogin));
  let followSw = { present: false };
  if (followLogin && followLogin.ok) {
    await c.send('Page.navigate', { url: 'http://127.0.0.1:5275/leads' });
    await sleep(3000);
    followSw = await evalJs(c, `(() => {
      const el = document.querySelector('.view-switcher');
      const ths = [...document.querySelectorAll('.n-data-table thead th')].map(t => (t.innerText || '').trim());
      return {
        present: !!el,
        text: el ? (el.innerText || '').replace(/\\s+/g, ' ').trim() : '',
        headers: ths
      };
    })()`);
    console.log('  切换器:', JSON.stringify(followSw));
    await shot(c, 'vs-follow-leads.png');
  }

  // ---------- 7. 断言 ----------
  const failures = [];
  if (!editorProbe.hasFilterCard) failures.push('视图编排页缺「筛选条件」卡片');
  if (!editorProbe.hasSortCard) failures.push('视图编排页缺「排序」卡片');
  if (!editorProbe.hasAddFilter) failures.push('视图编排页缺「添加条件」按钮');
  if (!swBefore.present) failures.push('玩家列表没有视图切换器');
  if (!picked.ok) failures.push('切换器里选不到新视图');
  if (!(after.headers || []).includes('玩家角色名')) failures.push('切换后列头没有「玩家角色名」');
  // 视图 3 列 + 页面自带的「操作」列
  const expectHead = ['玩家 ID', '玩家角色名', '总金额'];
  const head3 = (after.headers || []).slice(0, 3);
  if (JSON.stringify(head3) !== JSON.stringify(expectHead)) {
    failures.push('切换后前三列不是 ' + expectHead.join('/') + '，实际 ' + head3.join('/'));
  }
  if (!(after.rowCount < before.rowCount)) failures.push('筛选后行数没有变少（' + before.rowCount + ' → ' + after.rowCount + '）');
  // 金额列降序
  const amountIdx = (after.headers || []).indexOf('总金额');
  if (amountIdx >= 0) {
    const amounts = (after.cells || []).map(r => Number(String(r[amountIdx] || '').replace(/,/g, ''))).filter(n => !isNaN(n));
    for (let i = 1; i < amounts.length; i++) {
      if (amounts[i] > amounts[i - 1]) { failures.push('总金额不是降序：' + amounts.slice(0, 6).join(',')); break; }
    }
    if (amounts.some(n => n < 100)) failures.push('筛选没生效：有金额 < 100 的行');
  } else {
    failures.push('切换后没有「总金额」列');
  }
  if (consoleErrors.length) failures.push('控制台报错: ' + consoleErrors.slice(0, 3).join(' | '));
  pageChecks.forEach(p => {
    if (p.present !== p.expect) failures.push(p.name + ' 的视图切换器' + (p.expect ? '没出现' : '不该出现却出现了'));
  });
  if (!lib.found) failures.push('字段库里找不到「玩家角色名」');
  if (followLogin && followLogin.ok && !followSw.present) failures.push('follow 端「我的玩家」没有视图切换器');
  if (followLogin && followLogin.ok && !(followSw.headers || []).includes('玩家角色名')) {
    failures.push('follow 端「我的玩家」列头没有「玩家角色名」');
  }

  // ---------- 6. 清理 ----------
  // ⚠️ 此时页面可能停在 follow 端(5275) —— 那边 localStorage 里是后端账号的 token,
  //    拿它删视图会被 403。必须用登录时存下的 admin token。
  const cleaned = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/list-views/${viewId}', {
      method: 'DELETE',
      headers: { Authorization: 'Bearer ${adminToken}' }
    });
    // 删除接口返回空体,别去 json() 它
    const txt = await r.text();
    return { status: r.status, body: txt.slice(0, 80) };
  })()`);
  console.log('\n已清理临时视图 id=' + viewId + ' -> ' + JSON.stringify(cleaned));
  if (!cleaned || cleaned.status !== 200) failures.push('临时视图没删干净（status=' + (cleaned && cleaned.status) + '）');

  console.log('\n================ 结果 ================');
  if (failures.length) {
    console.log('FAIL');
    failures.forEach(f => console.log('  - ' + f));
    process.exit(1);
  }
  console.log('PASS 全部通过');
  process.exit(0);
})().catch(e => {
  console.error('脚本异常:', e.message);
  process.exit(9);
});
