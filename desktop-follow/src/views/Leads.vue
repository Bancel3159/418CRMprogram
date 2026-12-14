<template>
  <div>
    <div class="page-header">
      <div class="page-title">我的玩家</div>
      <n-space>
        <n-select v-model:value="filterGame" placeholder="游戏" clearable style="width: 190px" :options="gameOptions" @update:value="loadList" />
        <n-select v-model:value="filterHasOrders" placeholder="充值情况" clearable style="width: 130px" :options="hasOrdersOptions" @update:value="loadList" />
        <n-select v-model:value="filterIsTarget" placeholder="是否目标" clearable style="width: 120px" :options="targetOptions" @update:value="loadList" />
        <n-button @click="loadList" :loading="loading">刷新</n-button>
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
      :columns="dynamicColumns"
      :data="players"
      :loading="loading"
      :pagination="pagination"
      :bordered="false"
      :row-key="(row: any) => `${row.player_id}-${row.game_id}`"
      @update:page="(p: number) => { pagination.page = p; loadList() }"
      @update:page-size="(s: number) => { pagination.pageSize = s; pagination.page = 1; loadList() }"
    />

    <n-empty v-if="!loading && players.length === 0" description="暂无玩家" style="margin-top: 24px" />
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, h, computed } from 'vue'
import { useRouter } from 'vue-router'
import { NDataTable, NButton, NSpace, NSelect, NTag, NEmpty, useMessage, type DataTableColumns } from 'naive-ui'
import { playerApi, listViewApi, type ListViewField, type ListView } from '@/api/modules'
import { formatAmount, currencyListLabel, loadCurrencies } from '@/utils/currency'
import { useOptions } from '@/composables/useOptions'
import ViewSwitcher from '@/components/ViewSwitcher.vue'

const router = useRouter()
const message = useMessage()

const players = ref<any[]>([])
const loading = ref(false)
const pagination = ref({ page: 1, pageSize: 20, itemCount: 0, showSizePicker: true, pageSizes: [10, 20, 50, 100] })

const filterGame = ref<number | null>(null)
const filterHasOrders = ref<string | null>(null)
const filterIsTarget = ref<string | null>(null)
const { gameOptions, loadOptions } = useOptions()

const targetOptions = [
  { label: '目标', value: 'target' },
  { label: '非目标', value: 'not_target' }
]
const hasOrdersOptions = [
  { label: '有充值', value: 'true' },
  { label: '无充值', value: 'false' }
]

// ============ P10 视图配置 + 动态列 ============
// 列由 admin 在「配置中心 → 后端玩家列表字段配置」维护,follow 端只读
// 没有 follow_player 视图时(老库)回退到 web 端玩家列表的 player 视图
//
// P19 多维表格：后端也能切视图；视图自带筛选 / 排序（view_id 传给后端生效）
const viewFields = ref<ListViewField[]>([])
const views = ref<ListView[]>([])
const activeViewId = ref<number | null>(null)
const filters = ref<{ code: string; operator: string; value?: any }[]>([])
const sorts = ref<{ code: string; order: 'asc' | 'desc' }[]>([])

// 记住上次选的视图
const VIEW_STORE_KEY = 'crm_view_follow_player_table_follow'

function pickView(): ListView | null {
  if (!views.value.length) return null
  const saved = Number(localStorage.getItem(VIEW_STORE_KEY) || 0)
  if (saved) {
    const hit = views.value.find((v) => v.id === saved)
    if (hit) return hit
  }
  return views.value.find((v) => v.is_default) || views.value[0]
}

async function loadViews() {
  try {
    const resp: any = await listViewApi.listByEntity('follow_player', 'table', 'follow')
    views.value = (resp.data || []) as ListView[]
  } catch {
    views.value = []
  }
}

async function loadDefaultView() {
  const v = pickView()
  try {
    if (v) {
      const resp: any = await listViewApi.getDefault('follow_player', v.name)
      viewFields.value = (resp.data?.fields || []) as ListViewField[]
      activeViewId.value = resp.data?.view?.id ?? v.id
      filters.value = (resp.data?.filters || v.filters || []) as any[]
      sorts.value = (resp.data?.sorts || v.sorts || []) as any[]
      localStorage.setItem(VIEW_STORE_KEY, String(activeViewId.value))
      if (viewFields.value.length > 0) return
    } else {
      const resp: any = await listViewApi.getDefault('follow_player')
      viewFields.value = (resp.data?.fields || []) as ListViewField[]
      activeViewId.value = resp.data?.view?.id ?? null
      filters.value = (resp.data?.filters || []) as any[]
      sorts.value = (resp.data?.sorts || []) as any[]
      if (viewFields.value.length > 0) return
    }
  } catch {
    // 未配置 follow_player 视图,继续回退
  }
  try {
    const resp: any = await listViewApi.getDefault('player')
    viewFields.value = (resp.data?.fields || []) as ListViewField[]
  } catch {
    viewFields.value = []
  }
}

async function onPickView(id: number) {
  localStorage.setItem(VIEW_STORE_KEY, String(id))
  await loadDefaultView()
  pagination.value.page = 1
  loadList()
}

