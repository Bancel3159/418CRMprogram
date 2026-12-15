// 带鉴权地加载上传文件(截图 / 模板示例)
//
// 后端把 /uploads 从「无鉴权的静态目录」挪进了 JWT 中间件下面
// (之前任何人按 URL 就能下玩家注册截图,而且目录会被整个列出来)。
//
// <img src="..."> 这种标签请求**不会带 Authorization 头**,所以拿不到图,
// 要用 fetch 带 token 取回 blob,再转成 objectURL 给 <img> 用。
//
// 用法:
//   const urls = ref<string[]>([])
//   onMounted(async () => { urls.value = await loadAuthedFiles(lead.screenshots) })
//   // 组件卸载时 revokeObjectURL,别泄漏

const API_BASE = (import.meta.env.VITE_API_BASE || '').replace(/\/+$/, '')

/** 拼出上传文件的完整地址 */
export function uploadFileUrl(path: string): string {
  if (!path) return ''
  if (path.startsWith('http')) return path
  if (path.startsWith('/uploads')) return API_BASE + path
  return `${API_BASE}/uploads/${path}`
}

/**
 * 带鉴权地取一批文件,返回可直接给 <img src> 的 objectURL 列表
 * - 取不到的(401 / 404)跳过,不打断整页渲染
 * - 网络抖动 / 反代 502 会自动重试(最多 3 次)
 * - 返回的 objectURL 由调用方负责 revoke
 */
export async function loadAuthedFiles(paths: string[] | undefined | null): Promise<string[]> {
  const token = localStorage.getItem('access_token') || ''
  if (!token || !paths || paths.length === 0) return []

  const out: string[] = []
  for (const p of paths) {
    const url = uploadFileUrl(p)
    if (!url) continue
    try {
      const resp = await fetchAuthed(url, token)
      if (!resp || !resp.ok) continue
      const blob = await resp.blob()
      out.push(URL.createObjectURL(blob))
    } catch {
      // 单张图失败不影响其它图
    }
  }
  return out
}

// 取文件的重试间隔(毫秒)
const RETRY_DELAYS_MS = [300, 800]

/**
 * 带 token 取文件,失败自动重试
 * - 4xx(401 没 token / 404 文件没了)是确定性的,重试没有意义,直接返回
 * - 网络错误 / 5xx 才是临时性的,退避后重试
 */
export async function fetchAuthed(url: string, token: string): Promise<Response | null> {
  for (let i = 0; i <= RETRY_DELAYS_MS.length; i++) {
    try {
      const resp = await fetch(url, { headers: { Authorization: 'Bearer ' + token } })
      if (resp.ok) return resp
      if (resp.status >= 400 && resp.status < 500) return resp
    } catch {
      // 网络错误 / 连接中断 —— 继续重试
    }
    if (i < RETRY_DELAYS_MS.length) {
      await new Promise((r) => setTimeout(r, RETRY_DELAYS_MS[i]))
    }
  }
  return null
}

/** 释放 loadAuthedFiles 产生的 objectURL */
export function revokeAuthedFiles(urls: string[] | undefined | null) {
  if (!urls) return
  for (const u of urls) {
    if (u && u.startsWith('blob:')) URL.revokeObjectURL(u)
  }
}
