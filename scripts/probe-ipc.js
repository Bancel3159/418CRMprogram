// 直接在 Tauri webview 里调 IPC,看 ACL 到底放不放行
// 用法: node probe-ipc.js <baseUrl> <cmd...>
const base = process.argv[2] || 'http://127.0.0.1:9222';
const cmds = process.argv.slice(3);

async function cdpEval(wsUrl, expr) {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(wsUrl);
    let id = 0;
    const timer = setTimeout(() => { reject(new Error('timeout')); }, 15000);
    ws.onopen = () => {
      const msgId = ++id;
      ws.send(JSON.stringify({
        id: msgId,
        method: 'Runtime.evaluate',
        params: {
          expression: expr,
          awaitPromise: true,
          returnByValue: true,
          userGesture: true
        }
      }));
    };
    ws.onmessage = (ev) => {
      const data = JSON.parse(ev.data);
      if (data.id === id) {
        clearTimeout(timer);
        if (data.result && data.result.exceptionDetails) {
          resolve({ error: data.result.exceptionDetails.exception?.description || JSON.stringify(data.result.exceptionDetails) });
        } else {
          resolve({ value: data.result?.result?.value, raw: data.result?.result });
        }
      }
    };
    ws.onerror = (e) => { clearTimeout(timer); reject(new Error('ws error ' + (e.message || ''))); };
  });
}

const list = await (await fetch(base + '/json/list')).json();
const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
if (!page) {
  console.error('no page target; targets =', JSON.stringify(list.map(t => ({ type: t.type, url: t.url })), null, 2));
  process.exit(2);
}
console.log('target url =', page.url);

for (const raw of cmds) {
  // 支持 "plugin:window|start_resize_dragging::{"label":"main","value":"East"}" 这种带参写法
  const idx = raw.indexOf('::');
  const cmd = idx >= 0 ? raw.slice(0, idx) : raw;
  const args = idx >= 0 ? raw.slice(idx + 2) : null;
  const expr = `(async () => {
    try {
      await window.__TAURI_INTERNALS__.invoke(${JSON.stringify(cmd)}${args ? ', ' + args : ''});
      return { ok: true };
    } catch (e) {
      return { ok: false, err: String(e) };
    }
  })()`;
  const r = await cdpEval(page.webSocketDebuggerUrl, expr);
  console.log(cmd, '=>', JSON.stringify(r.value ?? r.error));
}
process.exit(0);
