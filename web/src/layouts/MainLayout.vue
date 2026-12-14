<template>
  <n-layout has-sider style="height: 100vh">
    <n-layout-sider
      bordered
      :width="220"
      :native-scrollbar="false"
      collapse-mode="width"
      :collapsed-width="64"
      :collapsed="collapsed"
      show-trigger
      @collapse="collapsed = true"
      @expand="collapsed = false"
    >
      <div class="logo" :class="{ 'logo--collapsed': collapsed }">
        <div class="logo-mark">海外</div>
        <span v-if="!collapsed" class="logo-text">418 CRM</span>
      </div>
      <n-menu
        :value="activeKey"
        :collapsed="collapsed"
        :collapsed-width="64"
        :collapsed-icon-size="22"
        :options="menuOptions"
        :indent="18"
        @update:value="handleMenuClick"
      />
    </n-layout-sider>
    <n-layout>
      <n-layout-header bordered class="header">
        <div class="header-left">
          <span style="font-size: 16px; font-weight: 600">{{ currentTitle }}</span>
        </div>
        <div class="header-right">
          <AlertBell v-if="userStore.isAdmin" />
          <n-dropdown :options="userMenuOptions" trigger="click" @select="handleUserMenu">
            <div class="user-info">
              <n-avatar round size="small" style="background: #18a058">
                {{ userStore.userInfo?.real_name?.charAt(0) || '?' }}
              </n-avatar>
              <span style="margin-left: 8px">
                {{ userStore.userInfo?.real_name || userStore.userInfo?.username }}
              </span>
              <n-tag size="small" style="margin-left: 8px" type="success">
                {{ userStore.roleLabel }}
              </n-tag>
            </div>
          </n-dropdown>
        </div>
      </n-layout-header>
      <n-layout-content content-style="padding: 16px;" :native-scrollbar="false">
        <router-view />
      </n-layout-content>
    </n-layout>
  </n-layout>
</template>

<script setup lang="ts">
import { ref, computed, h } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NLayout, NLayoutSider, NLayoutHeader, NLayoutContent, NMenu, NDropdown, NAvatar, NTag, type MenuOption, type DropdownOption } from 'naive-ui'
import { useUserStore } from '@/stores/user'
import AlertBell from '@/components/AlertBell.vue'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const collapsed = ref(false)
const activeKey = computed(() => route.path)
const currentTitle = computed(() => (route.meta.title as string) || '418 CRM')

// 菜单图标:纯 SVG(不引图标库、不用 emoji),侧栏收纳成 64px 时才有东西可看
// 写法与 desktop-follow 的 MainLayout.vue 保持一致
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

// 菜单
const menuOptions = computed<MenuOption[]>(() => {
  const baseMenus: MenuOption[] = [
    {
      label: '数据看板',
      key: '/dashboard',
      icon: menuIcon(['M4 4h7v7H4z', 'M13 4h7v4h-7z', 'M13 10h7v10h-7z', 'M4 13h7v7H4z'])
    },
    {
      label: '注册管理',
      key: '/leads',
      icon: menuIcon([
        'M9 4h6v3H9z',
        'M8 5H6a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1h-2',
        'M9 12h6',
        'M9 16h4'
      ])
    },
    {
      label: '玩家列表',
      key: '/players',
      icon: menuIcon([
        'M10 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z',
        'M4 20a6 6 0 0 1 12 0',
        'M16.5 4.7a3.5 3.5 0 0 1 0 6.6',
        'M18 14.6a5.5 5.5 0 0 1 2 3.9'
      ])
    },
    {
      label: '订单数据',
      key: '/orders',
      icon: menuIcon([
        'M6 3h12v18l-3-2-3 2-3-2-3 2V3z',
        'M9 8h6',
        'M9 12h6'
      ])
    }
  ]

  const systemMenus: MenuOption[] = [
    {
      label: '系统管理',
      key: 'system',
      icon: menuIcon([
        'M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z',
        'M4.5 12a7.5 7.5 0 0 1 .1-1.2l-1.7-1.3 1.5-2.6 2 .8a7.6 7.6 0 0 1 2-1.2L8.7 4h3l.3 2.5a7.6 7.6 0 0 1 2 1.2l2-.8 1.5 2.6-1.7 1.3a7.6 7.6 0 0 1 0 2.4l1.7 1.3-1.5 2.6-2-.8a7.6 7.6 0 0 1-2 1.2L11.7 20h-3l-.3-2.5a7.6 7.6 0 0 1-2-1.2l-2 .8L2.9 14.5l1.7-1.3a7.6 7.6 0 0 1-.1-1.2z'
      ]),
      children: [
        {
          label: '用户管理',
          key: '/system/users',
          icon: menuIcon(['M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8z', 'M5 20a7 7 0 0 1 14 0'])
        },
        {
          label: '部门管理',
          key: '/system/departments',
          icon: menuIcon(['M9 3h6v4H9z', 'M3 15h6v6H3z', 'M15 15h6v6h-6z', 'M12 7v4', 'M6 13h12v2'])
        },
        {
          label: '游戏管理',
          key: '/system/games',
          icon: menuIcon([
            'M7 7h10a4 4 0 0 1 4 4v3a2.5 2.5 0 0 1-4.4 1.6L15.5 14h-7l-1.1 1.6A2.5 2.5 0 0 1 3 14v-3a4 4 0 0 1 4-4z',
            'M7.5 10.5v3',
            'M6 12h3',
            'M16 11.5h.01',
            'M18 13.5h.01'
          ])
        },
        {
          label: '配置中心',
          key: '/system/config',
          icon: menuIcon(['M4 7h18', 'M8 5v4', 'M4 12h18', 'M15 10v4', 'M4 17h18', 'M10 15v4'])
        },
        {
          label: '系统日志',
          key: '/system/audit',
          icon: menuIcon([
            'M6 3h8l4 4v14a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z',
            'M14 3v5h5',
            'M8.5 13h7',
            'M8.5 16.5h5'
          ])
        }
      ]
    }
  ]

  if (userStore.isAdmin) {
    baseMenus.push(...systemMenus)
  }

  return baseMenus
})

function handleMenuClick(key: string) {
  router.push(key)
}

// 用户下拉菜单
const userMenuOptions: DropdownOption[] = [
  { label: '退出登录', key: 'logout' }
]

async function handleUserMenu(key: string) {
  if (key === 'logout') {
    try { await userStore.logout() } catch {}
    router.push('/login')
  }
}
</script>

<style scoped>
/* 左侧品牌:徽标图标 + 文字;侧栏收纳后只留图标(不会文字折行) */
.logo {
  height: 60px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 14px;
  border-bottom: 1px solid #f0f0f0;
  overflow: hidden;
}
.logo--collapsed {
  justify-content: center;
  padding: 0;
}
.logo-mark {
  width: 32px;
  height: 32px;
  flex: 0 0 auto;
  border-radius: 10px;
  background: linear-gradient(135deg, #18a058, #0f7a44);
  color: #fff;
  font-weight: 800;
  font-size: 13px;
  letter-spacing: 0.5px;
  white-space: nowrap;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 4px 10px rgba(24, 160, 88, 0.3);
}
.logo-text {
  font-size: 18px;
  font-weight: 700;
  color: #18a058;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.header {
  height: 60px;
  padding: 0 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: white;
}

.header-right {
  display: flex;
  align-items: center;
}

.user-info {
  display: flex;
  align-items: center;
  cursor: pointer;
  padding: 6px 12px;
  border-radius: 4px;
}

.user-info:hover {
  background: #f5f7fa;
}
</style>