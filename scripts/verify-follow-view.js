// 验证 follow 端(follow)「我的玩家」用的是 follow_player 视图
//
// 用法: node scripts/verify-follow-view.js [cdpBase]
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const APP = 'http://127.0.0.1:5275';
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

  await c.send('Page.navigate', { url: APP + '/login' });
  await sleep(2500);

  const login = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/auth/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'p14_guoyuan', password: 'test123', client: 'follow' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 200) };
    localStorage.setItem('access_token', j.data.access_token);
    localStorage.setItem('refresh_token', j.data.refresh_token);
    return { ok: true, role: j.data.user && j.data.user.role };
  })()`);
  console.log('login =', JSON.stringify(login));
  if (!login || !login.ok) process.exit(3);

  await c.send('Page.navigate', { url: APP + '/leads' });
  await sleep(3500);

  const view = await evalJs(c, `(async () => {
    const t = localStorage.getItem('access_token');
    const r = await fetch('/api/v1/list-views?entity_type=follow_player&is_default=true', { headers: { Authorization: 'Bearer ' + t } });
    const j = await r.json();
    return {
      configured: (j.data.fields || []).map(f => f.label),
      headers: [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim())
    };
  })()`);

  check('follow_player 视图可读到(17 列)', view.configured.length === 17, JSON.stringify(view.configured));
  const want = ['是否付费', '最新注册状态', '前端GS', '后端GS', '区服', '渠道', '货币'];
  const missing = want.filter(w => !view.headers.some(h => h.includes(w)));
  check('follow 端表格用 follow_player 视图的列(含 ' + want.join('/') + ')', missing.length === 0, 'missing=' + JSON.stringify(missing) + ' headers=' + JSON.stringify(view.headers));

  // 金额纯数字 + 货币列走注册表
  const audit = await evalJs(c, `(() => {
    const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
    const amount = [], currency = [];
    document.querySelectorAll('.n-data-table-tbody tr').forEach(tr => {
      [...tr.querySelectorAll('td')].forEach((td, i) => {
        const col = ths[i] || ('#' + i), txt = (td.innerText || '').trim();
        if (/金额/.test(col) && txt) amount.push(txt);
        if (/货币/.test(col) && txt) currency.push(txt);
      });
    });
    const t = document.body.innerText || '';
    return {
      amount, currency,
      amountBad: amount.filter(x => /[¥￥]|\\bCNY\\b/.test(x)),
      cnyText: /\\bCNY\\b/.test(t),
      hasCurrencyCol: ths.some(h => h.includes('货币'))
    };
  })()`);
  check('follow 端有「货币」列', audit.hasCurrencyCol, JSON.stringify(audit.currency.slice(0, 5)));
  check('follow 端金额列纯数字(无 ¥ / CNY)', audit.amountBad.length === 0 && audit.amount.length > 0, JSON.stringify(audit.amount.slice(0, 5)));
  check('follow 端页面无 CNY 文本', audit.cnyText === false, String(audit.cnyText));
  await shot(c, 'follow-my-players.png');

  const failed = results.filter(r => !r.ok);
  console.log(`\n通过 ${results.length - failed.length}/${results.length}`);
  process.exit(failed.length ? 1 : 0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });
