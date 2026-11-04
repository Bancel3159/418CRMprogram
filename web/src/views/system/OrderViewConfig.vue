<template>
  <div>
    <div class="page-header">
      <n-text depth="3" style="font-size: 12px">
        订单列表由：前端字段 + 后端字段 + 订单及回传数据等聚合而成；从右侧字段池添加到左侧完成配置及排序
      </n-text>
    </div>
    <ListViewEditor entity-type="order" />
  </div>
</template>

<script setup lang="ts">
import { NText } from 'naive-ui'
import ListViewEditor from '@/components/ListViewEditor.vue'
</script>

<style scoped>
.page-header {
  display: flex;
  justify-content: flex-end;
  align-items: baseline;
  margin-bottom: 12px;
}
</style>