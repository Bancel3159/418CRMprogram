<template>
  <div class="list-panel">
    <div class="filter-bar">
      <n-space wrap>
        <n-select v-model:value="filterStatus" placeholder="状态" clearable style="width: 140px" :options="statusOptions" @update:value="loadList" />
        <n-select v-model:value="filterGameId" placeholder="游戏" clearable filterable style="width: 200px" :options="gameOptions" @update:value="loadList" />
        <n-input v-model:value="filterKeyword" placeholder="玩家 ID / 用户名" clearable style="width: 200px" @keyup.enter="loadList" @clear="loadList" />
        <n-button @click="loadList" :loading="loading">查询</n-button>
        <n-button quaternary @click="resetFilter">重置</n-button>
        <ViewSwitcher
          :model-value="activeViewId"
          :views="views"
          :filters="filters"
          :sorts="sorts"
          @update:model-value="onPickView"
        />
      </n-space>
    </div>

    <n-data-table
      :columns="columns"
      :data="leads"
      :pagination="pagination"
      :bordered="false"
      :single-line="false"
      :loading="loading"
      @update:page="handlePageChange"
      @update:page-size="handlePageSizeChange"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, h, computed } from 'vue'
import { useRouter } from 'vue-router'
import { NDataTable, NButton, NSpace, NSelect, NInput, type DataTableColumns, type PaginationProps } from 'naive-ui'
import { leadApi, gameApi, type Lead } from '@/api/modules'
import { useFieldView } from '@/composables/useFieldView'
import ViewSwitcher from '@/components/ViewSwitcher.vue'

const router = useRouter()

const leads = ref<Lead[]>([])
const loading = ref(false)
const filterStatus = ref<string | null>(null)
const filterKeyword = ref('')
const filterGameId = ref<number | null>(null)
const gameOptions = ref<{ label: string; value: number }[]>([])

const statusOptions = [
  { label: '等待对接', value: 'pending' },
  { label: '已对接', value: 'claimed' },
  { label: '已流失', value: 'archived' }
]

const pagination = ref<PaginationProps>({
  page: 1,
  pageSize: 20,
  itemCount: 0,
  showSizePicker: true,
  pageSizes: [10, 20, 50, 100],
  onChange: (page: number) => {
    pagination.value!.page = page
    loadList()
  },
  onUpdatePageSize: (pageSize: number) => {
    pagination.value!.pageSize = pageSize
    pagination.value!.page = 1
    loadList()
  }
})

// ===== 视图配置 + 动态列 =====
// P17 字段中心：注册列表的列在「配置中心 → 视图编排」里配置
// 状态/是否目标等标签渲染由字段注册表的 formatter 决定（见 utils/formatters.ts）
// P19：可切换视图；视图自带筛选 / 排序（对接池有独立 tab，这里排除）
const {
  columns: fieldColumns,
  reload: reloadFieldView,
  views,
  viewId: activeViewId,
  filters,
  sorts,
  setView
} = useFieldView({
  entity: 'lead',
  exclude: ['对接池'],
  onChange: () => {
    pagination.value!.page = 1
    loadList()
  }
})

async function onPickView(id: number) {
  await setView(id)
}

const columns = computed<DataTableColumns<Lead>>(() => {
  // 复制一份，避免 push 污染 computed 缓存的数组
  const cols: DataTableColumns<Lead> = [...(fieldColumns.value as any[])] as DataTableColumns<Lead>
  cols.push({
    title: '操作',
    key: 'actions',
    width: 80,
    fixed: 'right',
    render: (row: Lead) => h(NButton, { size: 'small', text: true, type: 'primary', onClick: () => router.push(`/leads/${row.id}`) }, () => '详情')
  })
  return cols
})

async function loadGames() {
  try {
    const r: any = await gameApi.list()
    const list = (r.data?.list || r.data || []) as any[]
    gameOptions.value = list.map((g: any) => ({ label: `${g.code} - ${g.name}`, value: g.id }))
  } catch {}
}

async function loadList() {
  loading.value = true
  try {
    const params: any = {
      page: pagination.value.page,
      page_size: pagination.value.pageSize
    }
    if (filterStatus.value) params.status = filterStatus.value
    if (filterGameId.value !== null) params.game_id = filterGameId.value
    if (filterKeyword.value.trim()) {
      params.keyword = filterKeyword.value.trim()
    }
    // 视图 id —— 后端按视图自带的筛选 / 排序改写查询
    if (activeViewId.value) params.view_id = activeViewId.value
    const resp: any = await leadApi.list(params)
    leads.value = resp.data.list || []
    pagination.value.itemCount = resp.data.total || 0
  } catch (err) {
    // 错误由拦截器处理
  } finally {
    loading.value = false
  }
}

function handlePageChange(page: number) {
  pagination.value!.page = page
  loadList()
}

function handlePageSizeChange(pageSize: number) {
  pagination.value!.pageSize = pageSize
  pagination.value!.page = 1
  loadList()
}

function resetFilter() {
  filterStatus.value = null
  filterGameId.value = null
  filterKeyword.value = ''
  pagination.value!.page = 1
  loadList()
}

onMounted(async () => {
  await reloadFieldView()
  loadGames()
  loadList()
})
</script>

<style scoped>
.list-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.filter-bar {
  padding: 4px 0 12px 0;
}
</style>