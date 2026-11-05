// web 端本轮改动的端到端验证
//
// 用法: node scripts/verify-web-fixes.js [cdpBase]
//   cdpBase  Chrome --remote-debugging-port 起的地址,默认 http://127.0.0.1:9333
//
// 覆盖:
//   1. 配置中心 → 玩家列表字段配置:代码默认名列 + 「对齐默认显示名」+ 保存
//   2. 配置中心 → 维护端玩家列表字段配置 tab 存在
//   3. 玩家列表:是否付费 / 前端GS / 后端GS 三个新查询条件 + 表头跟随配置
//   4. 玩家详情抽屉:年龄字段在位、「首次 lead」那一行已去掉
//   5. 订单手动导入页:游戏下拉能拉到游戏管理里的游戏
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

async function goto(c, url, wait = 2600) {
  await c.send('Page.navigate', { url });
  await sleep(wait);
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

  // ========== 1. 配置中心:玩家列表字段配置 ==========
  console.log('--- 1. 配置中心 / 玩家列表字段配置 ---');
  await goto(c, APP + '/system/config?tab=player-view');

  const tabs = await evalJs(c, `(() => {
    const t = [...document.querySelectorAll('.n-tabs-tab')].map(x => x.textContent.trim());
    return t;
  })()`);
  check('配置中心 tab 含「维护端玩家列表字段配置」', tabs.some(t => t.includes('维护端玩家列表字段配置')), JSON.stringify(tabs));

  const cols = await evalJs(c, `(() => {
    const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
    return ths;
  })()`);
  check('已配置字段表含「代码默认名」列', cols.some(t => t.includes('代码默认名')), JSON.stringify(cols));

  const alignBtn = await evalJs(c, `(() => {
    const b = [...document.querySelectorAll('button')].find(x => x.textContent.trim() === '对齐默认显示名');
    if (!b) return { found: false };
    b.click();
    return { found: true };
  })()`);
  await sleep(600);
  const dirtyTag = await evalJs(c, `(() => {
    const t = [...document.querySelectorAll('.n-tag')].map(x => x.textContent.trim());
    const msg = [...document.querySelectorAll('.n-message__content, .n-message')].map(x => x.textContent.trim());
    return {
      hasDirty: t.some(x => x.includes('有未保存改动')),
      message: msg.join(' | '),
      tags: t.slice(0, 6)
    };
  })()`);
  // 两种都算通过:有改动 → 进入未保存状态;本来就一致 → 提示「已经一致」
  const aligned = /已把\s*\d+\s*个字段/.test(dirtyTag.message);
  const alreadyOk = /已经和代码默认名一致/.test(dirtyTag.message);
  check(
    '「对齐默认显示名」生效(有改动则待保存 / 本来一致则提示一致)',
    (aligned && dirtyTag.hasDirty) || alreadyOk,
    JSON.stringify(dirtyTag)
  );

  const saveBtn = await evalJs(c, `(() => {
    const b = [...document.querySelectorAll('button')].find(x => x.textContent.trim() === '保存');
    if (!b) return { ok: false };
    b.click();
    return { ok: true };
  })()`);
  await sleep(1800);
  const afterSave = await evalJs(c, `(async () => {
    const t = localStorage.getItem('access_token');
    const r = await fetch('/api/v1/list-views?entity_type=player&is_default=true', { headers: { Authorization: 'Bearer ' + t } });
    const j = await r.json();
    const pick = c => { const f = (j.data.fields || []).find(x => x.code === c); return f && f.label; };
    const tags = [...document.querySelectorAll('.n-tag')].map(x => x.textContent.trim());
    return {
      creator: pick('creator_names'), claimer: pick('claimer_names'),
      lead_count: pick('lead_count'), order_count: pick('order_count'),
      stillDirty: tags.some(x => x.includes('有未保存改动'))
    };
  })()`);
  check('保存后 creator_names 显示名 = 前端GS', afterSave.creator === '前端GS', JSON.stringify(afterSave));
  check('保存后 claimer_names 显示名 = 后端GS', afterSave.claimer === '后端GS', JSON.stringify(afterSave));
  check('保存后不再显示「有未保存改动」(dirty 计算修正)', afterSave.stillDirty === false, JSON.stringify(afterSave));
  await shot(c, 'web-config-player-view.png');

  // 维护端 tab
  await goto(c, APP + '/system/config?tab=follow-player-view');
  const followTab = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    return {
      rowCount: rows.length,
      firstRow: rows[0] ? [...rows[0].querySelectorAll('td')].map(td => td.textContent.trim()) : []
    };
  })()`);
  check('维护端玩家列表字段配置可编辑(有已配置字段)', followTab.rowCount > 0, JSON.stringify(followTab));
  await shot(c, 'web-config-follow-player-view.png');

  // ========== 2. 玩家列表 ==========
  console.log('\n--- 2. 玩家列表 ---');
  await goto(c, APP + '/players', 3200);
  const filters = await evalJs(c, `(() => {
    const ph = [...document.querySelectorAll('.n-base-selection-placeholder, .n-base-selection-label')].map(x => x.textContent.trim());
    return ph;
  })()`);
  check('查询条件含「是否付费」', filters.some(f => f.includes('是否付费')), JSON.stringify(filters));
  check('查询条件含「前端GS」', filters.some(f => f.includes('前端GS')), JSON.stringify(filters));
  check('查询条件含「后端GS」', filters.some(f => f.includes('后端GS')), JSON.stringify(filters));
  check('查询条件不再有「是否有订单」', !filters.some(f => f.includes('是否有订单')), JSON.stringify(filters));

  const headers = await evalJs(c, `(() => {
    const ths = [...document.querySelectorAll('.n-data-table-thead th')].map(th => th.textContent.trim());
    return ths;
  })()`);
  check('表头出现「前端GS」(配置已同步)', headers.some(h => h.includes('前端GS')), JSON.stringify(headers));
  check('表头不再出现「拉新员」', !headers.some(h => h.includes('拉新员')), JSON.stringify(headers));
  await shot(c, 'web-players.png');

  // 是否付费筛选
  const paidFilter = await evalJs(c, `(() => {
    const sels = [...document.querySelectorAll('.n-base-selection')];
    const s = sels.find(el => (el.textContent || '').includes('是否付费'));
    if (!s) return { ok: false };
    s.click();
    return { ok: true };
  })()`);
  await sleep(700);
  const optPick = await evalJs(c, `(() => {
    const opts = [...document.querySelectorAll('.n-base-select-option')].map(o => o.textContent.trim());
    const t = opts.find(o => o.includes('已付费'));
    if (!t) return { ok: false, opts };
    const el = [...document.querySelectorAll('.n-base-select-option')].find(o => o.textContent.trim() === t);
    el.click();
    return { ok: true, opts };
  })()`);
  await sleep(2000);
  const afterPaid = await evalJs(c, `(() => {
    const rows = [...document.querySelectorAll('.n-data-table-tbody tr')];
    const bad = rows.filter(tr => tr.textContent.includes('未付')).length;
    return { rows: rows.length, rowsWithUnpaidTag: bad };
  })()`);
  check('「是否付费 = 已付费」筛选生效(行内无未付标记)', optPick.ok && afterPaid.rowsWithUnpaidTag === 0, JSON.stringify(afterPaid));
  await shot(c, 'web-players-filter-paid.png');

  // ========== 3. 玩家详情抽屉 ==========
  console.log('\n--- 3. 玩家详情抽屉 ---');
  await goto(c, APP + '/players', 3200);
  const openRow = await evalJs(c, `(() => {
    const tr = document.querySelector('.n-data-table-tbody tr');
    if (!tr) return { ok: false };
    tr.click();
    return { ok: true };
  })()`);
  await sleep(2200);
  const drawer = await evalJs(c, `(() => {
    const d = document.querySelector('.n-drawer');
    if (!d) return { found: false };
    const text = d.textContent || '';
    return {
      found: true,
      hasAge: /年龄/.test(text),
      hasFirstLead: /首次\\s*lead/.test(text),
      ageLine: (text.match(/年龄[^目]{0,12}/) || [''])[0]
    };
  })()`);
  check('抽屉头部有「年龄」', drawer.found && drawer.hasAge === true, JSON.stringify(drawer));
  check('抽屉里没有「首次 lead」那一行', drawer.found && drawer.hasFirstLead === false, JSON.stringify(drawer));
  await shot(c, 'web-player-drawer.png');

  // ========== 4. 订单手动导入页 ==========
  console.log('\n--- 4. 订单手动导入页 ---');
  await goto(c, APP + '/orders/import', 3000);
  const gameSelect = await evalJs(c, `(() => {
    const sels = [...document.querySelectorAll('.n-base-selection')];
    const s = sels[0];
    if (!s) return { ok: false };
    s.click();
    return { ok: true };
  })()`);
  await sleep(900);
  const gameOpts = await evalJs(c, `(() => {
    const opts = [...document.querySelectorAll('.n-base-select-option')].map(o => o.textContent.trim());
    return { count: opts.length, sample: opts.slice(0, 5) };
  })()`);
  check('导入页游戏下拉能拉到游戏管理里的游戏', gameOpts.count > 0, JSON.stringify(gameOpts));
  await shot(c, 'web-order-import-game-options.png');
  await evalJs(c, `(() => { document.body.click(); return true })()`);
  await sleep(300);
  await shot(c, 'web-order-import.png');

  // ========== 5. 非 admin 访问 web 端被拦 ==========
  console.log('\n--- 5. 非 admin 访问 web 端 ---');
  const steal = await evalJs(c, `(async () => {
    const r = await fetch('/api/v1/auth/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'p14_guoyuan', password: 'test123', client: 'follow' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 120) };
    localStorage.setItem('access_token', j.data.access_token);
    return { ok: true, role: j.data.user.role };
  })()`);
  check('能拿到 follow 端 token(用于模拟旧 token)', steal.ok, JSON.stringify(steal));
  await goto(c, APP + '/dashboard', 2800);
  const after = await evalJs(c, `(() => ({
    url: location.href,
    msg: [...document.querySelectorAll('.n-message__content')].map(x => x.textContent.trim()).join(' | '),
    tokenLeft: !!localStorage.getItem('access_token')
  }))()`);
  check('非 admin 进 web 端被踢回登录页', /\/login/.test(after.url), JSON.stringify(after));
  check('登录页提示没有后台权限', /没有后台权限/.test(after.msg), JSON.stringify(after));
  check('非 admin 的 token 被清掉', after.tokenLeft === false, JSON.stringify(after));
  await shot(c, 'web-non-admin-blocked.png');

  // ========== 汇总 ==========
  const failed = results.filter(r => !r.ok);
  console.log('\n================ 结果 ================');
  console.log(`通过 ${results.length - failed.length}/${results.length}`);
  failed.forEach(f => console.log('FAILED: ' + f.name + ' | ' + f.detail));
  process.exit(failed.length ? 1 : 0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });
