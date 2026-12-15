// 401 之后回登录页
//
// ⚠️ 打包版(Tauri)不能用 window.location.href = '/login':
// 打包后页面的 origin 是 tauri://localhost(Windows 是 http://tauri.localhost),
// 这么跳等于离开应用去访问一个不存在的地址 → **白屏**。
// 所以交给 Vue Router 在应用内跳转。
//
// 用法:
//   main.ts:  setAuthRedirect((path) => router.replace(path))
//   api 拦截器: goLogin()

type Redirect = (path: string) => void

let redirect: Redirect | null = null

/** 注册跳转函数(main.ts 里 app.use(router) 之后调用) */
export function setAuthRedirect(fn: Redirect) {
  redirect = fn
}

/** 回登录页 */
export function goLogin() {
  if (redirect) {
    redirect('/login')
    return
  }
  // 还没注册 router(极早期)才退回整页跳转
  window.location.href = '/login'
}
