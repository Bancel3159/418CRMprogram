<template>
  <div class="pool-panel">
    <div class="filter-bar">
      <n-space wrap>
        <n-input v-model:value="filterKeyword" placeholder="玩家 ID" clearable style="width: 200px" @keyup.enter="loadList" @clear="loadList" />
        <n-button @click="loadList" :loading="loading">刷新</n-button>
      </n-space>
    </div>

    <n-data-table
      :columns="columns"
      :data="leads"
      :pagination="pagination"
      :loading="loading"
      :bordered="false"
      @update:page="(p: number) => { pagination.page = p; loadList() }"
      @update:page-size="(s: number) => { pagination.pageSize = s; pagination.page = 1; loadList() }"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, h, computed } from 'vue'
import { useRouter } from 'vue-router'
import { NDataTable, NButton, NSpace, NInput, useMessage, type DataTableColumns } from 'naive-ui'
import { leadApi, type Lead } from '@/api/modules'
import { useFieldView } from '@/composables/useFieldView'

const router = useRouter()
const message = useMessage()

const leads = ref<Lead[]>([])
const total = ref(0)
const loading = ref(false)
const filterKeyword = ref('')

const pagination = ref({ page: 1, pageSize: 20, itemCount: 0, showSizePicker: true, pageSizes: [10, 20, 50] })

// ===== 视图配置 + 动态列 =====
// P17 字段中心：对接池的列在「配置中心 → 视图编排」里配置
// P19：视图固定为「对接池」（它有自己的 tab），但筛选 / 排序依然生效
const { columns: fieldColumns, reload: reloadFieldView, viewId: activeViewId } = useFieldView({
  entity: 'lead',
  name: '对接池'
})

const columns = computed<DataTableColumns<Lead>>(() => {
  // 复制一份，避免 push 污染 computed 缓存的数组
  const cols: DataTableColumns<Lead> = [...(fieldColumns.value as any[])] as DataTableColumns<Lead>
  cols.push({
    title: '操作',
    key: 'actions',
    width: 120,
    fixed: 'right',
    render: (row: Lead) => h('div', { style: 'display: flex; gap: 8px' }, [
      h(NButton, { size: 'small', type: 'primary', onClick: () => handleClaim(row) }, () => '抢单'),
      h(NButton, { size: 'small', text: true, onClick: () => router.push(`/leads/${row.id}`) }, () => '详情')
    ])
  })
  return cols
})

async function loadList() {
  loading.value = true
  try {
    const resp: any = await leadApi.pool({
      page: pagination.value.page,
      page_size: pagination.value.pageSize,
      // 视图 id —— 后端按视图自带的筛选 / 排序改写查询
      ...(activeViewId.value ? { view_id: activeViewId.value } : {})
    })
    leads.value = resp.data.list || []
    total.value = resp.data.total || 0
    pagination.value.itemCount = total.value
  } catch {} finally {
    loading.value = false
  }
}

async function handleClaim(row: Lead) {
  try {
    const resp: any = await leadApi.claim(row.id)
    if (resp.data.token_to_copy) {
      try { await navigator.clipboard.writeText(resp.data.token_to_copy) } catch {}
    }
    message?.success?.('认领成功，token 已复制')
    loadList()
  } catch {}
}

onMounted(async () => {
  await reloadFieldView()
  loadList()
})
</script>

<style scoped>
.pool-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.filter-bar {
  padding: 4px 0 12px 0;
}
</style>