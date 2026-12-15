import { createApp } from 'vue'
import { createPinia } from 'pinia'
import router from './router'
import App from './App.vue'
import { setAuthRedirect } from './utils/authRedirect'
import { useUserStore } from './stores/user'

import naive from 'naive-ui'
import 'vfonts/Inter.css'

import './styles/global.css'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
app.use(router)
app.use(naive)

// 401 之后回登录页:交给 Vue Router(打包版不能用 location.href,会白屏)
setAuthRedirect((path) => {
  useUserStore(pinia).logout()
  router.replace(path)
})

app.mount('#app')