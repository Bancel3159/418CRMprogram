// 带鉴权地取上传文件(桌面端 lead 端「上传截图」预览用)
//
// /uploads 挂在 JWT 中间件下面 —— `<img src>` 不会带 Authorization,
// 直接拿服务端给的 url 去渲染,后台返回 401,预览就是裂图。
// 所以要用 fetch 带 token 取回 blob,再转 objectURL 给 <img> 用。
//
// 顺带:取不到会重试(网络抖动 / 反代 502),单张图失败不影响其它图。
import { API_BASE_URL } from '@/config/api'

// API_BASE_URL 形如 '/api/v1' 或 'https://crm.example.com/api/v1'
// 上传文件在 /uploads 下,不是 /api/v1 下 —— 把后缀去掉当同源前缀
const ORIGIN = API_BASE_URL.replace(/\/api\/v1$/, '').replace(/\/+$/, '')

// 取文件的重试间隔(毫秒)
const RETRY_DELAYS_MS = [300, 800]

/** 拼出上传文件的完整地址 */
export function uploadFileUrl(path: string): string {
  if (!path) return ''
  if (path.startsWith('http')) return path
  if (path.startsWith('/uploads')) return ORIGIN + path
  return `${ORIGIN}/uploads/${path}`
}

/**
 * 带鉴权取上传文件,返回可直接给 <img src> 的 objectURL
 * - 取不到的(401 / 404)返回 null,调用方自己兜底
 * - 返回的 objectURL 由调用方负责 revoke
 */
export async function fetchAuthedBlobUrl(path: string): Promise<string | null> {
  const token = localStorage.getItem('access_token') || ''
  if (!token || !path) return null
  const url = uploadFileUrl(path)

  for (let i = 0; i <= RETRY_DELAYS_MS.length; i++) {
    try {
      const resp = await fetch(url, { headers: { Authorization: 'Bearer ' + token } })
      if (resp.ok) return URL.createObjectURL(await resp.blob())
      // 4xx(401 没 token / 404 文件没了)是确定性的,重试没有意义
      if (resp.status >= 400 && resp.status < 500) return null
    } catch {
      // 网络错误 / 连接中断 —— 继续重试
    }
    if (i < RETRY_DELAYS_MS.length) {
      await new Promise((r) => setTimeout(r, RETRY_DELAYS_MS[i]))
    }
  }
  return null
}

/** 释放 fetchAuthedBlobUrl 产生的 objectURL */
export function revokeBlobUrl(url: string | null | undefined) {
  if (url && url.startsWith('blob:')) URL.revokeObjectURL(url)
}
