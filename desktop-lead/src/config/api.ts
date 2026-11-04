// ============ 后端地址配置 ============
//
// dev(默认):不设置 VITE_API_BASE
//   → HTTP 走相对路径,由 Vite dev server 的 proxy 转发到 localhost:8080
//   → WebSocket 同源(location.host),同样走 proxy
//
// prod(打包):构建时设置 VITE_API_BASE
//   → VITE_API_BASE=https://crm.example.com pnpm build
//   → HTTP 与 WebSocket 都用这个地址
//
// ⚠️ Tauri 打包后前端是本地文件,location.host 变成 tauri.localhost,
//    不再指向后端 —— 生产环境必须设置 VITE_API_BASE,否则请求和 WS 都连不上。

const envBase = (import.meta.env.VITE_API_BASE || '').replace(/\/+$/, '')

// axios baseURL
export const API_BASE_URL = envBase ? `${envBase}/api/v1` : '/api/v1'

// WebSocket 完整地址(path 一般是 '/ws')
export function buildWsUrl(path: string, token: string): string {
  const query = `token=${encodeURIComponent(token)}`
  if (envBase) {
    const u = new URL(envBase)
    const proto = u.protocol === 'https:' ? 'wss:' : 'ws:'
    return `${proto}//${u.host}${path}?${query}`
  }
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${proto}//${location.host}${path}?${query}`
}
