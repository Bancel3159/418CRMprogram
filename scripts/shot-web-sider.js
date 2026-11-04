// 用无头 Chrome 给 web 端左侧菜单出「展开 / 折叠」两态截图
// 用法: node shot-web-sider.js <cdpBase> <outDir>
//   cdpBase  Chrome --remote-debugging-port 起的地址,如 http://127.0.0.1:9333
//   outDir   输出目录
const fs = require('fs');
const path = require('path');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const APP = 'http://127.0.0.1:5273';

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

async function shot(c, file, clip) {
  const params = { format: 'png' };
  if (clip) params.clip = clip;
  const r = await c.send('Page.captureScreenshot', params);
  fs.writeFileSync(path.join(outDir, file), Buffer.from(r.data, 'base64'));
  console.log('saved', file);
}

(async () => {
  const list = await (await fetch(base + '/json/list')).json();
  const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) { console.error('no page target'); process.exit(2); }
  console.log('target url =', page.url);

  const c = connect(page.webSocketDebuggerUrl);
  await c.ready;
  await c.send('Page.enable');
  await c.send('Runtime.enable');

  // 1. 登录并把 token 写进 localStorage(页面同源,后端守卫会自动 fetchMe)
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

  // 2. 打开看板并等数据渲染完
  await c.send('Page.navigate', { url: APP + '/dashboard' });
  await sleep(3000);

  const siderInfo = await evalJs(c, `(() => {
    const s = document.querySelector('.n-layout-sider');
    const items = [...document.querySelectorAll('.n-menu-item-content')];
    return {
      siderWidth: s ? Math.round(s.getBoundingClientRect().width) : -1,
      items: items.length,
      svgCount: document.querySelectorAll('.n-menu-item-content svg').length
    };
  })()`);
  console.log('expanded =', JSON.stringify(siderInfo));

  await shot(c, 'web-sider-expanded.png');

  // 3. 点收纳按钮 -> 折叠态
  const clicked = await evalJs(c, `(() => {
    const b = document.querySelector('.n-layout-toggle-button');
    if (!b) return false;
    b.click();
    return true;
  })()`);
  console.log('toggle clicked =', clicked);
  await sleep(900);

  const collapsedInfo = await evalJs(c, `(() => {
    const s = document.querySelector('.n-layout-sider');
    const items = [...document.querySelectorAll('.n-menu-item-content')];
    const icons = items.map(el => {
      const svg = el.querySelector('svg');
      const r = svg ? svg.getBoundingClientRect() : null;
      return {
        text: (el.textContent || '').trim(),
        hasSvg: !!svg,
        w: r ? Math.round(r.width) : 0,
        h: r ? Math.round(r.height) : 0
      };
    });
    return {
      siderWidth: s ? Math.round(s.getBoundingClientRect().width) : -1,
      items: items.length,
      svgCount: document.querySelectorAll('.n-menu-item-content svg').length,
      icons
    };
  })()`);
  console.log('collapsed =', JSON.stringify(collapsedInfo, null, 2));

  await shot(c, 'web-sider-collapsed.png');
  // 侧栏放大裁切(3 倍),看清图标细节
  await shot(c, 'web-sider-collapsed-zoom.png', { x: 0, y: 0, width: 64, height: 340, scale: 3 });

  process.exit(0);
})().catch(e => { console.error('FAIL', e.message); process.exit(1); });
