// 在 Tauri webview 里量 DOM 几何(验证 header 固定 / 滚动容器位置)
// 用法: node probe-dom.js <cdpBase> '<expression>'
const base = process.argv[2] || 'http://127.0.0.1:9222';
const expr = process.argv[3];

async function cdpEval(wsUrl, expression) {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(wsUrl);
    let id = 0;
    const timer = setTimeout(() => { reject(new Error('timeout')); }, 15000);
    ws.onopen = () => {
      const msgId = ++id;
      ws.send(JSON.stringify({
        id: msgId,
        method: 'Runtime.evaluate',
        params: { expression, awaitPromise: true, returnByValue: true, userGesture: true }
      }));
    };
    ws.onmessage = (ev) => {
      const data = JSON.parse(ev.data);
      if (data.id === id) {
        clearTimeout(timer);
        if (data.result && data.result.exceptionDetails) {
          resolve({ error: data.result.exceptionDetails.exception?.description || 'exception' });
        } else {
          resolve({ value: data.result?.result?.value });
        }
      }
    };
    ws.onerror = () => { clearTimeout(timer); reject(new Error('ws error')); };
  });
}

const list = await (await fetch(base + '/json/list')).json();
const page = list.find(t => t.type === 'page' && t.webSocketDebuggerUrl);
if (!page) { console.error('no page target'); process.exit(2); }
console.log('target url =', page.url);
const r = await cdpEval(page.webSocketDebuggerUrl, expr);
console.log(typeof r.value === 'string' ? r.value : JSON.stringify(r.value ?? r.error, null, 2));
process.exit(0);
