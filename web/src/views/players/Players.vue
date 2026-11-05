<template>
  <div>
    <!-- 顶部操作条：和「游戏管理 → 新增游戏」一样放在左上角 -->
    <div class="page-header">
      <n-space>
        <n-button v-if="userStore.isAdmin" @click="goUploadTemplates">上传模板</n-button>
        <n-button v-if="userStore.isAdmin" type="primary" @click="goImport">手动导入</n-button>
      </n-space>
    </div>

    <!-- 筛选条 -->
    <div class="card-section" style="padding: 12px; margin-bottom: 12px">
      <n-space wrap>
        <n-input v-model:value="filterPlayerId" placeholder="玩家 ID(模糊)" clearable style="width: 200px" @keyup.enter="loadList" @clear="loadList" />
        <n-input v-model:value="filterCountry" placeholder="国家(模糊)" clearable style="width: 160px" @keyup.enter="loadList" @clear="loadList" />
        <n-select v-model:value="filterGameId" placeholder="游戏" clearable style="width: 200px" :options="gameOptions" @update:value="loadList" />
        <n-select v-model:value="filterIsTarget" placeholder="是否目标" clearable style="width: 120px" :options="targetOptions" @update:value="loadList" />
        <n-select v-model:value="filterIsPaid" placeholder="是否付费" clearable style="width: 120px" :options="isPaidOptions" @update:value="loadList" />
        <n-select v-model:value="filterCreatorId" placeholder="前端GS" clearable filterable style="width: 170px" :options="creatorOptions" @update:value="loadList" />
        <n-select v-model:value="filterClaimerId" placeholder="后端GS" clearable filterable style="width: 170px" :options="claimerOptions" @update:value="loadList" />
        <n-button @click="loadList" :loading="loadingList">查询</n-button>
      </n-space>
    </div>

    <!-- 列表：列由默认视图配置 -->
    <n-data-table
      :columns="dynamicColumns"
      :data="players"
      :pagination="pagination"
      :bordered="false"
      :single-line="false"
      :loading="loadingList"
      :row-key="(row: any) => `${row.player_id}-${row.game_id}`"
      @update:page="(p: number) => { pagination.page = p; loadList() }"
      @update:page-size="(s: number) => { pagination.pageSize = s; pagination.page = 1; loadList() }"
      :row-props="rowProps"
    />

    <!-- 详情抽屉 -->
    <PlayerDrawer
      v-model:show="drawerShow"
      :player-id="drawerPlayerId"
      :game-id="drawerGameId"
    />

    <!-- P13 全字段强制编辑(admin only) -->
    <PlayerEditDrawer
      v-model:show="editShow"
      :lead-id="editLeadId"
      @saved="loadList"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, h, computed } from 'vue'
import { useRouter } from 'vue-router'
import { NDataTable, NButton, NSpace, NInput, NSelect, NTag, NTooltip, useMessage, type DataTableColumns } from 'naive-ui'
import { playerApi, gameApi, userApi, listViewApi, type PlayerSummary, type ListViewField } from '@/api/modules'
import { formatAmount, currencyLabel, currencyListLabel, loadCurrencies } from '@/utils/currency'
import { useUserStore } from '@/stores/user'
import PlayerDrawer from './PlayerDrawer.vue'
import PlayerEditDrawer from './PlayerEditDrawer.vue'

const userStore = useUserStore()
const message = useMessage()
const router = useRouter()

const players = ref<PlayerSummary[]>([])
const loadingList = ref(false)

const filterPlayerId = ref('')
const filterCountry = ref('')
const filterGameId = ref<number | null>(null)
const filterIsTarget = ref<string | null>(null)
const filterIsPaid = ref<string | null>(null)
const filterCreatorId = ref<number | null>(null)
const filterClaimerId = ref<number | null>(null)

const gameOptions = ref<{ label: string; value: number }[]>([])
const creatorOptions = ref<{ label: string; value: number }[]>([])
const claimerOptions = ref<{ label: string; value: number }[]>([])

