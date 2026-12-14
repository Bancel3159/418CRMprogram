// P17 字段中心：桌面端回归验证（lead / follow）
//
// 用法: node verify-desktop-field-center.js <cdpBase> <outDir>
//   follow 端 http://127.0.0.1:5275  —— 我的玩家列表(走 follow_player 视图)
//   lead   端 http://127.0.0.1:5274  —— 新注册表单(走 /lead-extension-fields)
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
fs.mkdirSync(outDir, { recursive: true });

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
  fs.writeFileSync(path.join(outDir, file), Buffer.from(r.data, 'base64'));
  console.log('  saved', file);
}

async function login(c, app, client) {
  await c.send('Page.navigate', { url: app + '/login' });
  await sleep(1500);
  return evalJs(c, `(async () => {
    const r = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'admin', password: 'admin123', client: '${client}' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 200) };
    localStorage.setItem('access_token', j.data.access_token);
    localStorage.setItem('refresh_token', j.data.refresh_token);
    return { ok: true, role: j.data.user && j.data.user.role };
  })()`);
}

const TABLE_PROBE = `(() => {
  const ths = [...document.querySelectorAll('.n-data-table thead th')].map(t => (t.innerText || '').trim());
  const rows = document.querySelectorAll('.n-data-table tbody tr');
  const first = rows[0] ? (rows[0].innerText || '').replace(/\\s+/g, ' ').trim().slice(0, 150) : '';
  return { headers: ths, rowCount: rows.length, firstRow: first };
})()`;

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) { console.error('no page target'); process.exit(2); }
  const c = connect(page.webSocketDebuggerUrl);
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');

  // ---------- follow 端 ----------
  console.log('\n=== follow 端 (5275) ===');
  let lg = await login(c, 'http://127.0.0.1:5275', 'follow');
  console.log('login =', JSON.stringify(lg));
  if (!lg.ok) process.exit(3);

  await c.send('Page.navigate', { url: 'http://127.0.0.1:5275/leads' });
  await sleep(3000);
  let info = await evalJs(c, TABLE_PROBE);
  console.log('  [我的玩家] 列头: ' + (info.headers || []).join(' | '));
  console.log('  [我的玩家] 行数: ' + info.rowCount);
  if (info.firstRow) console.log('  [我的玩家] 首行: ' + info.firstRow);
  await shot(c, 'fc-follow-leads.png');

  await c.send('Page.navigate', { url: 'http://127.0.0.1:5275/pool' });
  await sleep(2500);
  info = await evalJs(c, TABLE_PROBE);
  console.log('  [对接池] 列头: ' + (info.headers || []).join(' | '));
  console.log('  [对接池] 行数: ' + info.rowCount);
  await shot(c, 'fc-follow-pool.png');

  // ---------- lead 端 ----------
  console.log('\n=== lead 端 (5274) ===');
  lg = await login(c, 'http://127.0.0.1:5274', 'lead');
  console.log('login =', JSON.stringify(lg));
  if (!lg.ok) process.exit(4);

  await c.send('Page.navigate', { url: 'http://127.0.0.1:5274/leads/new' });
  await sleep(3000);
  const form = await evalJs(c, `(() => {
    const labels = [...document.querySelectorAll('.n-form-item-label')].map(l => (l.innerText || '').trim()).filter(Boolean);
    const cards = [...document.querySelectorAll('.card-title')].map(c => (c.innerText || '').trim());
    return { labels, cards, extCard: labels.filter(l => l.includes('公会') || l.includes('扩展')) };
  })()`);
  console.log('  [新注册] 卡片: ' + (form.cards || []).join(' | '));
  console.log('  [新注册] 表单项: ' + (form.labels || []).join(' | '));
  await shot(c, 'fc-lead-new.png');

  console.log('\nDONE');
  process.exit(0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });
