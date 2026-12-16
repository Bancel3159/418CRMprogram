// desktop-lead 端「上传截图预览」端到端验证
//
// 用法: node verify-lead-upload-preview.js <cdpBase> <outDir> <pngPath> [--app=URL] [--api=BASE]
//   cdpBase  Chrome --remote-debugging-port 起的地址,如 http://127.0.0.1:9333
//   outDir   截图输出目录
//   pngPath  用来上传的本地 PNG(一般是脚本自己造的临时文件)
//   --app    应用地址,默认 http://127.0.0.1:5274(桌面端 dev server)
//            —— 验 release 包时传 http://tauri.localhost
//   --api    后端 API 前缀,默认空 = 相对路径(走 dev server 的 Vite 代理)
//            —— 验 release 包时传 http://127.0.0.1:8080/api/v1(包内前端是绝对地址)
//
// 验证内容:
//   1. 上传成功后,卡片里那张预览图**真的显示出来了**(naturalWidth > 0)
//   2. 预览图走的是 blob(带 token 取回来的),不是裸的 /uploads 地址
//      (naive-ui 的 n-upload 优先用本地文件生成缩略图,不会去撞 401)
//   3. 上传响应里的 url 是**配置驱动的地址**:配了 CRM_SERVER_BASE_URL 就是带域名的
//      完整地址,没配就是 /uploads 相对路径
//   4. 控制台无报错
//
// ⚠️ 桌面端的完整 Tauri E2E 在 ubuntu CI 上跑不了(要 cargo + WebView2),
//    这个脚本在**本机**跑(桌面端 dev server 在 5274)。
const fs = require('fs');
const path = require('path');
const os = require('os');

