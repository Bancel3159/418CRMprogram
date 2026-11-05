<template>
  <n-layout has-sider style="height: 100vh">
    <!-- 侧栏菜单 -->
    <n-layout-sider
      bordered
      v-model:collapsed="siderCollapsed"
      :collapsed-width="64"
      :width="200"
      show-trigger
      collapse-mode="width"
      :native-scrollbar="false"
    >
      <!-- 左侧品牌:徽标图标 + 名称。收纳成 64px 时只留图标,不会出现文字折行 -->
      <div class="logo" :class="{ 'logo--collapsed': siderCollapsed }">
        <div class="logo-mark">海外</div>
        <span v-if="!siderCollapsed" class="logo-text">418后端玩家跟进</span>
      </div>
      <n-menu
        :value="currentMenuKey"
        :options="menuOptions"
        :collapsed-width="64"
        :collapsed-icon-size="20"
        @update:value="handleMenuSelect"
      />
    </n-layout-sider>

    <!-- 右列:header 固定不滚动,内容区自己滚动
         (滚动条起点在 header 下沿,而不是贴着窗口右边缘整根竖条) -->
    <div class="main-col">
      <!-- 顶部 header(decorations:false 时兼作窗口拖拽区)
           deep 模式:标题文字等非交互子元素按下也能拖动窗口,
           按钮/开关等可交互元素由 Tauri 自身的 clickable 判定自动排除 -->
      <n-layout-header bordered class="header" data-tauri-drag-region="deep">
        <n-space align="center" class="header-actions" :wrap="false">
          <!-- 接单开关(P11) -->
          <n-tooltip placement="bottom">
            <template #trigger>
              <n-space align="center" size="small" :wrap-item="false">
                <span style="font-size: 13px; color: #4b5563">
                  {{ userStore.acceptOrders ? '开始接注册' : '暂停接注册' }}
                </span>
                <n-switch
                  :value="userStore.acceptOrders"
                  :loading="switchLoading"
                  size="small"
                  @update:value="onToggleAccept"
                />
              </n-space>
            </template>
            关闭后,注册对接池新注册不再推送到此设备(本端继续可访问)
          </n-tooltip>

          <n-divider vertical />

          <span class="ws-status">
            <span :class="['ws-indicator', wsStore.connected ? 'connected' : 'disconnected']" />
            {{ wsStore.connected ? '已连接' : '未连接' }}
          </span>

          <!-- P12 实时通知铃铛 -->
          <NotificationBell />

          <n-tag type="info" size="small">
            {{ userStore.userInfo?.real_name || userStore.userInfo?.username }}
          </n-tag>

          <n-button size="small" @click="logout">登出</n-button>
        </n-space>
      </n-layout-header>

      <!-- 内容:自带滚动,滚动条起点在 header 下沿 -->
      <n-layout-content content-style="padding: 16px" class="content">
        <router-view />
      </n-layout-content>
    </div>
  </n-layout>
</template>

<script setup lang="ts">
import { computed, ref, watch, onMounted, h } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NLayout, NLayoutSider, NLayoutHeader, NLayoutContent,
  NSpace, NTag, NButton, NMenu, NSwitch, NDivider, NTooltip,
  useMessage, useNotification, type MenuOption
} from 'naive-ui'
import { useUserStore } from '@/stores/user'
import { useWSStore } from '@/stores/ws'
import NotificationBell from '@/components/NotificationBell.vue'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const wsStore = useWSStore()
const message = useMessage()
const notify = useNotification()

const switchLoading = ref(false)
// 侧栏收纳状态(收纳后 logo 只显示图标)
const siderCollapsed = ref(false)

const currentMenuKey = computed(() => (route.name as string) || '')

// 菜单图标:纯 SVG(不引图标库、不用 emoji),收纳成 64px 时才有东西可看
function menuIcon(paths: string[]) {
  return () => h('svg', {
    width: 20,
    height: 20,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    'stroke-width': 1.8,
    'stroke-linecap': 'round',
    'stroke-linejoin': 'round'
  }, paths.map(d => h('path', { d })))
}

const menuOptions: MenuOption[] = [
  {
    label: '今日待办',
    key: 'todo',
    icon: menuIcon([
      'M4 6.5l1.6 1.6L8.4 4.8',
      'M12 6.5h8',
      'M4 12l1.6 1.6L8.4 10.3',
      'M12 12h8',
      'M4 17.5l1.6 1.6L8.4 15.8',
      'M12 17.5h8'
    ])
  },
  {
    label: '看板',
    key: 'dashboard',
    icon: menuIcon(['M4 4h7v7H4z', 'M13 4h7v4h-7z', 'M13 10h7v10h-7z', 'M4 13h7v7H4z'])
  },
  {
    label: '注册对接池',
    key: 'pool',
    icon: menuIcon(['M6 4h12l2 10v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-5z', 'M4 14h4l1.6 3h4.8L16 14h4'])
  },
  {
    label: '我的玩家',
    key: 'leads',
    icon: menuIcon([
      'M10 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z',
      'M4 20a6 6 0 0 1 12 0',
      'M16.5 4.7a3.5 3.5 0 0 1 0 6.6',
      'M18 14.6a5.5 5.5 0 0 1 2 3.9'
    ])
  },
  {
    label: '查询',
    key: 'search',
    icon: menuIcon(['M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16z', 'M21 21l-4.3-4.3'])
  }
]

