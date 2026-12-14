<template>
  <div>
    <n-card size="small" :bordered="false" style="margin-bottom: 12px">
      <n-tabs
        v-model:value="activeTab"
        type="line"
        animated
        @update:value="onTabChange"
      >
        <n-tab-pane name="fields" tab="字段库">
          <FieldLibrary />
        </n-tab-pane>
        <n-tab-pane name="views" tab="视图编排">
          <ViewConfig />
        </n-tab-pane>
        <n-tab-pane name="dict" tab="字典管理">
          <DictsPanel />
        </n-tab-pane>
        <n-tab-pane name="currency" tab="货币管理">
          <CurrenciesPanel />
        </n-tab-pane>
      </n-tabs>
    </n-card>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NCard, NTabs, NTabPane } from 'naive-ui'
import FieldLibrary from './FieldLibrary.vue'
import ViewConfig from './ViewConfig.vue'
import DictsPanel from './Dicts.vue'
import CurrenciesPanel from './Currencies.vue'

const route = useRoute()
const router = useRouter()

const validTabs = ['fields', 'views', 'dict', 'currency'] as const
type TabName = (typeof validTabs)[number]

// P17 字段中心：配置中心从 6 个平铺 tab 重组为 4 个 ——
//   字段库（字段定义，改一处全端生效）
//   视图编排（哪些字段、放哪、什么顺序）
//   字典管理 / 货币管理（数据字典）
//
// 旧链接兼容：把原来的 tab 名映射到新的
const legacyTabMap: Record<string, TabName> = {
  'extension': 'fields',
  'player-view': 'views',
  'follow-player-view': 'views',
  'order-view': 'views'
}

function pickInitial(): TabName {
  const q = route.query.tab as string | undefined
  if (!q) return 'fields'
  if ((validTabs as readonly string[]).includes(q)) return q as TabName
  if (legacyTabMap[q]) return legacyTabMap[q]
  return 'fields'
}

const activeTab = ref<TabName>(pickInitial())

function onTabChange(val: TabName) {
  router.replace({ query: { ...route.query, tab: val } })
}

onMounted(() => {
  activeTab.value = pickInitial()
})
</script>
