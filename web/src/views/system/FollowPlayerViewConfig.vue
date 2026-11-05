<template>
  <div>
    <div class="page-header">
      <n-text depth="3" style="font-size: 12px">
        维护端(follow)「我的玩家」列表的列配置，与 web 端玩家列表分开维护；字段来源同为玩家聚合数据
      </n-text>
    </div>
    <ListViewEditor entity-type="follow_player" />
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
