// 视图日期条件（yyyy-MM-dd 字符串）端到端渲染验证
//
// 用法: node verify-view-date-filter.js <cdpBase> <outDir>
//   cdpBase  Chrome --remote-debugging-port 起的地址,如 http://127.0.0.1:9333
//   outDir   截图输出目录
//
// 验证内容:
//   1. 视图里存的是毫秒时间戳时,编排页的日期选择器能显示出正确的日期(normalizeFilterValue)
//   2. 在日历面板里换一天,日期选择器写回模型的是 yyyy-MM-dd 字符串(不是时间戳)
//   3. 保存后 DB / 接口里存的是字符串,并且订单列表按这个日期筛出的条数
//      与列表自带的 start_date / end_date 筛选完全一致
//   4. 控制台无报错
//
// ⚠️ 目标日期是**动态找的**,不写死:
//   CI 上是空库(migrate + seed + seed_p14),种子数据的日期全是**相对当天**生成的;
//   本机是历史累积数据。写死某一天必然有一边找不到订单 —— 2026-09-25/26 那两天
//   的订单是早期手工造的测试数据,CI 上根本不存在。
//   现在改成:先用 /orders/stats?group_by=day 找出"确实有订单"的一天,再用它做断言;
//   日历面板如果不在那个月,用 .n-date-panel-month__prev/__next 翻过去。
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const APP = 'http://127.0.0.1:5273';
const VIEW_NAME = 'ZZ日期验证-' + Date.now().toString().slice(-6);

// 目标日期(PICK_DAY)在登录后动态确定,这里先占位
let PICK_DAY = '';
let INIT_DAY = '';
let INIT_MS = 0;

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

// 筛选条件卡片在首屏之下 —— 截图前先把日期选择器滚到视口中间
async function scrollToPicker(c) {
  await evalJs(c, `(() => {
    const el = document.querySelector('.rule-row .n-date-picker') || document.querySelector('.rule-row');
    if (el) el.scrollIntoView({ block: 'center' });
    return true;
  })()`);
  await sleep(600);
}