const targetOptions = [
  { label: '目标', value: 'target' },
  { label: '非目标', value: 'not_target' }
]
const isPaidOptions = [
  { label: '已付费', value: 'true' },
  { label: '未付费', value: 'false' }
]

const pagination = ref({ page: 1, pageSize: 20, itemCount: 0, showSizePicker: true, pageSizes: [10, 20, 50, 100] })

const drawerShow = ref(false)
const drawerPlayerId = ref('')
const drawerGameId = ref(0)

// P13 强制编辑抽屉
const editShow = ref(false)
const editLeadId = ref<number | null>(null)

function openDrawer(row: PlayerSummary) {
  drawerPlayerId.value = row.player_id
  drawerGameId.value = row.game_id
  drawerShow.value = true
}

// naive-ui 的 n-data-table 没有 @row-click 这个 prop(2.45 里只有 :row-props),
// 点行打开详情必须走 rowProps 返回 tr 属性
function rowProps(row: PlayerSummary) {
  return {
    style: 'cursor: pointer',
    onClick: () => openDrawer(row)
  }
}

// 打开强制编辑:用该 player 的最新 lead(列表已返回 latest_lead_id)
function openEdit(row: PlayerSummary) {
  const leadId = (row as any).latest_lead_id
  if (!leadId) {
    message.warning('该玩家没有可编辑的 lead')
    return
  }
  editLeadId.value = leadId
  editShow.value = true
}

// ===== 视图配置加载 + 列动态构建 =====
const viewFields = ref<ListViewField[]>([])

async function loadDefaultView() {
  try {
    const resp: any = await listViewApi.getDefault('player')
    viewFields.value = (resp.data?.fields || []) as ListViewField[]
  } catch (e) {
    // 失败时给个空数组  列表为空,提示用户去配置中心设置
    viewFields.value = []
  }
}

// 列动态构建
const dynamicColumns = computed<DataTableColumns<PlayerSummary>>(() => {
  const cols: DataTableColumns<PlayerSummary> = viewFields.value.map((f) => ({
    title: f.label,
    key: f.code,
    width: f.width || undefined,
    align: (f.align as any) || 'left',
    render: renderCellFor(f)
  }))

  // P13 操作列(admin only)— 固定在最后
  if (userStore.isAdmin) {
    cols.push({
      title: '操作',
      key: '__actions',
      width: 110,
      fixed: 'right',
      align: 'center',
      render: (row: PlayerSummary) =>
        h(
          NTooltip,
          {},
          {
            default: () => 'P13 全字段强制编辑(绕过业务校验,写审计日志)',
            trigger: () =>
              h(
                NButton,
                { size: 'small', type: 'warning', secondary: true, onClick: (e: MouseEvent) => { e.stopPropagation(); openEdit(row) } },
                () => '编辑'
              )
          }
        )
    })
  }

  return cols
})

function renderCellFor(f: ListViewField) {
  const code = f.code
  const fmt = f.formatter || 'default'

  // extension.<key>
  if (code.startsWith('extension.')) {
    const key = code.substring('extension.'.length)
    return (row: PlayerSummary) => {
      const val = (row as any).extension?.[key]
      return val === undefined || val === null || val === '' ? '—' : String(val)
    }
  }

  return (row: PlayerSummary) => {
    const val = getRaw(row, code)
    if (val === undefined || val === null || val === '') return '—'
    return formatByFormatter(fmt, val, code, row)
  }
}

function getRaw(row: any, code: string): any {
  if (code in row) return row[code]
  // nested path 支持（虽然 player 不太需要）
  const parts = code.split('.')
  let cur: any = row
  for (const p of parts) {
    if (cur == null) return ''
    cur = cur[p]
  }
  return cur
}

