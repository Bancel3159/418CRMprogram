<template>
  <div>
    <div class="page-header">
      <n-text depth="3" style="font-size: 12px">
        玩家列表由：前端提交字段 + 后端跟进字段 + 订单字段 + 自定义扩展字段的聚合而成；从右侧字段池添加到左侧完成配置和排序
      </n-text>
    </div>
    <ListViewEditor entity-type="player" />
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