const failures = [];
function check(cond, what) {
  if (cond) console.log('  [PASS] ' + what);
  else {
    console.log('  [FAIL] ' + what);
    failures.push(what);
  }
}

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
  const adminToken = await evalJs(c, `localStorage.getItem('access_token')`);

  // ---------- 0. 找一个确实有订单的日期 ----------
  const found = await evalJs(c, `(async () => {
    const token = localStorage.getItem('access_token');
    const h = { Authorization: 'Bearer ' + token };
    const end = new Date();
    const start = new Date(end.getTime() - 180 * 86400000);
    const fmt = d => d.getFullYear() + '-' + String(d.getMonth()+1).padStart(2,'0') + '-' + String(d.getDate()).padStart(2,'0');
    const r = await fetch('/api/v1/orders/stats?group_by=day&start=' + fmt(start) + '&end=' + fmt(end), { headers: h });
    const j = await r.json();
    const trends = (j.data && j.data.trends) || [];
    const days = trends.filter(t => t.count > 0).map(t => t.date).sort();
    if (!days.length) return { ok: false, why: '库里没有任何订单(先跑 seed / seed_p14)', code: j.code };
    // 取最近的有订单的一天
    const day = days[days.length - 1];
    const hit = trends.find(t => t.date === day);
    return { ok: true, day, count: hit && hit.count, days: days.slice(-5) };
  })()`);
  console.log('\n[0] 找一个有订单的日期 =', JSON.stringify(found));
  if (!found || !found.ok) {
    console.error('找不到有订单的日期,脚本无法继续:', JSON.stringify(found));
    process.exit(10);
  }
  PICK_DAY = found.day;
  {
    // 前一天当"毫秒时间戳"的初始值(测 normalizeFilterValue 的回显)
    const d = new Date(PICK_DAY + 'T00:00:00');
    d.setDate(d.getDate() - 1);
    const fmt = (x) => x.getFullYear() + '-' + String(x.getMonth() + 1).padStart(2, '0') + '-' + String(x.getDate()).padStart(2, '0');
    INIT_DAY = fmt(d);
    INIT_MS = d.getTime();
  }
  console.log(`    目标日 = ${PICK_DAY}(该日 ${found.count} 笔)  初始回显日 = ${INIT_DAY}`);

  // ---------- 1. 建一个日期条件存的是「毫秒时间戳」的临时视图 ----------
  const created = await evalJs(c, `(async () => {
    const token = localStorage.getItem('access_token');
    const h = { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token };
    const body = {
      entity_type: 'order', name: ${JSON.stringify(VIEW_NAME)}, view_kind: 'table', client: 'web',
      fields: [
        { code: 'order_no', width: 180, align: 'left' },
        { code: 'order_time', width: 170, align: 'left' }
      ],
      filters: [{ code: 'order_time', operator: 'on', value: ${INIT_MS} }]
    };
    const r = await fetch('/api/v1/list-views', { method: 'POST', headers: h, body: JSON.stringify(body) });
    const j = await r.json();
    return { code: j.code, id: j.data && j.data.id, msg: j.message || '' };
  })()`);
  console.log('\n[1] 新建临时视图 =', JSON.stringify(created));
  if (!created || created.code !== 0) process.exit(4);
  const viewId = created.id;

  // ---------- 2. 编排页:切到订单表 → 选临时视图 → 日期选择器回显 ----------
  await c.send('Page.navigate', { url: APP + '/system/config?tab=views' });
  await waitFor(c, `document.querySelectorAll('.toolbar .n-base-selection').length > 0`, '编排页工具栏渲染出来', 25000);
  const switched = await evalJs(c, `(async () => {
    const sel = document.querySelector('.toolbar .n-base-selection');
    if (!sel) return { ok: false, why: 'no table select' };
    sel.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    sel.click();
    await new Promise(r => setTimeout(r, 800));
    const opts = [...document.querySelectorAll('.n-base-select-option')];
    const hit = opts.find(o => (o.innerText || '').trim() === '订单表');
    if (!hit) return { ok: false, why: 'option 订单表 not found', texts: opts.map(o => (o.innerText || '').trim()) };
    hit.click();
    return { ok: true };
  })()`);
  console.log('[2] 切到订单表 =', JSON.stringify(switched));
  // 等视图列表重新加载完(切实体后列表是异步换的,不等会挑不到刚建的临时视图)
  await waitFor(c, `document.querySelectorAll('.view-item').length > 0`, '视图列表渲染出来', 25000);

  const pickedView = await evalJs(c, `(() => {
    const items = [...document.querySelectorAll('.view-item')];
    const hit = items.find(i => (i.innerText || '').includes(${JSON.stringify(VIEW_NAME)}));
    if (!hit) return { ok: false, texts: items.map(i => (i.innerText || '').replace(/\\s+/g, ' ').trim()) };
    hit.click();
    return { ok: true };
  })()`);
  console.log('[2] 选中临时视图 =', JSON.stringify(pickedView));
  await waitFor(c, `(() => {
    const row = [...document.querySelectorAll('.rule-row')].find(r => r.querySelector('.n-date-picker'));
    return !!row;
  })()`, '编排页出现日期筛选行', 25000);

  const loaded = await evalJs(c, `(() => {
    const row = [...document.querySelectorAll('.rule-row')].find(r => r.querySelector('.n-date-picker'));
    if (!row) return { found: false, rows: [...document.querySelectorAll('.rule-row')].map(r => (r.innerText||'').trim()) };
    const input = row.querySelector('.n-date-picker input');
    const saveBtn = [...document.querySelectorAll('.editor-header button')].find(b => (b.innerText || '').trim() === '保存');
    return {
      found: true,
      rowText: (row.innerText || '').replace(/\\s+/g, ' ').trim(),
      inputValue: input ? input.value : null,
      saveDisabled: saveBtn ? !!saveBtn.disabled : null
    };
  })()`);
  console.log('[2] 编排页回显 =', JSON.stringify(loaded));
  check(loaded.found, '筛选行里有日期选择器');
  check(loaded.inputValue === INIT_DAY, `毫秒时间戳回显成 ${INIT_DAY}(实际 ${loaded.inputValue})`);
  check(loaded.saveDisabled === true, '未改动时「保存」是禁用的');
  await scrollToPicker(c);
  await shot(c, 'vd-editor-loaded.png');

  // ---------- 3. 打开日历,翻到目标月 → 点那一号 → 选择器写回字符串 ----------
  const opened = await evalJs(c, `(async () => {
    const row = [...document.querySelectorAll('.rule-row')].find(r => r.querySelector('.n-date-picker'));
    const input = row && row.querySelector('.n-date-picker input');
    if (!input) return { ok: false, why: 'no input' };
    input.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    input.click();
    await new Promise(r => setTimeout(r, 900));

    const target = ${JSON.stringify(PICK_DAY)};
    const ty = +target.slice(0, 4), tm = +target.slice(5, 7), td = String(+target.slice(8, 10));

    // 面板默认显示当前月,目标不在本月就翻过去
    const readMonth = () => {
      const el = document.querySelector('.n-date-panel-month__text') || document.querySelector('.n-date-panel-month');
      const txt = (el && el.innerText || '').trim();
      const m = txt.match(/(\\d{4})年\\s*(\\d{1,2})月/);
      return m ? { y: +m[1], m: +m[2] } : null;
    };
    let flips = 0;
    for (let i = 0; i < 24; i++) {
      const cur = readMonth();
      if (!cur) return { ok: false, why: 'month text not found' };
      const diff = (ty - cur.y) * 12 + (tm - cur.m);
      if (diff === 0) break;
      const btn = diff < 0
        ? document.querySelector('.n-date-panel-month__prev')
        : document.querySelector('.n-date-panel-month__next');
      if (!btn) return { ok: false, why: 'no prev/next button', cur };
      btn.click();
      flips++;
      await new Promise(r => setTimeout(r, 320));
    }

    const cells = [...document.querySelectorAll('.n-date-panel-date')]
      .filter(c => !c.className.includes('--excluded') && !c.className.includes('--disabled'));
    const hit = cells.find(c => (c.getAttribute('title') || '') === target)
      || cells.find(c => (c.textContent || '').trim() === td);
    if (!hit) {
      return { ok: false, why: 'day cell not found: ' + td, month: readMonth(),
               cells: cells.map(c => (c.textContent||'').trim()).slice(0, 40) };
    }
    hit.click();
    return { ok: true, flips, month: readMonth() };
  })()`);
  console.log('\n[3] 日历点目标日 =', JSON.stringify(opened));
  check(!!opened.ok, '日历里点到了目标日期', JSON.stringify(opened));
  await sleep(1000);

  const afterPick = await evalJs(c, `(() => {
    const row = [...document.querySelectorAll('.rule-row')].find(r => r.querySelector('.n-date-picker'));
    const input = row && row.querySelector('.n-date-picker input');
    const saveBtn = [...document.querySelectorAll('.editor-header button')].find(b => (b.innerText || '').trim() === '保存');
    return {
      inputValue: input ? input.value : null,
      saveDisabled: saveBtn ? !!saveBtn.disabled : null,
      dirtyTag: (document.body.innerText || '').includes('有未保存改动')
    };
  })()`);
  console.log('[3] 选择后 =', JSON.stringify(afterPick));
  check(afterPick.inputValue === PICK_DAY, `选择器显示 ${PICK_DAY}(实际 ${afterPick.inputValue})`);
  check(afterPick.saveDisabled === false, '改动后「保存」可点');
  await scrollToPicker(c);
  await shot(c, 'vd-editor-picked.png');

  // ---------- 4. 保存 → 接口里存的是字符串 ----------
  const saved = await evalJs(c, `(async () => {
    const btn = [...document.querySelectorAll('.editor-header button')].find(b => (b.innerText || '').trim() === '保存');
    if (!btn) return { ok: false, why: 'no save btn' };
    btn.click();
    const token = localStorage.getItem('access_token');
    const target = ${JSON.stringify(PICK_DAY)};
    // 保存是异步的 —— 轮询接口,等筛选值真的落库(固定 sleep 在慢机器上会读到旧值)
    let filters = [];
    for (let i = 0; i < 40; i++) {
      await new Promise(r => setTimeout(r, 500));
      const r = await fetch('/api/v1/list-views/${viewId}', { headers: { Authorization: 'Bearer ' + token } });
      const j = await r.json();
      filters = (j.data && j.data.filters) || [];
      if (filters.length === 1 && filters[0].value === target) break;
    }
    return { ok: true, filters, valueType: filters.length ? typeof filters[0].value : null, toast: (document.body.innerText||'').includes('已保存') };
  })()`);
  console.log('\n[4] 保存后接口返回 =', JSON.stringify(saved));
  check(saved.ok && saved.filters.length === 1, '保存后仍有 1 条筛选');
  check(saved.valueType === 'string', `筛选值是字符串(实际 ${saved.valueType})`);
  check(saved.filters.length === 1 && saved.filters[0].value === PICK_DAY, `筛选值 = ${PICK_DAY}(实际 ${saved.filters[0] && saved.filters[0].value})`);
  await scrollToPicker(c);
  await shot(c, 'vd-editor-saved.png');

  // ---------- 5. 订单列表:视图筛选 == 列表自带日期筛选 ----------
  const listCheck = await evalJs(c, `(async () => {
    const token = localStorage.getItem('access_token');
    const h = { Authorization: 'Bearer ' + token };
    const a = await (await fetch('/api/v1/orders?view_id=${viewId}&page_size=1', { headers: h })).json();
    const b = await (await fetch('/api/v1/orders?start_date=${PICK_DAY}&end_date=${PICK_DAY}&page_size=1', { headers: h })).json();
    return { viewTotal: a.data && a.data.total, dateTotal: b.data && b.data.total, viewCode: a.code, dateCode: b.code };
  })()`);
  console.log('\n[5] 订单列表条数 =', JSON.stringify(listCheck));
  check(listCheck.viewCode === 0 && listCheck.dateCode === 0, '两个列表接口都返回 code=0(没有 500)');
  check(listCheck.viewTotal === listCheck.dateTotal, `视图筛选条数 = 日期筛选条数(${listCheck.viewTotal} / ${listCheck.dateTotal})`);
  check(Number(listCheck.viewTotal) > 0, `该日期确实有订单(${listCheck.viewTotal})`);

  // ---------- 6. 控制台 ----------
  check(consoleErrors.length === 0, '控制台无报错' + (consoleErrors.length ? ': ' + consoleErrors.slice(0, 3).join(' | ') : ''));

  // ---------- 7. 清理 ----------
  const cleaned = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/list-views/${viewId}', {
      method: 'DELETE',
      headers: { Authorization: 'Bearer ${adminToken}' }
    });
    const txt = await r.text();
    return { status: r.status, body: txt.slice(0, 80) };
  })()`);
  console.log('\n已清理临时视图 id=' + viewId + ' -> ' + JSON.stringify(cleaned));
  check(cleaned && cleaned.status === 200, '临时视图已删除');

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