function formatByFormatter(fmt: string, val: any, code: string, row: PlayerSummary): any {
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
    case 'currency_tag': {
      // 币种显示「名称(符号)」,如 人民币(¥) / 美元($);取不到注册表就退回 code
      return currencyLabel(val as string) || (val ? String(val) : '—')
    }
    case 'target_tag':
      return h(NTag, { size: 'small', type: val === 'target' ? 'success' : 'default' }, () => val === 'target' ? '目标' : '非目标')
    case 'paid_tag':
      return h(NTag, { size: 'small', type: val ? 'success' : 'default' }, () => val ? '已付' : '未付')
    case 'lead_status_tag':
      return h(NTag, { size: 'small' }, () => ({ pending: '等待对接', claimed: '已对接', archived: '已流失' }[val as string] || String(val)))
    case 'user_list': {
      // creator_names / claimer_names —— 后端给花名数组;老数据只有 id 时退化成"N 人"
      const list = (row as any)[code] as (string | number)[] | undefined
      if (!list || list.length === 0) return '—'
      const names = list.filter(v => typeof v === 'string')
      if (names.length === list.length) return names.join('、')
      return `${list.length} 人`
    }
    default:
      return String(val)
  }
}

// ===== 原有数据加载 =====
async function loadGames() {
  try {
    const r: any = await gameApi.list()
    const list = (r.data?.list || r.data || []) as any[]
    gameOptions.value = list.map((g: any) => ({ label: `${g.code} - ${g.name}`, value: g.id }))
  } catch (e) {}
}

// 前端GS / 后端GS 下拉：按角色拆成 A 部(拉新)与 B 部(认领)
async function loadUsers() {
  try {
    const r: any = await userApi.options()
    const list = (r.data?.list || r.data || []) as any[]
    const nameOf = (u: any) => u.real_name || u.username
    creatorOptions.value = list
      .filter((u: any) => u.role === 'admin' || String(u.role).startsWith('a_'))
      .map((u: any) => ({ label: `${nameOf(u)}（${roleLabelOf(u.role)}）`, value: u.id }))
    claimerOptions.value = list
      .filter((u: any) => u.role === 'admin' || String(u.role).startsWith('b_'))
      .map((u: any) => ({ label: `${nameOf(u)}（${roleLabelOf(u.role)}）`, value: u.id }))
  } catch (e) {}
}

function roleLabelOf(role: string) {
  const map: Record<string, string> = {
    admin: '管理员',
    a_manager: '前端主管',
    a_lead: '前端组长',
    a_staff: '前端员工',
    b_manager: '后端主管',
    b_lead: '后端组长',
    b_staff: '后端员工'
  }
  return map[role] || role
}

async function loadList() {
  loadingList.value = true
  try {
    const params: any = {
      page: pagination.value.page,
      page_size: pagination.value.pageSize
    }
    if (filterPlayerId.value.trim()) params.player_id = filterPlayerId.value.trim()
    if (filterCountry.value.trim()) params.country = filterCountry.value.trim()
    if (filterGameId.value !== null) params.game_id = filterGameId.value
    if (filterIsTarget.value) params.is_target = filterIsTarget.value
    if (filterIsPaid.value) params.is_paid = filterIsPaid.value
    if (filterCreatorId.value !== null) params.creator_id = filterCreatorId.value
    if (filterClaimerId.value !== null) params.claimed_by = filterClaimerId.value

    const r: any = await playerApi.list(params)
    players.value = r.data?.list || []
    pagination.value.itemCount = r.data?.total || 0
  } finally {
    loadingList.value = false
  }
}

// 配置中心改了列配置后,回到本页要能看到新列 —— 窗口重新获得焦点时重拉一次视图
function onWindowFocus() {
  loadDefaultView()
}

onMounted(async () => {
  window.addEventListener('focus', onWindowFocus)
  loadCurrencies()
  await loadDefaultView()
  loadGames()
  loadUsers()
  loadList()
})

onUnmounted(() => {
  window.removeEventListener('focus', onWindowFocus)
})

function goImport() {
  router.push('/players/import')
}

function goUploadTemplates() {
  router.push('/system/games?tab=player-upload')
}
</script>

<style scoped>
.page-header {
  display: flex;
  justify-content: flex-start;
  align-items: center;
  margin-bottom: 16px;
}
:deep(.num) {
  font-family: 'SF Mono', Consolas, monospace;
  font-size: 13px;
}
:deep(.game-tag) {
  background: #eff6ff;
  color: #1d4ed8;
  padding: 2px 8px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 600;
}
</style>