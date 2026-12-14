<template>
  <n-space v-if="options.length > 0" align="center" size="small" class="view-switcher">
    <span class="hint">视图</span>
    <!-- 只有一个视图时显示成标签（下拉框没什么可切的），让客户知道「视图」这回事存在 -->
    <n-tag v-if="options.length === 1" size="small" :bordered="false">
      {{ options[0]?.label || '默认视图' }}
    </n-tag>
    <n-select
      v-else
      :value="modelValue"
      :options="options"
      size="small"
      style="width: 190px"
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
import type { ListView, ListViewFilter, ListViewSort } from '@/api/modules'
import { viewFriendlyName } from '@/utils/viewNames'

// 列表页的「视图切换器」
//
// 多维表格的核心体验：同一张数据表可以有多套视图（各挑各的字段、各有各的筛选排序），
// 页面上一个下拉就能切过去。切完由父组件重新拉数据。
const props = defineProps<{
  /** 当前视图 id */
  modelValue: number | null
  /** 该数据表下的全部视图 */
  views: ListView[]
  /** 当前视图的筛选条数（角标） */
  filters?: ListViewFilter[]
  /** 当前视图的排序条数（角标） */
  sorts?: ListViewSort[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', id: number): void
}>()

const options = computed(() =>
  props.views.map((v) => ({
    label: viewFriendlyName(v),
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
