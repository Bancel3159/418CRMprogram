<template>
  <div>
    <!-- 顶部操作条：和「游戏管理 → 新增游戏」一样放在左上角 -->
    <div class="page-header">
      <n-space>
        <n-button v-if="userStore.isAdmin" @click="goUploadTemplates">上传模板</n-button>
        <n-button v-if="userStore.isAdmin" type="primary" @click="goImport">手动导入</n-button>
      </n-space>
      <ViewSwitcher
        :model-value="activeViewId"
        :views="views"
        :filters="filters"
        :sorts="sorts"
        @update:model-value="onPickView"
      />
    </div>

    <!-- 过滤栏 -->
    <n-card size="small" style="margin-bottom: 12px">
      <n-space :wrap="false">
        <n-select v-model:value="filter.attribution_status" :options="attributionOptions" placeholder="归属状态" clearable style="width: 140px" @update:value="loadList" />
        <n-select v-model:value="filter.source" :options="sourceOptions" placeholder="来源" clearable style="width: 120px" @update:value="loadList" />
        <n-select v-model:value="filter.status" :options="statusOptions" placeholder="订单状态" clearable style="width: 120px" @update:value="loadList" />
        <n-select v-model:value="filter.game_id" :options="gameOptions" placeholder="游戏" clearable filterable style="width: 160px" @update:value="loadList" />
        <n-input v-model:value="filter.order_no" placeholder="订单号" clearable style="width: 180px" @keyup.enter="loadList" @clear="loadList" />
        <n-input v-model:value="filter.player_id" placeholder="玩家 ID" clearable style="width: 140px" @keyup.enter="loadList" @clear="loadList" />
        <n-date-picker v-model:value="dateRange" type="daterange" clearable style="width: 260px" @update:value="onDateChange" />
        <n-button @click="loadList">查询</n-button>
        <n-button quaternary @click="resetFilter">重置</n-button>
      </n-space>
    </n-card>

    <!-- 表格：列由默认视图配置 -->
    <n-data-table
      :columns="dynamicColumns"
      :data="orders"
      :loading="loading"
      :bordered="false"
      :pagination="pagination"
      :row-key="(row: any) => row.id"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, h, onMounted, computed } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NSpace, NSelect, NInput, NDatePicker, NCard, NDataTable, useMessage, type DataTableColumns } from 'naive-ui'
import { orderApi, gameApi, type Order } from '@/api/modules'
import { loadCurrencies } from '@/utils/currency'
import { useFieldView } from '@/composables/useFieldView'
import { useUserStore } from '@/stores/user'
import ViewSwitcher from '@/components/ViewSwitcher.vue'

const message = useMessage()
const router = useRouter()
const userStore = useUserStore()

const orders = ref<Order[]>([])
const loading = ref(false)
const total = ref(0)

const filter = reactive({
  attribution_status: 'pending_attribution' as string | null,
  source: null as string | null,
  status: null as string | null,
  game_id: null as number | null,
  order_no: '' as string,
  player_id: '' as string,
  start_date: '' as string,
  end_date: '' as string
})

const dateRange = ref<[number, number] | null>(null)
const gameOptions = ref<{ label: string; value: number }[]>([])

const pagination = reactive({
  page: 1,
  pageSize: 20,
  showSizePicker: true,
  pageSizes: [20, 50, 100],
  itemCount: 0,
  onChange: (p: number) => { pagination.page = p; loadList() },
  onUpdatePageSize: (s: number) => { pagination.pageSize = s; pagination.page = 1; loadList() }
})

const attributionOptions = [
  { label: '待人工绑定', value: 'pending_attribution' },
  { label: '自动归属', value: 'auto_attributed' },
  { label: '人工绑定', value: 'manual_attributed' }
]
const sourceOptions = [
  { label: '手动上传', value: 'manual' },
  { label: 'API 拉取', value: 'api' },
  { label: 'Webhook', value: 'webhook' }
]
const statusOptions = [
  { label: '已支付', value: 'paid' },
  { label: '已退款', value: 'refunded' },
  { label: '待支付', value: 'pending' },
  { label: '已取消', value: 'cancelled' }
]

