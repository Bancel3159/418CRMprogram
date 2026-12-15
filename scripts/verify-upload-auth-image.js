// 上传文件鉴权后仍能正常显示(前端端到端渲染验证)
//
// 用法: node verify-upload-auth-image.js <cdpBase> <outDir>
//
// 背景:后端把 /uploads 从「无鉴权的静态目录」挪进了 JWT 中间件下面
//      (之前任何人按 URL 就能下玩家注册截图,而且目录会被整个列出来)。
//      <img src> 不会带 Authorization 头 → 前端改成 fetch 取 blob 再转 objectURL。
//
// 验证内容:
//   1. 上传一张图 → 建一条带截图的注册 → 详情页里图片真的渲染出来
//      (src 是 blob: 且 naturalWidth > 0,说明带 token 取到了内容)
//   2. 不带 token 请求同一个文件 → 401(后端确实在鉴权)
//   3. 控制台无报错
const fs = require('fs');
const path = require('path');
const os = require('os');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const APP = 'http://127.0.0.1:5273';
const API = 'http://127.0.0.1:8080/api/v1';
const UPLOAD_ROOT = path.join(__dirname, '..', 'backend', 'uploads');

// 1x1 透明 PNG
const PNG_B64 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';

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

  // ---------- 登录 + 准备数据 ----------
  await c.send('Page.navigate', { url: APP + '/login' });
  await sleep(1500);

  const prepared = await evalJs(c, `(async () => {
    const login = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'admin', password: 'admin123', client: 'web' })
    });
    const lj = await login.json();
    if (!lj || lj.code !== 0) return { ok: false, msg: JSON.stringify(lj).slice(0, 200) };
    localStorage.setItem('access_token', lj.data.access_token);
    localStorage.setItem('refresh_token', lj.data.refresh_token);
    const token = lj.data.access_token;
    const h = { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token };

    // 1) 上传一张 1x1 PNG
    const bin = Uint8Array.from(atob('${PNG_B64}'), (ch) => ch.charCodeAt(0));
    const fd = new FormData();
    fd.append('file', new Blob([bin], { type: 'image/png' }), 'probe.png');
    const up = await fetch('/api/v1/upload/single', { method: 'POST', headers: { Authorization: 'Bearer ' + token }, body: fd });
    const uj = await up.json();
    if (!uj || uj.code !== 0) return { ok: false, msg: 'upload: ' + JSON.stringify(uj).slice(0, 200) };
    const filePath = uj.data.path;

    // 2) 建一条带截图的注册
    //    游戏 id 动态取 —— 写死 id=3 在不同库上指的不是同一个游戏(种子顺序会变)
    const gamesResp = await fetch('/api/v1/games?page=1&page_size=1', { headers: h });
    const gj = await gamesResp.json();
    const gameList = (gj.data && gj.data.list) || (gj.data && gj.data.games) || (gj.data || []) || [];
    if (!Array.isArray(gameList) || !gameList.length) {
      return { ok: false, msg: 'no games: ' + JSON.stringify(gj).slice(0, 200) };
    }
    const gameId = gameList[0].id;
    const player = 'UPLIMG-' + Date.now().toString().slice(-8);
    const lr = await fetch('/api/v1/leads', {
      method: 'POST',
      headers: h,
      body: JSON.stringify({
        game_id: gameId, channel: 'verify', player_username: player, player_id: player,
        is_target: 'not_target', screenshots: [filePath]
      })
    });
    const lj2 = await lr.json();
    if (!lj2 || lj2.code !== 0) return { ok: false, msg: 'lead: ' + JSON.stringify(lj2).slice(0, 200), filePath, gameId };
    const leadId = lj2.data.lead.id;

    // 3) 不带 token 请求同一个文件 → 应该 401
    const noAuth = await fetch('/uploads/' + filePath);
    return { ok: true, filePath, leadId, player, noAuthStatus: noAuth.status };
  })()`);
  console.log('\n[1] 准备数据 =', JSON.stringify(prepared));
  if (!prepared || !prepared.ok) process.exit(3);

  // ---------- 打开详情页,看图有没有渲染出来 ----------
  await c.send('Page.navigate', { url: APP + '/leads/' + prepared.leadId });
  await sleep(3200);

  const img = await evalJs(c, `(async () => {
    for (let i = 0; i < 20; i++) {
      const imgs = [...document.querySelectorAll('.n-image img')];
      if (imgs.length) {
        await new Promise(r => setTimeout(r, 600));
        return imgs.map(el => ({ src: (el.getAttribute('src') || '').slice(0, 40), w: el.naturalWidth, h: el.naturalHeight }));
      }
      await new Promise(r => setTimeout(r, 300));
    }
    return null;
  })()`);
  console.log('[2] 详情页图片 =', JSON.stringify(img));
  check(!!img && img.length > 0, '详情页渲染出了截图');
  if (img && img.length) {
    check(img[0].src.startsWith('blob:'), `截图走的是 blob(带 token 取回)(实际 ${img[0].src})`);
    check(img[0].w > 0, `图片真的加载出来了(naturalWidth=${img[0].w})`);
  }
  await shot(c, 'upload-auth-image.png');

  check(prepared.noAuthStatus === 401, `不带 token 请求文件被拒(HTTP ${prepared.noAuthStatus})`);

  // ---------- 清理 ----------
  const cleaned = await evalJs(c, `(async () => {
    const token = localStorage.getItem('access_token');
    const r = await fetch('/api/v1/leads/${prepared.leadId}', {
      method: 'DELETE',
      headers: { Authorization: 'Bearer ' + token }
    });
    return { status: r.status };
  })()`);
  console.log('\n[3] 删除临时注册 =', JSON.stringify(cleaned));
  check(cleaned && cleaned.status === 200, '临时注册已删除');

  // 删掉上传的文件(后端与本机同目录)
  try {
    const p = path.join(UPLOAD_ROOT, prepared.filePath);
    if (fs.existsSync(p)) fs.unlinkSync(p);
    console.log('  已删除临时上传文件', prepared.filePath);
  } catch (e) {
    console.log('  (删文件失败:' + e.message + ')');
  }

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