// 视图没配 / 拉取失败时的兜底列
const FALLBACK_FIELDS: ListViewField[] = [
  { code: 'game_code', label: '游戏', source: 'lead_basic', width: 100 },
  { code: 'player_id', label: '玩家 ID', source: 'lead_basic', width: 140 },
  { code: 'latest_username', label: '玩家名', source: 'lead_basic', width: 120 },
  { code: 'lead_count', label: '注册数', source: 'lead_aggregation', width: 90, formatter: 'number' },
  { code: 'order_count', label: '订单数', source: 'order_summary', width: 90, formatter: 'number' },
  { code: 'total_order_amount', label: '充值金额', source: 'order_summary', width: 120, formatter: 'money' },
  { code: 'last_follow_at', label: '最后跟进', source: 'follow_record', width: 170, formatter: 'datetime' }
]

const dynamicColumns = computed<DataTableColumns<any>>(() => {
  const fields = viewFields.value.length > 0 ? viewFields.value : FALLBACK_FIELDS
  const cols: DataTableColumns<any> = fields.map((f) => ({
    title: f.label,
    key: f.code,
    width: f.width || undefined,
    align: (f.align as any) || 'left',
    render: renderCellFor(f)
  }))

  // 操作列固定在最后
  cols.push({
    title: '操作',
    key: '__actions',
    width: 100,
    fixed: 'right',
    align: 'center',
    render: (row: any) =>
      h(
        NButton,
        {
          size: 'small',
          type: 'primary',
          text: true,
          onClick: () => openDetail(row)
        },
        () => '详情'
      )
  })

  return cols
})

function renderCellFor(f: ListViewField) {
  const code = f.code
  const fmt = f.formatter || 'default'

  // extension.<key>
  if (code.startsWith('extension.')) {
    const key = code.substring('extension.'.length)
    return (row: any) => {
      const val = row?.extension?.[key]
      return val === undefined || val === null || val === '' ? '—' : String(val)
    }
  }

  return (row: any) => {
    const val = getRaw(row, f.source_key || code)
    if (val === undefined || val === null || val === '') return '—'
    return formatByFormatter(fmt, val, code, row)
  }
}

function getRaw(row: any, code: string): any {
  if (!row) return undefined
  if (code in row) return row[code]
  // nested path
  const parts = code.split('.')
  let cur: any = row
  for (const p of parts) {
    if (cur == null) return undefined
    cur = cur[p]
  }
  return cur
}

function formatByFormatter(fmt: string, val: any, code: string, row: any): any {
  switch (fmt) {
    case 'datetime':
      return new Date(val).toLocaleString('zh-CN', { hour12: false })
    case 'date':
      return new Date(val).toLocaleDateString('zh-CN')
    case 'number':
      return typeof val === 'number' ? val.toLocaleString('zh-CN') : String(val)
    case 'money':
      // 金额只显示数字,货币单独一列(currency_list)
      return formatAmount(val)
    case 'currency_list': {
      const list = Array.isArray(val) ? (val as string[]) : []
      return currencyListLabel(list) || '—'
    }
    case 'target_tag':
      return h(NTag, { size: 'small', type: val === 'target' ? 'success' : 'default' }, () => val === 'target' ? '目标' : '非目标')
    case 'paid_tag':
      return h(NTag, { size: 'small', type: val ? 'success' : 'default' }, () => val ? '已付' : '未付')
    case 'lead_status_tag':
      return h(NTag, { size: 'small' }, () => ({ pending: '等待对接', claimed: '已对接', archived: '已流失' }[val as string] || String(val)))
    case 'user_list': {
      // creator_names / claimer_names —— 后端给花名数组;老数据只有 id 时退化成"N 人"
      const list = row?.[code] as (string | number)[] | undefined
      if (!list || list.length === 0) return '—'
      const names = list.filter(v => typeof v === 'string')
      if (names.length === list.length) return names.join('、')
      return `${list.length} 人`
    }
    default:
      return String(val)
  }
}

// 打开详情:player 维度 → 最新 lead 的操作页
function openDetail(row: any) {
  const leadId = row?.latest_lead_id
  if (!leadId) {
    message.warning('该玩家没有可查看的注册')
    return
  }
  router.push(`/leads/${leadId}`)
}

async function loadList() {
  loading.value = true
  try {
    const params: any = {
      page: pagination.value.page,
      page_size: pagination.value.pageSize
    }
    if (filterGame.value) params.game_id = filterGame.value
    if (filterHasOrders.value) params.has_orders = filterHasOrders.value
    if (filterIsTarget.value) params.is_target = filterIsTarget.value
    // 视图 id —— 后端按视图自带的筛选 / 排序改写查询
    if (activeViewId.value) params.view_id = activeViewId.value
    const resp: any = await playerApi.list(params)
    players.value = resp.data?.list || []
    pagination.value.itemCount = resp.data?.total || 0
  } catch (err: any) {
    message.error(err?.message || '加载失败')
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  loadCurrencies()
  loadOptions()
  await loadViews()
  await loadDefaultView()
  await loadList()
})
</script>