// ===== 视图配置 + 动态列 =====
// P17 字段中心：视图编排与字段定义由后端 field-context 一次返回，
// 显示名已在后端按「视图覆盖 > 字段注册表」继承完成
// P19：视图可切换，且自带筛选 / 排序 —— 切视图后重新拉数据
const {
  columns: fieldColumns,
  reload: reloadFieldView,
  views,
  viewId: activeViewId,
  filters,
  sorts,
  setView
} = useFieldView({
  entity: 'order',
  ellipsis: true,
  onChange: () => {
    pagination.page = 1
    loadList()
  }
})

async function onPickView(id: number) {
  await setView(id)
}

const dynamicColumns = computed<DataTableColumns<Order>>(() => {
  // 操作列固定加在最后（复制一份，避免污染 computed 缓存的数组）
  const cols: DataTableColumns<Order> = [...(fieldColumns.value as any[])] as DataTableColumns<Order>
  cols.push({
    title: '操作',
    key: 'actions',
    width: 90,
    render: (r: Order) => h(NButton, { size: 'small', text: true, type: 'primary', onClick: () => viewDetail(r) }, () => '详情')
  })
  return cols
})

// ===== 数据加载 =====
async function loadList() {
  loading.value = true
  try {
    const params: any = {
      page: pagination.page,
      page_size: pagination.pageSize
    }
    if (filter.attribution_status) params.attribution_status = filter.attribution_status
    if (filter.source) params.source = filter.source
    if (filter.status) params.status = filter.status
    if (filter.game_id) params.game_id = filter.game_id
    if (filter.order_no) params.order_no = filter.order_no
    if (filter.player_id) params.player_id = filter.player_id
    if (filter.start_date) params.start_date = filter.start_date
    if (filter.end_date) params.end_date = filter.end_date
    // 视图 id —— 后端按视图自带的筛选 / 排序改写查询
    if (activeViewId.value) params.view_id = activeViewId.value

    const resp: any = await orderApi.list(params)
    orders.value = resp.data?.list || []
    total.value = resp.data?.total || 0
    pagination.itemCount = total.value
  } catch (e) {
    message.error('加载失败')
  } finally {
    loading.value = false
  }
}

async function loadGames() {
  try {
    const resp: any = await gameApi.list({ page: 1, page_size: 100 })
    // 后端返回 { list, total, page, page_size },取 list(直接 .map 会因为不是数组而抛错)
    const list = (resp.data?.list || resp.data || []) as any[]
    gameOptions.value = list.map((g: any) => ({ label: `${g.code} - ${g.name}`, value: g.id }))
  } catch {}
}

function onDateChange(v: [number, number] | null) {
  if (v) {
    const fmt = (ts: number) => new Date(ts).toISOString().slice(0, 10)
    filter.start_date = fmt(v[0])
    filter.end_date = fmt(v[1])
  } else {
    filter.start_date = ''
    filter.end_date = ''
  }
  loadList()
}

function resetFilter() {
  filter.attribution_status = null
  filter.source = null
  filter.status = null
  filter.game_id = null
  filter.order_no = ''
  filter.player_id = ''
  filter.start_date = ''
  filter.end_date = ''
  dateRange.value = null
  pagination.page = 1
  loadList()
}

function viewDetail(row: Order) {
  router.push(`/orders/${row.id}`)
}

function goImport() {
  router.push('/orders/import')
}

function goUploadTemplates() {
  router.push('/system/games?tab=upload')
}

onMounted(async () => {
  loadCurrencies()
  await reloadFieldView()
  loadGames()
  loadList()
})
</script>

<style scoped>
.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
}
</style>