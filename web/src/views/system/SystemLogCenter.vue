<template>
  <div>
    <n-card size="small" :bordered="false">
      <n-tabs v-model:value="activeTab" type="line" animated @update:value="onTabChange">
        <n-tab-pane name="operation" tab="操作日志" display-directive="show">
          <OperationLogPanel :active="activeTab === 'operation'" />
        </n-tab-pane>
        <n-tab-pane name="data" tab="数据变更审计" display-directive="show">
          <DataChangePanel :active="activeTab === 'data'" />
        </n-tab-pane>
        <n-tab-pane name="sysinfo" tab="系统运行信息" display-directive="show">
          <SysInfoPanel :active="activeTab === 'sysinfo'" />
        </n-tab-pane>
      </n-tabs>
    </n-card>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NCard, NTabs, NTabPane } from 'naive-ui'
import OperationLogPanel from './OperationLogPanel.vue'
import DataChangePanel from './DataChangePanel.vue'
import SysInfoPanel from './SysInfoPanel.vue'

const route = useRoute()
const router = useRouter()

const activeTab = ref<string>((route.query.tab as string) || 'operation')

function onTabChange(v: string) {
  activeTab.value = v
  router.replace({ query: { ...route.query, tab: v } })
}

onMounted(() => {
  const t = route.query.tab as string
  if (t) activeTab.value = t
})

watch(() => route.query.tab, (v) => {
  if (v && v !== activeTab.value) activeTab.value = v as string
})
</script>

<style scoped>
.page-header { display: flex; justify-content: flex-end; align-items: center; margin-bottom: 12px; }
</style>