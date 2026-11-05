<template>
  <div>
    <div class="page-header">
      <n-text depth="3" style="font-size: 12px">
      </n-text>
    </div>

    <n-card size="small" :bordered="false" style="margin-bottom: 12px">
      <n-tabs
        v-model:value="activeTab"
        type="line"
        animated
        @update:value="onTabChange"
      >
        <n-tab-pane name="dict" tab="字典管理">
          <DictsPanel />
        </n-tab-pane>
        <n-tab-pane name="extension" tab="注册自定义字段">
          <ExtensionFieldsPanel />
        </n-tab-pane>
        <n-tab-pane name="player-view" tab="玩家列表字段配置">
          <PlayerViewConfig />
        </n-tab-pane>
        <n-tab-pane name="follow-player-view" tab="维护端玩家列表字段配置">
          <FollowPlayerViewConfig />
        </n-tab-pane>
        <n-tab-pane name="order-view" tab="订单列表字段配置">
          <OrderViewConfig />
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
import { NCard, NTabs, NTabPane, NText } from 'naive-ui'
import DictsPanel from './Dicts.vue'
import ExtensionFieldsPanel from './ExtensionFields.vue'
import PlayerViewConfig from './PlayerViewConfig.vue'
import FollowPlayerViewConfig from './FollowPlayerViewConfig.vue'
import OrderViewConfig from './OrderViewConfig.vue'
import CurrenciesPanel from './Currencies.vue'

const route = useRoute()
const router = useRouter()

const validTabs = ['dict', 'extension', 'player-view', 'follow-player-view', 'order-view', 'currency'] as const
type TabName = (typeof validTabs)[number]

function pickInitial(): TabName {
  const q = route.query.tab as string | undefined
  if (q && (validTabs as readonly string[]).includes(q)) return q as TabName
  return 'dict'
}

const activeTab = ref<TabName>(pickInitial())

function onTabChange(val: TabName) {
  router.replace({ query: { ...route.query, tab: val === 'dict' ? undefined : val } })
}

onMounted(() => {
  activeTab.value = pickInitial()
})
</script>

<style scoped>
.page-header {
  display: flex;
  justify-content: flex-end;
  align-items: baseline;
  margin-bottom: 16px;
}
</style>