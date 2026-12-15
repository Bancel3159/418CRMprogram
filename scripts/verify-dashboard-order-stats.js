// 看板「订单数据」卡片端到端渲染验证
//
// 用法: node verify-dashboard-order-stats.js <cdpBase> <outDir>
//   cdpBase  Chrome --remote-debugging-port 起的地址,如 http://127.0.0.1:9333
//   outDir   截图输出目录
//
// 验证内容:
//   1. 看板切「近 N 天」时,页面真的按 start / end 去请求 /orders/stats
//   2. 卡片上渲染的 6 个数字(总流水 / 订单数 / 付费玩家 / ARPU / 前端业绩 / 后端业绩)
//      与该次请求的接口返回完全一致(不是全量、也不是恒 0)
//   3. 不同周期之间数字会变(近 7 天 vs 近 90 天)
//   4. start / end 用的是本地日期(不是 toISOString 的 UTC 日期)
//   5. 控制台无报错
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

// 读「订单数据」卡片上的 6 个 mini-stat + 本页最近一次 /orders/stats 请求的 URL
const READ_CARD = `(() => {
  const cards = [...document.querySelectorAll('.mini-stat')].map(el => ({
    label: ((el.querySelector('.mini-label') || {}).innerText || '').trim(),
    value: ((el.querySelector('.mini-value') || {}).innerText || '').trim(),
    sub: ((el.querySelector('.mini-sub') || {}).innerText || '').trim()
  }));
  const urls = performance.getEntriesByType('resource')
    .map(e => e.name)
    .filter(u => u.includes('/api/v1/orders/stats'));
  return { cards, lastUrl: urls.length ? urls[urls.length - 1] : null, urls };
})()`;

function pick(card, label) {
  const hit = card.cards.find(c => c.label === label);
  return hit ? hit.value : null;
}

function num(text) {
  if (text === null || text === undefined) return null;
  const t = String(text).replace(/[^0-9.]/g, '');
  return t === '' ? null : Number(t);
}