function handleMenuSelect(key: string) {
  router.push({ name: key })
}

// 切换接单开关
async function onToggleAccept(val: boolean) {
  switchLoading.value = true
  try {
    await userStore.setAcceptOrders(val)
    message.success(val ? '已开启接单 — 注册对接池将推送新注册' : '已停止接单 — 休息时间不会被打扰')
  } catch (err: any) {
    message.error(err?.message || '切换失败')
  } finally {
    switchLoading.value = false
  }
}

// 登录态变  WS 跟着变
watch(
  () => userStore.token,
  (token) => {
    if (token) {
      wsStore.connect(token)
      userStore.fetchSettings()
    } else {
      wsStore.disconnect()
    }
  },
  { immediate: true }
)

onMounted(() => {
  if (userStore.token) {
    wsStore.connect(userStore.token)
    userStore.fetchSettings()
  }
})

// P12 实时事件  高额 / 重新激活弹窗
watch(
  () => wsStore.lastMessage,
  (msg) => {
    if (!msg || msg.channel !== 'follow:realtime') return
    const data = msg.data || {}
    if (msg.event === 'order.high_value') {
      // 高额订单:弹 n-notification + 点"查看详情"跳转
      notify.create({
        type: 'warning',
        title: `高额订单 ${data.amount}`,
        content: `${data.game_code || ''} 玩家 ${data.player_id} 充值 ${data.amount}` +
                 (data.claimed_by_name ? ` · 维护员 ${data.claimed_by_name}` : ' · 暂无人认领'),
        duration: 8000,
        closable: true,
        action: () => h(
          NButton,
          {
            text: true,
            type: 'primary',
            onClick: () => {
              if (data.lead_id) router.push(`/leads/${data.lead_id}`)
            }
          },
          { default: () => '查看详情' }
        )
      })
    } else if (msg.event === 'player.react' && data.was_lost) {
      // 玩家重新激活(从流失恢复)
      notify.create({
        type: 'success',
        title: '玩家重新激活',
        content: `${data.game_code || ''} 玩家 ${data.player_id} 再次上线,已从流失状态恢复` +
                 (data.claimed_by_name ? ` · 维护员 ${data.claimed_by_name}` : ''),
        duration: 6000,
        action: () => h(
          NButton,
          {
            text: true,
            type: 'primary',
            onClick: () => {
              if (data.lead_id) router.push(`/leads/${data.lead_id}`)
            }
          },
          { default: () => '查看详情' }
        )
      })
    }
  }
)

function logout() {
  wsStore.disconnect()
  userStore.logout()
  router.push('/login')
}
</script>

<style scoped>
/* 左侧品牌:徽标图标 + 名称;收纳后只留图标(不会文字折行) */
.logo {
  height: 56px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 12px;
  border-bottom: 1px solid #e5e7eb;
  overflow: hidden;
}
.logo--collapsed {
  justify-content: center;
  padding: 0;
}
.logo-text {
  font-size: 14px;
  font-weight: 600;
  color: #1f2937;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.logo-mark {
  width: 32px;
  height: 32px;
  flex: 0 0 auto;
  border-radius: 10px;
  background: linear-gradient(135deg, #2563eb, #1d4ed8);
  color: #fff;
  font-weight: 800;
  font-size: 13px;
  letter-spacing: 0.5px;
  white-space: nowrap;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 4px 10px rgba(37, 99, 235, 0.3);
}
/* 右列:固定高度 flex 纵向布局 —— header 占固定高度不参与滚动,
   内容区占剩余高度自己滚动,滚动条因此从 header 下沿开始 */
.main-col {
  flex: 1 1 auto;
  min-width: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.header {
  flex: 0 0 56px;
  height: 56px;
  /* 右侧留 106px:3×34px 窗口控件 + 呼吸距离,避免「登出」被固定控件盖住 */
  padding: 0 106px 0 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: white;
}
/* 内容区:吃掉右列剩余高度并自己滚动
   (选择器比 naive-ui 的 .n-layout 的 flex:auto 更具体,确保不被覆盖) */
.main-col > .content {
  flex: 1 1 auto;
  min-height: 0;
}
/* 交互元素区域不参与窗口拖拽;不换行,溢出直接裁掉
   (header 左侧不再放页面标题,操作区靠右) */
.header-actions {
  flex-wrap: nowrap;
  overflow: hidden;
  margin-left: auto;
  -webkit-app-region: no-drag;
}
.ws-indicator {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-right: 6px;
}
/* 「已连接 / 未连接」不折行 */
.ws-status {
  white-space: nowrap;
}
.ws-indicator.connected { background: #10b981; }
.ws-indicator.disconnected { background: #ef4444; }
</style>
