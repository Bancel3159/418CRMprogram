<template>
  <n-space align="center" size="small" class="view-switcher">
    <span class="hint">视图</span>
    <!-- 只有一个视图时显示成标签,让客户知道「视图」这回事存在 -->
    <n-tag v-if="options.length <= 1" size="small" :bordered="false">
      {{ options[0]?.label || '我的玩家' }}
    </n-tag>
    <n-select
      v-else
      :value="modelValue"
      :options="options"
      size="small"
      style="width: 170px"
      @update:value="onPick"
    />
    <n-tag v-if="(filters || []).length" size="small" type="warning" :bordered="false">
      筛选 {{ (filters || []).length }} 条
    </n-tag>
    <n-tag v-if="(sorts || []).length" size="small" type="info" :bordered="false">
      排序 {{ (sorts || []).length }} 条
    </n-tag>
  </n-space>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NSpace, NSelect, NTag } from 'naive-ui'
import type { ListView } from '@/api/modules'

// 后端「我的玩家」的视图切换器（与 web 端同一个组件的精简版）
const props = defineProps<{
  modelValue: number | null
  views: ListView[]
  filters?: { code: string; operator: string; value?: any }[]
  sorts?: { code: string; order: 'asc' | 'desc' }[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', id: number): void
}>()

const options = computed(() =>
  props.views.map((v) => ({
    label: v.name === '默认视图' ? '我的玩家' : v.name,
    value: v.id
  }))
)

function onPick(id: number) {
  emit('update:modelValue', id)
}
</script>

<style scoped>
.view-switcher {
  flex-shrink: 0;
}
.hint {
  font-size: 12px;
  color: #999;
}
</style>
