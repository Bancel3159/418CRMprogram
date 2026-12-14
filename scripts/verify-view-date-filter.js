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
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const APP = 'http://127.0.0.1:5273';
const VIEW_NAME = 'ZZ日期验证-' + Date.now().toString().slice(-6);

// 2026-09-25 00:00:00 +08:00 = 2026-09-24 16:00 UTC
const INIT_DAY = '2026-09-25';
const INIT_MS = Date.UTC(2026, 8, 24, 16, 0, 0);
const PICK_DAY = '2026-09-26';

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
  await sleep(2800);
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
  await sleep(1200);

  const pickedView = await evalJs(c, `(() => {
    const items = [...document.querySelectorAll('.view-item')];
    const hit = items.find(i => (i.innerText || '').includes(${JSON.stringify(VIEW_NAME)}));
    if (!hit) return { ok: false, texts: items.map(i => (i.innerText || '').replace(/\\s+/g, ' ').trim()) };
    hit.click();
    return { ok: true };
  })()`);
  console.log('[2] 选中临时视图 =', JSON.stringify(pickedView));
  await sleep(2200);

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

  // ---------- 3. 打开日历,点 26 号 → 选择器写回字符串 ----------
  const opened = await evalJs(c, `(async () => {
    const row = [...document.querySelectorAll('.rule-row')].find(r => r.querySelector('.n-date-picker'));
    const input = row && row.querySelector('.n-date-picker input');
    if (!input) return { ok: false, why: 'no input' };
    input.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    input.click();
    await new Promise(r => setTimeout(r, 900));
    const cells = [...document.querySelectorAll('.n-date-panel-date')]
      .filter(c => !c.className.includes('--excluded') && !c.className.includes('--disabled'));
    const hit = cells.find(c => (c.textContent || '').trim() === '26');
    if (!hit) {
      return { ok: false, why: 'day cell 26 not found', cells: cells.map(c => (c.textContent||'').trim()).slice(0, 40) };
    }
    hit.click();
    return { ok: true, month: (document.querySelector('.n-date-panel-month') || {}).innerText || '' };
  })()`);
  console.log('\n[3] 日历点 26 号 =', JSON.stringify(opened));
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
    await new Promise(r => setTimeout(r, 2200));
    const token = localStorage.getItem('access_token');
    const r = await fetch('/api/v1/list-views/${viewId}', { headers: { Authorization: 'Bearer ' + token } });
    const j = await r.json();
    const f = (j.data && j.data.filters) || [];
    return { ok: true, filters: f, valueType: f.length ? typeof f[0].value : null, toast: (document.body.innerText||'').includes('已保存') };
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
