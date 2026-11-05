// 验证「配置中心改字段显示名 → 玩家列表同步」这条链路
//
// 用法: node scripts/verify-list-view-sync.js [cdpBase]
//   cdpBase  Chrome --remote-debugging-port 起的地址,默认 http://127.0.0.1:9333
//
// 流程:
//   1. 同源 fetch 登录,把 token 写进 localStorage
//   2. 打开「配置中心 → 玩家列表字段配置」
//   3. 在「已配置字段」里找到 code=creator_names 那一行,点编辑 → 改显示名 → 确定
//   4. 点「保存」,回读接口确认落库
//   5. 打开「玩家列表」,读表头,看列名是否跟着变
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const APP = 'http://127.0.0.1:5273';
const OUT = path.join(__dirname, '.shots');
const NEW_LABEL = '拉新员(联调)';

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
  fs.writeFileSync(path.join(OUT, file), Buffer.from(r.data, 'base64'));
  console.log('saved', file);
}

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) { console.error('no page target'); process.exit(2); }

  const c = connect(page.webSocketDebuggerUrl);
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');

  // 0. 先打开应用(同源才能用相对路径 fetch)
  await c.send('Page.navigate', { url: APP + '/login' });
  await sleep(2500);

  // 1. 登录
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
    return { ok: true, role: j.data.user && j.data.user.role };
  })()`);
  console.log('login =', JSON.stringify(login));
  if (!login || !login.ok) process.exit(3);

  // 2. 配置中心 → 玩家列表字段配置
  await c.send('Page.navigate', { url: APP + '/system/config?tab=player-view' });
  await sleep(3000);

  const before = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    const hit = rows.find(tr => tr.textContent.includes('creator_names'));
    if (!hit) return { found: false, rowCount: rows.length };
    const cells = [...hit.querySelectorAll('td')].map(td => td.textContent.trim());
    return { found: true, cells };
  })()`);
  console.log('before =', JSON.stringify(before));

  // 3. 点这一行的「编辑」按钮 → 改显示名 → 确定
  const edited = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    const hit = rows.find(tr => tr.textContent.includes('creator_names'));
    if (!hit) return { ok: false, reason: 'row not found' };
    const btns = [...hit.querySelectorAll('button')];
    // 按钮全是图标(去 emoji 后无文字):[上移, 下移, 编辑, 移除]
    const editBtn = btns[2];
    if (!editBtn) return { ok: false, reason: 'edit button not found', buttons: btns.length };
    editBtn.click();
    return { ok: true, buttons: btns.length };
  })()`);
  console.log('click edit =', JSON.stringify(edited));
  await sleep(800);

  const filled = await evalJs(c, `(() => {
    const modal = document.querySelector('.n-modal');
    if (!modal) return { ok: false, reason: 'modal not found' };
    const input = modal.querySelector('input[type="text"], input:not([type])');
    if (!input) return { ok: false, reason: 'input not found' };
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
    setter.call(input, ${JSON.stringify(NEW_LABEL)});
    input.dispatchEvent(new Event('input', { bubbles: true }));
    return { ok: true, value: input.value };
  })()`);
  console.log('fill label =', JSON.stringify(filled));
  await sleep(400);

  const confirmed = await evalJs(c, `(() => {
    const modal = document.querySelector('.n-modal');
    const btns = [...modal.querySelectorAll('button')];
    const ok = btns.find(b => b.textContent.trim() === '确定');
    if (!ok) return { ok: false, buttons: btns.map(b => b.textContent.trim()) };
    ok.click();
    return { ok: true };
  })()`);
  console.log('confirm =', JSON.stringify(confirmed));
  await sleep(800);

  // 4. 点「保存」
  const saved = await evalJs(c, `(() => {
    const btns = [...document.querySelectorAll('button')];
    const saveBtn = btns.find(b => b.textContent.trim() === '保存');
    if (!saveBtn) return { ok: false };
    saveBtn.click();
    return { ok: true, disabled: saveBtn.disabled };
  })()`);
  console.log('save =', JSON.stringify(saved));
  await sleep(1500);
  await shot(c, 'listview-config-after-edit.png');

  // 回读接口
  const api = await evalJs(c, `(async () => {
    const t = localStorage.getItem('access_token');
    const r = await fetch('/api/v1/list-views?entity_type=player&is_default=true', { headers: { Authorization: 'Bearer ' + t } });
    const j = await r.json();
    const f = (j.data.fields || []).find(x => x.code === 'creator_names');
    return { label: f && f.label, updated: j.data.updated_at };
  })()`);
  console.log('api after save =', JSON.stringify(api));

  // 5. 玩家列表表头
  await c.send('Page.navigate', { url: APP + '/players' });
  await sleep(3000);
  const headers = await evalJs(c, `(() => {
    const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
    return ths;
  })()`);
  console.log('player table headers =', JSON.stringify(headers));
  await shot(c, 'players-after-edit.png');

  process.exit(0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });
