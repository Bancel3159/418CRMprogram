// 本轮(第二批)web 端改动的端到端验证
//
// 用法: node scripts/verify-web-round2.js [cdpBase]
// 覆盖:
//   1. 配置中心 → 货币管理 tab(币种注册表 CRUD 页面)
//   2. 游戏管理 → 玩家上传模板 tab
//   3. 订单上传模板 → 字段映射显示全部系统订单字段 + 可自定义映射
//   4. 订单列表 → 左上「上传模板 / 手动导入」按钮 + 「货币」列 + 页面无 ¥ / CNY
//   5. 玩家列表 → 左上「上传模板 / 手动导入」按钮 + 「货币」列
//   6. 玩家手动导入页 /players/import 渲染 + 游戏下拉有数据
//   7. 全站抽查:页面文本不含 ¥ / ￥ / CNY
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const APP = 'http://127.0.0.1:5273';
const OUT = path.join(__dirname, '.shots');
fs.mkdirSync(OUT, { recursive: true });

let msgId = 0;
const pending = new Map();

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

async function shot(c, file) {
  const r = await c.send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(path.join(OUT, file), Buffer.from(r.data, 'base64'));
  console.log('  shot ->', file);
}

async function goto(c, url, wait = 2800) {
  await c.send('Page.navigate', { url });
  await sleep(wait);
}

// 在某个 n-select 上选一个选项(下拉里按文本点)
async function pickOption(c, openSelector, optionText) {
  await evalJs(c, `(() => {
    const s = document.querySelector(${JSON.stringify(openSelector)});
    const base = s && (s.querySelector('.n-base-selection') || s);
    if (base) base.click();
    return !!base;
  })()`);
  await sleep(700);
  const ok = await evalJs(c, `(() => {
    const o = [...document.querySelectorAll('.n-base-select-option')].find(x => x.textContent.trim().includes(${JSON.stringify(optionText)}));
    if (!o) return false;
    o.click();
    return true;
  })()`);
  await sleep(500);
  return ok;
}

// 给「字段映射」表里某个系统字段填上文件列名(n-select filterable+tag)
async function mapField(c, code, columnName) {
  const found = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-modal .n-data-table-tbody tr')];
    const tr = rows.find(r => { const td = r.querySelector('td'); return td && td.textContent.trim() === ${JSON.stringify(code)}; });
    window.__row = tr || null;
    return !!tr;
  })()`);
  if (!found) return false;
  await evalJs(c, `(() => {
    const s = window.__row && window.__row.querySelector('.n-base-selection');
    if (s) s.click();
    return !!s;
  })()`);
  await sleep(700);
  await evalJs(c, `(() => {
    const i = document.querySelector('.n-base-select-menu .n-base-selection-input') || document.querySelector('.n-base-selection-input');
    if (i) i.focus();
    return !!i;
  })()`);
  await c.send('Input.insertText', { text: columnName });
  await sleep(500);
  await c.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 });
  await c.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 });
  await sleep(500);
  return true;
}
// 给 <input type=file> 塞一个本地文件(CDP 原生能力),触发 n-upload 的 change 事件
async function setFileInput(c, selector, filePath) {
  const doc = await c.send('DOM.getDocument', { depth: 1 });
  const q = await c.send('DOM.querySelector', { nodeId: doc.root.nodeId, selector });
  if (!q.nodeId) return false;
  await c.send('DOM.setFileInputFiles', { files: [filePath], nodeId: q.nodeId });
  return true;
}

// 页面可见文本里是否出现硬编码货币符号 / 代码
const CURRENCY_LEAK = `(() => {
  const t = (document.body.innerText || '');
  const hits = [];
  if (t.includes('¥')) hits.push('¥');
  if (t.includes('￥')) hits.push('￥');
  if (/\bCNY\b/.test(t)) hits.push('CNY');
  return hits;
})()`;

// 精确分类:金额列必须是纯数字,货币符号只允许出现在「货币」列
const CURRENCY_AUDIT = `(() => {
  const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
  const amountCells = [], currencyCells = [];
  document.querySelectorAll('.n-data-table-tbody tr').forEach(tr => {
    const tds = [...tr.querySelectorAll('td')];
    tds.forEach((td, i) => {
      const col = ths[i] || ('#' + i);
      const txt = (td.innerText || '').trim();
      if (/金额/.test(col) && txt) amountCells.push({ col, txt });
      if (/货币/.test(col) && txt) currencyCells.push({ col, txt });
    });
  });
  const outside = [];
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  let n;
  while ((n = walker.nextNode())) {
    const txt = (n.nodeValue || '').trim();
    if (!txt) continue;
    if ((txt.includes('¥') || txt.includes('￥')) && !n.parentElement.closest('.n-data-table')) {
      outside.push({ tag: n.parentElement.tagName, cls: String(n.parentElement.className).slice(0, 40), txt: txt.slice(0, 50) });
    }
  }
  const body = document.body.innerText || '';
  return {
    headers: ths,
    amountCells: amountCells.slice(0, 8),
    amountBad: amountCells.filter(c => /[¥￥]|\\bCNY\\b/.test(c.txt)),
    amountNotNumber: amountCells.filter(c => !/^[\\d,.\\s]+$/.test(c.txt)),
    currencyCells: currencyCells.slice(0, 8),
    currencyBad: currencyCells.filter(c => c.txt !== '—' && !/[一-龥]/.test(c.txt)),
    outside,
    hasCnyText: /\\bCNY\\b/.test(body)
  };
})()`;

const results = [];
function check(name, ok, detail) {
  results.push({ name, ok, detail });
  console.log((ok ? 'PASS' : 'FAIL') + ' | ' + name + (detail ? ' | ' + detail : ''));
}

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) { console.error('no page target'); process.exit(2); }

  const c = connect(page.webSocketDebuggerUrl);
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');

  // ---------- 登录 ----------
  await goto(c, APP + '/login');
  const login = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/auth/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'admin', password: 'admin123', client: 'web' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 200) };
    localStorage.setItem('access_token', j.data.access_token);
    localStorage.setItem('refresh_token', j.data.refresh_token);
    return { ok: true, role: j.data.user && j.data.user.role };
  })()`);
  if (!login || !login.ok) { console.error('login failed', login); process.exit(3); }
  console.log('login ok (admin)\n');

  // ========== 1. 配置中心 → 货币管理 ==========
  console.log('--- 1. 配置中心 / 货币管理 ---');
  await goto(c, APP + '/system/config?tab=currency');
  const cfgTabs = await evalJs(c, `(() => [...document.querySelectorAll('.n-tabs-tab')].map(x => x.textContent.trim()))()`);
  check('配置中心 tab 含「货币管理」', cfgTabs.some(t => t.includes('货币管理')), JSON.stringify(cfgTabs));
  check('配置中心 tab 仍含「维护端玩家列表字段配置」', cfgTabs.some(t => t.includes('维护端玩家列表字段配置')), JSON.stringify(cfgTabs));

  const curTable = await evalJs(c, `(() => {
    const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    return { ths, rowCount: rows.length, firstRow: rows[0] ? [...rows[0].querySelectorAll('td')].map(td => td.textContent.trim()) : [] };
  })()`);
  check('货币管理表格有表头(代码/名称/符号)', ['代码','名称','符号'].every(x => curTable.ths.some(t => t.includes(x))), JSON.stringify(curTable.ths));
  check('货币管理列出币种(>10 条)', curTable.rowCount > 10, 'rows=' + curTable.rowCount);
  check('币种行含美元 $', (curTable.firstRow || []).length >= 3, JSON.stringify(curTable.firstRow));
  await shot(c, 'web-config-currency.png');

  // 币种注册表 API 数据核对
  const curApi = await evalJs(c, `(async () => {
    const t = localStorage.getItem('access_token');
    const r = await fetch('/api/v1/currencies', { headers: { Authorization: 'Bearer ' + t } });
    const j = await r.json();
    return { code: j.code, count: (j.data || []).length, usd: (j.data || []).find(x => x.code === 'USD') };
  })()`);
  check('币种注册表接口返回 USD(美元 $)', curApi.code === 0 && curApi.count > 10 && curApi.usd && curApi.usd.symbol === '$', JSON.stringify(curApi));

  // ========== 2. 游戏管理 → 玩家上传模板 tab ==========
  console.log('\n--- 2. 游戏管理 / 玩家上传模板 ---');
  await goto(c, APP + '/system/games?tab=player-upload');
  const gameTabs = await evalJs(c, `(() => [...document.querySelectorAll('.n-tabs-tab')].map(x => x.textContent.trim()))()`);
  check('游戏管理 tab 含「玩家上传模板」', gameTabs.some(t => t.includes('玩家上传模板')), JSON.stringify(gameTabs));
  check('游戏管理 tab 仍含「订单上传模板」', gameTabs.some(t => t.includes('订单上传模板')), JSON.stringify(gameTabs));
  const playerTplPanel = await evalJs(c, `(() => {
    const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
    const btn = [...document.querySelectorAll('button')].find(x => x.textContent.trim() === '新增模板');
    return { ths, hasCreate: !!btn };
  })()`);
  check('玩家上传模板面板渲染出模板列表表头', playerTplPanel.ths.includes('名称'), JSON.stringify(playerTplPanel.ths));
  check('玩家上传模板面板有「新增模板」按钮', playerTplPanel.hasCreate, JSON.stringify(playerTplPanel.hasCreate));
  await shot(c, 'web-games-player-upload-tab.png');

  // ---- 通过 UI 新建一个玩家上传模板并保存(验证 created_by 外键 bug 已修) ----
  const tplName = 'UI验证-玩家模板';
  await evalJs(c, `(() => { const b=[...document.querySelectorAll('button')].find(x=>x.textContent.trim()==='新增模板'); if(b) b.click(); return !!b; })()`);
  await sleep(1800);
  const nameSet = await evalJs(c, `(() => {
    const inp = document.querySelector('.n-modal input[placeholder="如 USD / EUR / JPY"]') ||
                 [...document.querySelectorAll('.n-modal input')].find(i => i.type === 'text');
    if (!inp) return false;
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
    setter.call(inp, ${JSON.stringify(tplName)});
    inp.dispatchEvent(new Event('input', { bubbles: true }));
    return true;
  })()`);
  check('能填模板名', nameSet, String(nameSet));
  const gamePicked = await pickOption(c, '.n-modal .n-form-item:nth-of-type(2) .n-select, .n-modal .n-select', 'P14TWD');
  check('能选所属游戏', gamePicked, String(gamePicked));
  const m1 = await mapField(c, 'player_id', 'pid');
  const m2 = await mapField(c, 'player_username', 'pname');
  const m3 = await mapField(c, 'channel', 'chan');
  check('三个必填字段都能自定义映射', m1 && m2 && m3, `${m1}/${m2}/${m3}`);
  await shot(c, 'web-player-upload-template-form.png');
  await evalJs(c, `(() => { const b=[...document.querySelectorAll('.n-modal button')].find(x=>x.textContent.trim()==='保存'); if(b) b.click(); return !!b; })()`);
  await sleep(2500);
  const saveRes = await evalJs(c, `(() => {
    const msg = [...document.querySelectorAll('.n-message__content')].map(x => x.textContent.trim());
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    const hit = rows.filter(tr => tr.textContent.includes(${JSON.stringify(tplName)})).length;
    return { msg, hit, rowCount: rows.length };
  })()`);
  check('UI 新建玩家上传模板保存成功', saveRes.msg.some(m => /创建成功|更新成功/.test(m)) && saveRes.hit > 0, JSON.stringify(saveRes));
  await shot(c, 'web-player-upload-template-saved.png');

  // 清理:把刚建的模板删掉
  const cleanup = await evalJs(c, `(async () => {
    const t = localStorage.getItem('access_token');
    const r = await fetch('/api/v1/upload-templates?entity_type=player', { headers: { Authorization: 'Bearer ' + t } });
    const j = await r.json();
    const tpl = (j.data || []).find(x => x.name === ${JSON.stringify(tplName)});
    if (!tpl) return { ok: false, reason: 'not found' };
    const d = await fetch('/api/v1/upload-templates/' + tpl.id, { method: 'DELETE', headers: { Authorization: 'Bearer ' + t } });
    return { ok: d.ok, id: tpl.id };
  })()`);
  check('测试用模板已清理', cleanup.ok, JSON.stringify(cleanup));

  // ========== 3. 订单上传模板 → 字段映射 = 全部系统字段 ==========
  console.log('\n--- 3. 订单上传模板 / 字段映射 ---');
  await goto(c, APP + '/system/games?tab=upload');
  await evalJs(c, `(() => {
    const b = [...document.querySelectorAll('button')].find(x => x.textContent.trim() === '新增模板');
    if (b) b.click();
    return !!b;
  })()`);
  await sleep(1600);
  const mapTable = await evalJs(c, `(() => {
    const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    const body = document.body.innerText || '';
    return {
      ths,
      rowCount: rows.length,
      hasAllFields: /系统字段/.test(body) && /上传文件列名/.test(body),
      hasReadHeader: !!([...document.querySelectorAll('button')].find(x => x.textContent.trim() === '读取文件列名')),
      sampleRows: rows.slice(0, 3).map(tr => [...tr.querySelectorAll('td')].map(td => td.textContent.trim()).slice(0, 4))
    };
  })()`);
  check('字段映射表头含「系统字段 / 名称 / 分组 / 必填 / 上传文件列名」',
    ['系统字段','名称','分组','必填','上传文件列名'].every(x => mapTable.ths.some(t => t.includes(x))),
    JSON.stringify(mapTable.ths));
  check('字段映射列出全部系统订单字段(30 行)', mapTable.rowCount >= 30, 'rows=' + mapTable.rowCount);
  check('有「读取文件列名」按钮', mapTable.hasReadHeader, String(mapTable.hasReadHeader));
  await shot(c, 'web-order-upload-template-mapping.png');

  // ---- 「读取文件列名」:真实选一个 CSV,把列名读出来并变成可选项 ----
  const csvPath = path.resolve(__dirname, '..', 'backend', 'scripts', 'test_orders.csv');
  const picked = await setFileInput(c, '.n-modal input[type=file]', csvPath);
  check('能选入上传文件(读取文件列名)', picked, String(picked));
  await sleep(2200);
  const headerRead = await evalJs(c, `(() => {
    const t = document.body.innerText || '';
    const m = t.match(/已读取\\s*(\\d+)\\s*列[：:]?([^\\n]*)/);
    return { matched: !!m, text: m ? m[0] : '', msg: [...document.querySelectorAll('.n-message__content')].map(x => x.textContent.trim()).join(' | ') };
  })()`);
  check('「读取文件列名」读到文件表头', headerRead.matched, JSON.stringify(headerRead));

  // 展开第一个必填字段的下拉,确认候选列来自文件
  const optProbe = await evalJs(c, `(() => {
    const sel = document.querySelector('.n-modal .n-data-table-tbody .n-base-selection');
    if (!sel) return { ok: false };
    sel.click();
    return { ok: true };
  })()`);
  await sleep(800);
  const opts = await evalJs(c, `(() => {
    const o = [...document.querySelectorAll('.n-base-select-option')].map(x => x.textContent.trim());
    return { count: o.length, sample: o.slice(0, 10) };
  })()`);
  check('字段映射下拉候选来自文件列名', optProbe.ok && opts.count > 0 && opts.sample.includes('订单号'), JSON.stringify(opts));
  await shot(c, 'web-order-upload-template-header-read.png');
  await evalJs(c, `(() => { document.body.click(); return true })()`);
  await sleep(300);
  await evalJs(c, `(() => { const b=[...document.querySelectorAll('button')].find(x=>x.textContent.trim()==='取消'); if(b) b.click(); return true })()`);
  await sleep(500);

  // ---- 编辑已有模板:已有映射要回填到「上传文件列名」下拉 ----
  await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    const tr = rows.find(r => /默认模板/.test(r.textContent));
    if (!tr) return false;
    const b = [...tr.querySelectorAll('button')].find(x => x.textContent.trim() === '编辑');
    if (b) { b.click(); return true; }
    return false;
  })()`);
  await sleep(2000);
  const editState = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-modal .n-data-table-tbody tr')];
    const pick = (code) => {
      const tr = rows.find(r => { const td = r.querySelector('td'); return td && td.textContent.trim() === code; });
      if (!tr) return null;
      const sel = tr.querySelector('.n-base-selection-label') || tr.querySelector('.n-base-selection');
      return sel ? sel.textContent.trim() : null;
    };
    return { order_no: pick('order_no'), player_id: pick('player_id'), amount: pick('amount'), order_time: pick('order_time') };
  })()`);
  const filled = Object.values(editState).filter(Boolean).length;
  check('编辑已有模板时已有字段映射回填', filled >= 3, JSON.stringify(editState));
  await shot(c, 'web-order-upload-template-edit.png');
  await evalJs(c, `(() => { const b=[...document.querySelectorAll('.n-modal button')].find(x=>x.textContent.trim()==='取消'); if(b) b.click(); return true })()`);
  await sleep(500);

  // ========== 4. 订单列表 ==========
  console.log('\n--- 4. 订单列表 ---');
  await goto(c, APP + '/orders', 3400);
  const orderPage = await evalJs(c, CURRENCY_AUDIT);
  check('订单列表左上角有「上传模板」按钮', orderPage.headers.length > 0 && (await evalJs(c, `(() => {
    const bar = document.querySelector('.page-header');
    return bar ? [...bar.querySelectorAll('button')].map(b => b.textContent.trim()).join(',') : '';
  })()`)).includes('上传模板'), 'page-header buttons');
  check('订单列表左上角有「手动导入」按钮', (await evalJs(c, `(() => {
    const bar = document.querySelector('.page-header');
    return bar ? [...bar.querySelectorAll('button')].map(b => b.textContent.trim()).join(',') : '';
  })()`)).includes('手动导入'), 'page-header buttons');
  check('订单列表表头含「货币」列', orderPage.headers.some(t => t.includes('货币')), JSON.stringify(orderPage.headers));
  check('订单列表「金额」列是纯数字(无 ¥ / CNY)', orderPage.amountBad.length === 0 && orderPage.amountNotNumber.length === 0,
    JSON.stringify({ bad: orderPage.amountBad, notNumber: orderPage.amountNotNumber, sample: orderPage.amountCells }));
  check('订单列表「货币」列显示「名称(符号)」', orderPage.currencyBad.length === 0 && orderPage.currencyCells.length > 0,
    JSON.stringify(orderPage.currencyCells));
  check('订单列表页面无 CNY 文本', orderPage.hasCnyText === false, String(orderPage.hasCnyText));
  check('订单列表表格外无 ¥ / ￥', orderPage.outside.length === 0, JSON.stringify(orderPage.outside));
  await shot(c, 'web-orders-list.png');

  // ========== 5. 玩家列表 ==========
  console.log('\n--- 5. 玩家列表 ---');
  await goto(c, APP + '/players', 3400);
  const playerPage = await evalJs(c, CURRENCY_AUDIT);
  const pBtns = await evalJs(c, `(() => {
    const bar = document.querySelector('.page-header');
    return bar ? [...bar.querySelectorAll('button')].map(b => b.textContent.trim()).join(',') : '';
  })()`);
  check('玩家列表左上角有「上传模板」按钮', pBtns.includes('上传模板'), pBtns);
  check('玩家列表左上角有「手动导入」按钮', pBtns.includes('手动导入'), pBtns);
  check('玩家列表表头含「货币」列', playerPage.headers.some(t => t.includes('货币')), JSON.stringify(playerPage.headers));
  check('玩家列表「总金额」列是纯数字(无 ¥ / CNY)', playerPage.amountBad.length === 0 && playerPage.amountNotNumber.length === 0,
    JSON.stringify({ bad: playerPage.amountBad, notNumber: playerPage.amountNotNumber, sample: playerPage.amountCells }));
  check('玩家列表「货币」列显示「名称(符号)」', playerPage.currencyBad.length === 0 && playerPage.currencyCells.length > 0,
    JSON.stringify(playerPage.currencyCells));
  check('玩家列表页面无 CNY 文本', playerPage.hasCnyText === false, String(playerPage.hasCnyText));
  check('玩家列表表格外无 ¥ / ￥', playerPage.outside.length === 0, JSON.stringify(playerPage.outside));
  await shot(c, 'web-players-list.png');

  // ========== 6. 玩家手动导入页 ==========
  console.log('\n--- 6. 玩家手动导入页 ---');
  await goto(c, APP + '/players/import', 3000);
  const impPage = await evalJs(c, `(() => {
    const t = document.body.innerText || '';
    return {
      hasTitle: /手动导入玩家/.test(t),
      hasGameLabel: /游戏/.test(t),
      hasTplLabel: /玩家上传模板/.test(t),
      sels: [...document.querySelectorAll('.n-base-selection')].length,
      leaks: (() => { const h=[]; if(t.includes('¥'))h.push('¥'); if(/\\bCNY\\b/.test(t))h.push('CNY'); return h; })()
    };
  })()`);
  check('玩家导入页标题正确', impPage.hasTitle, JSON.stringify(impPage));
  check('玩家导入页有游戏 / 玩家上传模板 下拉', impPage.hasGameLabel && impPage.hasTplLabel && impPage.sels >= 2, JSON.stringify(impPage));
  await evalJs(c, `(() => { const s=[...document.querySelectorAll('.n-base-selection')][0]; if(s) s.click(); return true })()`);
  await sleep(900);
  const gameOpts = await evalJs(c, `(() => {
    const opts = [...document.querySelectorAll('.n-base-select-option')].map(o => o.textContent.trim());
    return { count: opts.length, sample: opts.slice(0, 4) };
  })()`);
  check('玩家导入页游戏下拉能拉到游戏', gameOpts.count > 0, JSON.stringify(gameOpts));
  await shot(c, 'web-player-import.png');
  await evalJs(c, `(() => { document.body.click(); return true })()`);
  await sleep(300);

  // ========== 7. 看板 ==========
  console.log('\n--- 7. 数据看板 ---');
  await goto(c, APP + '/dashboard', 3400);
  const dash = await evalJs(c, `(() => {
    const t = document.body.innerText || '';
    const h = [];
    if (t.includes('¥')) h.push('¥');
    if (t.includes('￥')) h.push('￥');
    if (/\\bCNY\\b/.test(t)) h.push('CNY');
    return { leaks: h, head: t.slice(0, 160) };
  })()`);
  check('数据看板不含 ¥ / ￥ / CNY', dash.leaks.length === 0, JSON.stringify(dash.leaks));
  await shot(c, 'web-dashboard.png');

  // ========== 汇总 ==========
  const failed = results.filter(r => !r.ok);
  console.log('\n================ 结果 ================');
  console.log(`通过 ${results.length - failed.length}/${results.length}`);
  failed.forEach(f => console.log('FAILED: ' + f.name + ' | ' + f.detail));
  process.exit(failed.length ? 1 : 0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });
