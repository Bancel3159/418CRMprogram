// static-server.js —— 验证用的「无 history fallback」静态服务器 + 同源 API 代理
//
// 用途:复现 Tauri 打包版的资源加载语义。
//   打包版里前端资源走 Tauri 内置协议(tauri://localhost),
//   请求 /login 这种不存在的路径会 404 → 页面白屏;
//   所以「location.href = '/login'」在打包版是致命的。
//
//   Vite dev server 有 history fallback(任何路径都返回 index.html),
//   用它验证看不出问题 —— 所以这里起一个**故意没有 fallback** 的静态服务器:
//     GET /            → 200 dist/index.html
//     GET /login       → 404(和打包版一样)
//
//   /api/v1 与 /ws 转发到后端 → 前端用相对路径访问,和打包版一样同源,
//   不用改 CORS 白名单。
//
// 用法: node static-server.js <rootDir> <port> [backend]
const http = require('http');
const fs = require('fs');
const path = require('path');

const root = path.resolve(process.argv[2] || '.');
const port = parseInt(process.argv[3] || '5276', 10);
const backend = process.argv[4] || 'http://127.0.0.1:8080';
const backendUrl = new URL(backend);

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.gif': 'image/gif',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.ttf': 'font/ttf',
  '.map': 'application/json; charset=utf-8'
};

function proxyToBackend(req, res) {
  const headers = Object.assign({}, req.headers);
  headers.host = backendUrl.host;
  const proxyReq = http.request({
    hostname: backendUrl.hostname,
    port: backendUrl.port || 80,
    path: req.url,
    method: req.method,
    headers
  }, (proxyRes) => {
    res.writeHead(proxyRes.statusCode, proxyRes.headers);
    proxyRes.pipe(res);
  });
  proxyReq.on('error', (e) => {
    res.writeHead(502, { 'Content-Type': 'text/plain; charset=utf-8' }).end('proxy error: ' + e.message);
  });
  req.pipe(proxyReq);
}

const server = http.createServer((req, res) => {
  const urlPath = decodeURIComponent((req.url || '/').split('?')[0]);

  // API 转发到后端(保持同源)
  if (urlPath.startsWith('/api/')) {
    proxyToBackend(req, res);
    return;
  }

  let filePath = path.join(root, urlPath);
  if (!filePath.startsWith(root)) {
    res.writeHead(403).end('forbidden');
    return;
  }
  if (fs.existsSync(filePath) && fs.statSync(filePath).isDirectory()) {
    filePath = path.join(filePath, 'index.html');
  }
  if (!fs.existsSync(filePath)) {
    // ⚠️ 故意不回退到 index.html —— 这才是打包版的语义
    res.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' }).end('404 Not Found');
    return;
  }
  const ext = path.extname(filePath).toLowerCase();
  res.writeHead(200, { 'Content-Type': MIME[ext] || 'application/octet-stream' });
  fs.createReadStream(filePath).pipe(res);
});

// WebSocket 转发(应用启动会连 /ws)
server.on('upgrade', (req, socket, head) => {
  const proxyReq = http.request({
    hostname: backendUrl.hostname,
    port: backendUrl.port || 80,
    path: req.url,
    method: req.method,
    headers: Object.assign({}, req.headers, { host: backendUrl.host })
  });
  proxyReq.on('upgrade', (proxyRes, proxySocket, proxyHead) => {
    const lines = Object.entries(proxyRes.headers).map(([k, v]) => `${k}: ${v}`);
    socket.write('HTTP/1.1 101 Switching Protocols\r\n' + lines.join('\r\n') + '\r\n\r\n');
    if (proxyHead && proxyHead.length) socket.write(proxyHead);
    proxySocket.pipe(socket).pipe(proxySocket);
  });
  proxyReq.on('error', () => socket.destroy());
  if (head && head.length) proxyReq.write(head);
  proxyReq.end();
});

server.listen(port, '127.0.0.1', () => {
  console.log(`static server on http://127.0.0.1:${port} serving ${root} (no history fallback, api -> ${backend})`);
});
