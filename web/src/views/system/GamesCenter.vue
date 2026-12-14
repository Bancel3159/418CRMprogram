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
        <n-tab-pane name="games" tab="游戏列表">
          <GamesPanel />
        </n-tab-pane>
        <n-tab-pane name="upload" tab="订单上传模板">
          <UploadTemplatesPanel entity-type="order" />
        </n-tab-pane>
        <n-tab-pane name="player-upload" tab="玩家上传模板">
          <UploadTemplatesPanel entity-type="player" />
        </n-tab-pane>
      </n-tabs>
    </n-card>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NCard, NTabs, NTabPane, NText } from 'naive-ui'
import GamesPanel from './Games.vue'
import UploadTemplatesPanel from './UploadTemplates.vue'

const route = useRoute()
const router = useRouter()

const TAB_MAP: Record<string, string> = {
  games: 'games',
  upload: 'upload',
  'player-upload': 'player-upload'
}

// URL 上的 tab 必须落在已有 tab 里 —— 认不出来的(比如旧链接的 ?tab=partners)
// 一律回落到「游戏列表」，否则 n-tabs 找不到对应 tab pane，页面只剩空壳
function tabFromQuery(q: unknown): string {
  const v = typeof q === 'string' ? q : ''
  return TAB_MAP[v] || 'games'
}

const activeTab = ref<string>(tabFromQuery(route.query.tab))

function onTabChange(val: string) {
  router.replace({ query: { ...route.query, tab: val === 'games' ? undefined : val } })
}

// URL 变了(浏览器前进/后退、手输地址)也跟着切
watch(
  () => route.query.tab,
  (q) => {
    activeTab.value = tabFromQuery(q)
  }
)
</script>

<style scoped>
.page-header {
  display: flex;
  justify-content: flex-end;
  align-items: baseline;
  margin-bottom: 16px;
}
</style>