// 「切周期」这一轮算不算渲染完了:
//   1) 发出了新的 /orders/stats 请求(URL 与上一次不同)
//   2) 卡片上的「总流水」已经等于该请求的接口返回值
// 只等 1) 不够 —— 请求发出到响应回来还有一截,那时读到的还是上一轮的数字。
function statsSettled(prevUrl) {
  return `(async () => {
    const urls = performance.getEntriesByType('resource').map(e => e.name).filter(u => u.includes('/api/v1/orders/stats'));
    const lastUrl = urls.length ? urls[urls.length - 1] : null;
    if (!lastUrl || lastUrl === ${JSON.stringify(prevUrl)}) return false;
    const cards = [...document.querySelectorAll('.mini-stat')].map(el => ({
      label: ((el.querySelector('.mini-label') || {}).innerText || '').trim(),
      value: ((el.querySelector('.mini-value') || {}).innerText || '').trim()
    }));
    const rev = cards.find(x => x.label === '总流水');
    if (!rev) return false;
    const h = { Authorization: 'Bearer ' + localStorage.getItem('access_token') };
    const j = await (await fetch(lastUrl, { headers: h })).json();
    if (!j || j.code !== 0 || !j.data || !j.data.overview) return false;
    const p = String(rev.value).replace(/[^0-9.]/g, '');
    return p !== '' && Number(p) === Number(j.data.overview.total_revenue.toFixed(2));
  })()`;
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

  // ---------- 全量(不带日期)作为对照 ----------
  const allStats = await evalJs(c, `(async () => {
    const h = { Authorization: 'Bearer ' + localStorage.getItem('access_token') };
    const j = await (await fetch('/api/v1/orders/stats', { headers: h })).json();
    return j.data.overview;
  })()`);
  console.log('\n[0] 不带日期的全量 =', JSON.stringify(allStats));
  check(allStats.total_orders > 0, `全量订单数 > 0(${allStats.total_orders})`);
  check(allStats.total_revenue > 0, `全量流水 > 0(${allStats.total_revenue})`);

  // ---------- 1. 默认周期(近 30 天) ----------
  await c.send('Page.navigate', { url: APP + '/dashboard' });
  await waitFor(c, `(() => {
    const cards = document.querySelectorAll('.mini-stat').length;
    const stats = performance.getEntriesByType('resource').filter(e => e.name.includes('/api/v1/orders/stats')).length;
    return cards > 0 && stats > 0;
  })()`, '看板订单卡片渲染出来', 25000);
  let card = await evalJs(c, READ_CARD);
  console.log('\n[1] 近 30 天卡片 =', JSON.stringify(card.cards));
  check(!!card.lastUrl, '页面请求了 /orders/stats');
  check(!!card.lastUrl && card.lastUrl.includes('start=') && card.lastUrl.includes('end='), '请求带 start / end 参数');

  // start / end 必须是本地日期(不是 toISOString 的 UTC 日期)
  const localDates = await evalJs(c, `(() => {
    const fmt = (d) => d.getFullYear() + '-' + String(d.getMonth()+1).padStart(2,'0') + '-' + String(d.getDate()).padStart(2,'0');
    const end = new Date();
    const start = new Date(end.getTime() - 30 * 24 * 3600 * 1000);
    return { localStart: fmt(start), localEnd: fmt(end), utcStart: start.toISOString().slice(0,10), utcEnd: end.toISOString().slice(0,10) };
  })()`);
  const url30 = new URL(card.lastUrl);
  console.log('    本地日期 =', JSON.stringify(localDates), ' 请求参数 =', JSON.stringify({ start: url30.searchParams.get('start'), end: url30.searchParams.get('end') }));
  check(url30.searchParams.get('start') === localDates.localStart, `start 是本地日期(${localDates.localStart})`);
  check(url30.searchParams.get('end') === localDates.localEnd, `end 是本地日期(${localDates.localEnd})`);

  const api30 = await evalJs(c, `(async () => {
    const h = { Authorization: 'Bearer ' + localStorage.getItem('access_token') };
    const j = await (await fetch(${JSON.stringify(card.lastUrl)}, { headers: h })).json();
    return j.data.overview;
  })()`);
  check(num(pick(card, '总流水')) === Number(api30.total_revenue.toFixed(2)), `总流水 = 接口的 total_revenue(${pick(card, '总流水')} / ${api30.total_revenue})`);
  check(num(pick(card, '订单数')) === api30.total_orders, `订单数 = 接口的 total_orders(${pick(card, '订单数')} / ${api30.total_orders})`);
  check(num(pick(card, '付费玩家')) === api30.paid_players, `付费玩家 = 接口的 paid_players(${pick(card, '付费玩家')} / ${api30.paid_players})`);
  check(num(pick(card, '前端业绩')) === Number(api30.a_team_revenue.toFixed(2)), `前端业绩 = 接口的 a_team_revenue(${pick(card, '前端业绩')} / ${api30.a_team_revenue})`);
  check(num(pick(card, '后端业绩')) === Number(api30.b_team_revenue.toFixed(2)), `后端业绩 = 接口的 b_team_revenue(${pick(card, '后端业绩')} / ${api30.b_team_revenue})`);
  await shot(c, 'dash-orders-30d.png');

  // ---------- 2. 切「近 90 天」 ----------
  const clicked90 = await evalJs(c, `(() => {
    const hit = [...document.querySelectorAll('.n-radio-button')].find(b => (b.innerText || '').trim() === '近 90 天');
    if (!hit) return { ok: false, buttons: [...document.querySelectorAll('.n-radio-button')].map(b => (b.innerText||'').trim()) };
    hit.querySelector('.n-radio-button__label')?.click();
    hit.click();
    return { ok: true };
  })()`);
  console.log('\n[2] 点近 90 天 =', JSON.stringify(clicked90));
  await waitFor(c, statsSettled(card.lastUrl), '切近 90 天后重新请求并刷新卡片', 25000);
  const card90 = await evalJs(c, READ_CARD);
  console.log('[2] 近 90 天卡片 =', JSON.stringify(card90.cards));
  check(!!card90.lastUrl && card90.lastUrl !== card.lastUrl, '切周期后重新请求了 /orders/stats');
  const api90 = await evalJs(c, `(async () => {
    const h = { Authorization: 'Bearer ' + localStorage.getItem('access_token') };
    const j = await (await fetch(${JSON.stringify(card90.lastUrl)}, { headers: h })).json();
    return j.data.overview;
  })()`);
  check(num(pick(card90, '总流水')) === Number(api90.total_revenue.toFixed(2)), `近 90 天总流水 = 接口值(${pick(card90, '总流水')} / ${api90.total_revenue})`);
  // ⚠️ 不能断言「近 90 天 = 全量」:CI 上是空库,种子数据的日期全是**相对当天**生成的;
  //    本机是历史累积数据 ——「全量订单都落在最近 90 天内」这个前提两边都不成立
  //    (本机的 2026-09-26 那批订单,过几天就会掉出 90 天窗口)。
  //    改成:近 90 天是全量的子集(加日期条件只会让结果变少),而且确实筛出了东西。
  check(api90.total_orders <= allStats.total_orders, `近 90 天订单数 ≤ 全量(${api90.total_orders} / ${allStats.total_orders})`);
  check(api90.total_orders > 0, `近 90 天有订单(${api90.total_orders})`);
  check(Number(api90.total_revenue.toFixed(2)) <= Number(allStats.total_revenue.toFixed(2)), '近 90 天流水 ≤ 全量流水');
  await shot(c, 'dash-orders-90d.png');

  // ---------- 3. 切「近 7 天」 ----------
  const clicked7 = await evalJs(c, `(() => {
    const hit = [...document.querySelectorAll('.n-radio-button')].find(b => (b.innerText || '').trim() === '近 7 天');
    if (!hit) return { ok: false };
    hit.querySelector('.n-radio-button__label')?.click();
    hit.click();
    return { ok: true };
  })()`);
  console.log('\n[3] 点近 7 天 =', JSON.stringify(clicked7));
  await waitFor(c, statsSettled(card90.lastUrl), '切近 7 天后重新请求并刷新卡片', 25000);
  const card7 = await evalJs(c, READ_CARD);
  console.log('[3] 近 7 天卡片 =', JSON.stringify(card7.cards));
  const api7 = await evalJs(c, `(async () => {
    const h = { Authorization: 'Bearer ' + localStorage.getItem('access_token') };
    const j = await (await fetch(${JSON.stringify(card7.lastUrl)}, { headers: h })).json();
    return j.data.overview;
  })()`);
  check(num(pick(card7, '总流水')) === Number(api7.total_revenue.toFixed(2)), `近 7 天总流水 = 接口值(${pick(card7, '总流水')} / ${api7.total_revenue})`);
  check(num(pick(card7, '订单数')) === api7.total_orders, `近 7 天订单数 = 接口值(${pick(card7, '订单数')} / ${api7.total_orders})`);
  check(api7.total_orders <= api90.total_orders, `近 7 天订单数 ≤ 近 90 天(${api7.total_orders} <= ${api90.total_orders})`);
  check(api7.total_orders !== api90.total_orders, '不同周期的数字确实变了(周期选择器生效)');
  await shot(c, 'dash-orders-7d.png');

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