const base = process.argv[2] || 'http://127.0.0.1:9333';
const outDir = process.argv[3] || path.join(__dirname, '.shots');
const pngPath = process.argv[4];
const flag = (name, dflt) => {
  const hit = process.argv.find((a) => a.startsWith('--' + name + '='));
  return hit ? hit.slice(name.length + 3) : dflt;
};
const APP = flag('app', 'http://127.0.0.1:5274');
const API = flag('api', '').replace(/\/+$/, '');
const UPLOAD_ROOT = path.join(__dirname, '..', 'backend', 'uploads');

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
  if (!pngPath || !fs.existsSync(pngPath)) {
    console.error('需要一个本地 PNG 文件(参数 3)');
    process.exit(2);
  }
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
  await c.send('DOM.enable');

  // ---------- 登录(a_lead:p14_qingtian) ----------
  // ⚠️ release 包里前端是绝对地址(tauri://localhost),相对路径打不到后端 → 用 --api
  await c.send('Page.navigate', { url: APP + '/login' });
  await sleep(1500);
  const login = await evalJs(c, `(async () => {
    const r = await fetch(${JSON.stringify((API ? API : '') + '/auth/login')}, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'p14_qingtian', password: 'test123', client: 'lead' })
    });
    const j = await r.json();
    if (!j || j.code !== 0) return { ok: false, msg: JSON.stringify(j).slice(0, 200) };
    localStorage.setItem('access_token', j.data.access_token);
    localStorage.setItem('refresh_token', j.data.refresh_token);
    return { ok: true };
  })()`);
  console.log('login =', JSON.stringify(login));
  if (!login || !login.ok) process.exit(3);

  // ---------- 打开「新建注册」页 ----------
  await c.send('Page.navigate', { url: APP + '/leads/new' });
  await sleep(2500);
  const ready = await evalJs(c, `!!document.querySelector('.upload-area')`);
  if (!ready) { console.error('没找到上传区(.upload-area)'); process.exit(4); }

  // ---------- 选文件(触发 n-upload 自己的上传) ----------
  // 先在页面里挂 XHR 钩子 —— 上传接口的响应体要拿来断言 url 是配置驱动的地址
  await evalJs(c, `(() => {
    window.__upResp = null;
    const origOpen = XMLHttpRequest.prototype.open;
    const origSend = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.open = function (method, url) {
      this.__url = String(url);
      return origOpen.apply(this, arguments);
    };
    XMLHttpRequest.prototype.send = function () {
      this.addEventListener('load', () => {
        if (String(this.__url).includes('/api/v1/upload')) {
          try { window.__upResp = { url: this.__url, body: this.responseText }; } catch (e) { window.__upResp = { url: this.__url, body: '' }; }
        }
      });
      return origSend.apply(this, arguments);
    };
    return true;
  })()`);

  const doc = await c.send('DOM.getDocument', { depth: -1 });
  const node = await c.send('DOM.querySelector', {
    nodeId: doc.root.nodeId,
    selector: '.upload-area input[type=file]'
  });
  if (!node || !node.nodeId) { console.error('没找到 input[type=file]'); process.exit(5); }
  await c.send('DOM.setFileInputFiles', { files: [pngPath], nodeId: node.nodeId });

  // ---------- 等上传完成 ----------
  // ⚠️ naive-ui 的缩略图取的是 file.url —— 上传完成后 file.url 是服务端的
  //    /uploads 地址,而 /uploads 是鉴权目录,<img src> 不带 token 会 401。
  //    所以要等「状态 = finished 且预览图真的显示出来」。
  let card = null;
  for (let i = 0; i < 40; i++) {
    await sleep(500);
    card = await evalJs(c, `(() => {
      const item = document.querySelector('.n-upload-file, .n-upload-card');
      const img = document.querySelector('.n-upload-file img, .n-upload-card img');
      return {
        hasItem: !!item,
        cls: item ? item.className : '',
        finished: !!(item && item.className.indexOf('success-status') >= 0),
        src: img ? (img.getAttribute('src') || '') : '',
        w: img ? img.naturalWidth : -1,
        h: img ? img.naturalHeight : -1
      };
    })()`);
    if (card && card.finished && card.w > 0) break;
  }
  console.log('\n[1] 上传卡片 =', JSON.stringify(card));
  check(!!card && card.hasItem, '上传后出现了文件卡片');
  check(!!card && card.finished, '上传状态是成功(success-status)');
  check(!!card && card.src && !card.src.startsWith('/uploads'),
    `预览图不是服务端的鉴权地址(实际 ${card && card.src})`);
  check(!!card && card.w > 0, `预览图真的显示出来了(naturalWidth=${card && card.w})`);
  await shot(c, 'lead-upload-preview.png');

  // ---------- 上传响应里的地址 ----------
  let upBody = null;
  const raw = await evalJs(c, `window.__upResp ? window.__upResp.body : null`);
  if (raw) {
    try { upBody = JSON.parse(raw); } catch (e) { console.log('  (JSON.parse 失败:' + e.message + ')'); }
  }
  const file0 = upBody && upBody.data && upBody.data.files ? upBody.data.files[0] : null;
  const upUrl = file0 ? (file0.url || '') : '';
  const upPath = file0 ? (file0.path || '') : '';
  console.log('\n[2] 上传响应 =', JSON.stringify({ url: upUrl, path: upPath }));
  check(!!upUrl, '上传响应里有 url');
  check(!!upPath && !upPath.startsWith('http'), 'path 是相对路径(存库用)');
  // 地址是配置驱动的:配了 CRM_SERVER_BASE_URL 就是带域名的完整地址,没配就是相对路径
  const expectBase = process.env.CRM_SERVER_BASE_URL || '';
  if (expectBase) {
    check(upUrl.startsWith(expectBase + '/uploads/'), `url 带域名(${upUrl})`);
  } else {
    // 没告诉脚本后端配了什么域名 → 只要求它指向刚上传的那个文件
    check(upUrl.includes('/uploads/') && upUrl.endsWith('/' + upPath), `url 指向刚上传的文件(${upUrl})`);
  }

  // ---------- 清理:删掉刚上传的文件 ----------
  if (upPath) {
    try {
      const p = path.join(UPLOAD_ROOT, upPath);
      if (fs.existsSync(p)) { fs.unlinkSync(p); console.log('  已删除临时上传文件', upPath); }
    } catch (e) {
      console.log('  (删文件失败:' + e.message + ')');
    }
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
