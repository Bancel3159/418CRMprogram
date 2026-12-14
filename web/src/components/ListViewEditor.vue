<template>
  <div class="list-view-editor">
    <!-- 头部：当前编辑的视图 + 保存 -->
    <div class="editor-header">
      <n-space align="center">
        <span class="hint">当前编排</span>
        <n-tag :type="view?.is_system ? 'success' : 'info'" size="large">
          {{ view?.name || '加载中...' }}
        </n-tag>
        <n-text v-if="view?.is_system" depth="3" style="font-size: 12px">
          (系统视图，可改字段；重命名请在左侧视图列表操作)
        </n-text>
      </n-space>
      <n-space>
        <n-tag v-if="dirty" type="warning" size="small">有未保存改动</n-tag>
        <n-tooltip>
          <template #trigger>
            <n-button @click="clearAllOverrides" :disabled="!view || submitting || overrideCount === 0">
              清除全部覆盖
            </n-button>
          </template>
          把所有列的自定义显示名/格式化恢复成「字段库」里的定义（改一处，全端生效）
        </n-tooltip>
        <n-button @click="reset" :disabled="!dirty || submitting">放弃改动</n-button>
        <n-button type="primary" @click="save" :disabled="!dirty || submitting" :loading="submitting">
          保存
        </n-button>
      </n-space>
    </div>

    <n-grid :cols="3" :x-gap="16" responsive="screen">
      <!-- 左侧：已配置字段（可拖排序）-->
      <n-gi span="2 m:2">
        <n-card size="small" :bordered="false" title="已配置字段（上下箭头调整顺序，可编辑显示名或移除）">
          <n-data-table
            :columns="configuredColumns"
            :data="configuredFields"
            :bordered="false"
            :single-line="false"
            size="small"
            :row-key="(r: any) => r.__key"
            :scroll-x="666"
          />
          <n-empty v-if="configuredFields.length === 0" description="尚未添加任何字段" />
        </n-card>
      </n-gi>

      <!-- 右侧：可用字段池（按来源分组） -->
      <n-gi span="1 m:1">
        <n-card size="small" :bordered="false" title="可用字段池（双击或点击 + 加入）">
          <n-input v-model:value="filterKeyword" placeholder="搜索 code / label..." clearable style="margin-bottom: 12px" />
          <div v-for="group in groupedAvailable" :key="group.group_key" class="group-block">
            <div class="group-title">{{ group.name }} ({{ group.items.length }})</div>
            <n-space size="small" wrap>
              <n-tag
                v-for="item in group.items"
                :key="item.code"
                :type="isConfigured(item.code) ? 'success' : 'default'"
                :bordered="!isConfigured(item.code)"
                style="cursor: pointer"
                @click="addField(item)"
                @dblclick="addField(item)"
              >
                + {{ item.label }} <span style="opacity: 0.6; font-size: 11px">({{ item.code }})</span>
              </n-tag>
            </n-space>
          </div>
          <n-empty v-if="groupedAvailable.length === 0" description="该 entity 暂无可用字段" />
        </n-card>
      </n-gi>
    </n-grid>

    <!-- 筛选条件 / 排序（P19 多维表格：视图不只是排列，还能筛行、排序） -->
    <n-grid :cols="2" :x-gap="16" responsive="screen">
      <n-gi span="1 m:1">
        <n-card size="small" :bordered="false" title="筛选条件（只看哪些行）">
          <div v-for="(f, i) in filterRules" :key="i" class="rule-row">
            <n-select
              v-model:value="f.code"
              :options="filterFieldOptions"
              placeholder="选字段"
              style="width: 170px"
              @update:value="onFilterFieldChange(i)"
            />
            <n-select
              v-model:value="f.operator"
              :options="operatorOptionsOf(f)"
              style="width: 120px"
            />
            <template v-if="needsValue(f)">
              <n-input
                v-if="fieldTypeOf(f.code) === 'text'"
                v-model:value="f.value"
                placeholder="值"
                style="width: 150px"
              />
              <n-input-number
                v-else-if="fieldTypeOf(f.code) === 'number'"
                v-model:value="f.value"
                placeholder="值"
                style="width: 130px"
              />
              <n-date-picker
                v-else-if="fieldTypeOf(f.code) === 'date'"
                v-model:formatted-value="f.value"
                value-format="yyyy-MM-dd"
                type="date"
                style="width: 150px"
              />
            </template>
            <n-button size="tiny" text type="error" @click="removeFilter(i)">移除</n-button>
          </div>
          <n-empty v-if="filterRules.length === 0" description="没有筛选条件（显示全部行）" />
          <n-button size="small" dashed block style="margin-top: 8px" @click="addFilter">
            添加条件
          </n-button>
          <n-text depth="3" style="font-size: 12px; display: block; margin-top: 8px">
            视图条件会与页面上的手动筛选同时生效（取交集）
          </n-text>
        </n-card>
      </n-gi>

      <n-gi span="1 m:1">
        <n-card size="small" :bordered="false" title="排序（按什么排）">
          <div v-for="(s, i) in sortRules" :key="i" class="rule-row">
            <n-select
              v-model:value="s.code"
              :options="filterFieldOptions"
              placeholder="选字段"
              style="width: 170px"
            />
            <n-select v-model:value="s.order" :options="sortOrderOptions" style="width: 110px" />
            <n-button size="tiny" text type="error" @click="removeSort(i)">移除</n-button>
          </div>
          <n-empty v-if="sortRules.length === 0" description="没有排序（按默认顺序）" />
          <n-button size="small" dashed block style="margin-top: 8px" @click="addSort">
            添加排序
          </n-button>
          <n-text depth="3" style="font-size: 12px; display: block; margin-top: 8px">
            多条排序按从上到下的优先级生效，第一条是主排序
          </n-text>
        </n-card>
      </n-gi>
    </n-grid>

    <!-- 编辑字段的 Popover -->
    <n-modal v-model:show="showEditModal" preset="card" title="编辑字段" style="width: 480px">
      <n-form v-if="editingField" :model="editingField" label-placement="left" label-width="90">
        <n-form-item label="字段库名">
          <n-text depth="3" style="font-size: 12px">{{ editingField.inheritedLabel }}</n-text>
        </n-form-item>
        <n-form-item label="自定义名">
          <n-input v-model:value="editingField.overrideLabel" placeholder="留空 = 继承字段库的名字" clearable />
        </n-form-item>
        <n-grid :cols="2" :x-gap="16">
          <n-gi>
            <n-form-item label="列宽 (px)">
              <n-input-number v-model:value="editingField.width" :min="40" :max="600" style="width: 100%" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="对齐">
              <n-select v-model:value="editingField.align" :options="alignOptions" />
            </n-form-item>
          </n-gi>
        </n-grid>
        <n-form-item label="格式化">
          <n-select v-model:value="editingField.overrideFormatter" :options="formatterOptionsFor(editingField.source)" />
        </n-form-item>
        <n-text depth="3" style="font-size: 12px">
          数据源：{{ sourceLabel(editingField.source) }} · code: {{ editingField.code }}
        </n-text>
        <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
          显示名与格式化留空时继承「字段库」的定义；想全局改名请到「配置中心 → 字段库」
        </n-text>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showEditModal = false">取消</n-button>
          <n-button type="primary" @click="confirmEdit">确定</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, h } from 'vue'
import { NButton, NSpace, NTag, NCard, NGrid, NGi, NInput, NSelect, NInputNumber, NDataTable, NForm, NFormItem, NModal, NEmpty, NText, NTooltip, NDatePicker, useMessage, type DataTableColumns } from 'naive-ui'
import {
  listViewApi,
  type ListView,
  type ListViewAvailableField,
  type ListViewEntityType,
  type ListViewFilterableField
} from '@/api/modules'

// 编辑器内部用的筛选规则
interface FilterRule {
  code: string
  operator: string
  value: any
}

// 编辑器内部用的字段结构
//
// 显示名分两态：
//   inheritedLabel —— 字段库（field_definitions）里的默认名
//   overrideLabel  —— 本视图的覆盖名，留空表示继承
// 保存时只提交覆盖值，后端 cleanViewFields 会把空值剔掉。
interface EditorField {
  code: string
  label: string
  inheritedLabel: string
  overrideLabel: string
  source: string
  formatter: string
  inheritedFormatter: string
  overrideFormatter: string
  width: number
  align: string
  has_override: boolean
  __key: string
}

const props = defineProps<{
  entityType: ListViewEntityType
  /** 同一 entity 下的具体视图名（不传取默认视图） */
  viewName?: string
  /** 直接按视图 ID 取（视图编排页用；传了优先） */
  viewId?: number
}>()

const emit = defineEmits<{
  (e: 'saved', view: ListView): void
}>()

const message = useMessage()
const view = ref<ListView | null>(null)
const originalFields = ref<EditorField[]>([])
const configuredFields = ref<EditorField[]>([])
const availableFields = ref<ListViewAvailableField[]>([])
const filterableFields = ref<ListViewFilterableField[]>([])
const filterRules = ref<FilterRule[]>([])
const sortRules = ref<{ code: string; order: 'asc' | 'desc' }[]>([])
const filterKeyword = ref('')
const submitting = ref(false)
const showEditModal = ref(false)
const editingField = ref<EditorField | null>(null)

const dirty = computed(
  () =>
    normalizeFields(configuredFields.value) !== normalizeFields(originalFields.value) ||
    normalizeRules(filterRules.value) !== normalizeRules(originalFilterRules.value) ||
    JSON.stringify(sortRules.value) !== JSON.stringify(originalSortRules.value)
)

// 原始值（用于判断是否改动）
const originalFilterRules = ref<FilterRule[]>([])
const originalSortRules = ref<{ code: string; order: 'asc' | 'desc' }[]>([])

// normalizeRules 归一化筛选规则用于比较
function normalizeRules(list: FilterRule[]) {
  return JSON.stringify(
    list.map((f) => ({ code: f.code, operator: f.operator, value: f.value ?? null }))
  )
}

// 覆盖数量（顶部按钮的启用依据）
const overrideCount = computed(
  () => configuredFields.value.filter((f) => f.overrideLabel !== '' || f.overrideFormatter !== '').length
)

// normalizeFields 归一化字段数组用于比较
//
// ⚠️ 不能直接 JSON.stringify 比对:后端存的是 jsonb,取回来 key 顺序会被
//    PG 重排(jsonb 按 key 长度+字典序),和前端构造的顺序不一致,
//    导致「保存成功后仍然显示有未保存改动」。
function normalizeFields(list: EditorField[]) {
  return JSON.stringify(
    list.map((f) => ({
      code: f.code,
      overrideLabel: f.overrideLabel,
      overrideFormatter: f.overrideFormatter,
      width: f.width ?? null,
      align: f.align || 'left'
    }))
  )
}

// 字段池里的默认显示名(code → 字段库里的名字)
const defaultLabelMap = computed<Record<string, string>>(() => {
  const map: Record<string, string> = {}
  for (const f of availableFields.value) {
    map[f.code] = f.label
  }
  return map
})

function defaultLabelOf(code: string) {
  return defaultLabelMap.value[code] || ''
}

// 清除全部覆盖 —— 全部恢复继承字段库
function clearAllOverrides() {
  let changed = 0
  for (const f of configuredFields.value) {
    if (f.overrideLabel !== '') {
      f.overrideLabel = ''
      changed++
    }
    if (f.overrideFormatter !== '') {
      f.overrideFormatter = ''
      changed++
    }
  }
  if (changed === 0) {
    message.info('当前没有自定义覆盖')
  } else {
    message.success(`已清除 ${changed} 处覆盖,记得点保存`)
  }
}

const alignOptions = [
  { label: '左对齐', value: 'left' },
  { label: '居中', value: 'center' },
  { label: '右对齐', value: 'right' }
]

// ============ 筛选条件 / 排序（P19）============

// 可选字段（后端按 entity 给出「能筛能排」的字段集合）
const filterFieldOptions = computed(() =>
  filterableFields.value.map((f) => ({
    label: f.label || f.code,
    value: f.code
  }))
)

// 各类型字段可用的条件
const OPERATOR_OPTIONS: Record<string, { label: string; value: string }[]> = {
  text: [
    { label: '包含', value: 'contains' },
    { label: '不包含', value: 'not_contains' },
    { label: '开头是', value: 'starts_with' },
    { label: '等于', value: 'eq' },
    { label: '不等于', value: 'ne' },
    { label: '为空', value: 'empty' },
    { label: '不为空', value: 'not_empty' }
  ],
  number: [
    { label: '等于', value: 'eq' },
    { label: '不等于', value: 'ne' },
    { label: '大于', value: 'gt' },
    { label: '大于等于', value: 'gte' },
    { label: '小于', value: 'lt' },
    { label: '小于等于', value: 'lte' },
    { label: '为空', value: 'empty' },
    { label: '不为空', value: 'not_empty' }
  ],
  date: [
    { label: '当天', value: 'on' },
    { label: '早于', value: 'before' },
    { label: '晚于', value: 'after' },
    { label: '为空', value: 'empty' },
    { label: '不为空', value: 'not_empty' }
  ],
  bool: [
    { label: '是', value: 'is_true' },
    { label: '否', value: 'is_false' }
  ]
}

const sortOrderOptions = [
  { label: '升序', value: 'asc' },
  { label: '降序', value: 'desc' }
]

function fieldTypeOf(code: string): string {
  return filterableFields.value.find((f) => f.code === code)?.type || 'text'
}

function operatorOptionsOf(f: FilterRule) {
  return OPERATOR_OPTIONS[fieldTypeOf(f.code)] || OPERATOR_OPTIONS.text
}

// 无需填值的条件（为空 / 不为空 / 是 / 否）
function needsValue(f: FilterRule) {
  return !['empty', 'not_empty', 'is_true', 'is_false'].includes(f.operator)
}

function addFilter() {
  filterRules.value.push({ code: '', operator: 'contains', value: null })
}

// 日期条件的值统一用 yyyy-MM-dd 字符串（后端按本地时区解析字符串）
// 历史视图里存的是时间戳（毫秒），加载时转一次，日期选择器才显示得出来
function normalizeFilterValue(code: string, value: any) {
  if (value === null || value === undefined) return null
  if (fieldTypeOf(code) !== 'date' || typeof value !== 'number') return value
  const d = new Date(value >= 1e11 ? value : value * 1000)
  if (isNaN(d.getTime())) return value
  const pad = (n: number) => (n < 10 ? `0${n}` : `${n}`)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

// 换了字段 → 条件类型跟着换（文本的「包含」对数字没意义）
function onFilterFieldChange(i: number) {
  const f = filterRules.value[i]
  if (!f) return
  const opts = OPERATOR_OPTIONS[fieldTypeOf(f.code)] || OPERATOR_OPTIONS.text
  if (!opts.some((o) => o.value === f.operator)) {
    f.operator = opts[0].value
  }
  f.value = null
}

function removeFilter(i: number) {
  filterRules.value.splice(i, 1)
}

function addSort() {
  sortRules.value.push({ code: '', order: 'desc' })
}

function removeSort(i: number) {
  sortRules.value.splice(i, 1)
}

// 不同 source 对应的 formatter 选项
const formatterMap: Record<string, { label: string; value: string }[]> = {
  default: [
    { label: '默认文本', value: 'default' },
    { label: '时间', value: 'datetime' },
    { label: '数字', value: 'number' },
    { label: '金额', value: 'money' }
  ],
  lead_basic: [
    { label: '默认文本', value: 'default' },
    { label: '时间', value: 'datetime' },
    { label: '数字', value: 'number' },
    { label: '是否目标', value: 'target_tag' },
    { label: '是否付费', value: 'paid_tag' },
    { label: '注册状态', value: 'lead_status_tag' }
  ],
  lead_aggregation: [
    { label: '数字', value: 'number' },
    { label: '用户列表', value: 'user_list' }
  ],
  lead_time: [
    { label: '时间', value: 'datetime' }
  ],
  follow_record: [
    { label: '默认文本', value: 'default' },
    { label: '时间', value: 'datetime' },
    { label: '数字', value: 'number' }
  ],
  order_summary: [
    { label: '数字', value: 'number' },
    { label: '金额', value: 'money' },
    { label: '时间', value: 'datetime' }
  ],
  order_core: [
    { label: '默认文本', value: 'default' },
    { label: '金额', value: 'money' },
    { label: '订单状态', value: 'order_status_tag' },
    { label: '来源', value: 'source_tag' },
    { label: '归属状态', value: 'attribution_tag' },
    { label: '是否首充', value: 'first_charge_tag' },
    { label: '数字', value: 'number' }
  ],
  order_time: [
    { label: '时间', value: 'datetime' }
  ],
  lead_joined: [
    { label: '默认文本', value: 'default' },
    { label: '是否目标', value: 'target_tag' }
  ],
  order_meta: [
    { label: '默认文本', value: 'default' }
  ],
  extension: [
    { label: '默认文本', value: 'default' },
    { label: '时间', value: 'date' },
    { label: '数字', value: 'number' }
  ],
  raw_payload: [
    { label: '默认文本', value: 'default' },
    { label: '时间', value: 'datetime' },
    { label: '数字', value: 'number' },
    { label: '金额', value: 'money' }
  ]
}

function formatterOptionsFor(source: string) {
  const opts = formatterMap[source] || formatterMap.default
  // 顶部加一个「继承字段库」
  return [{ label: '继承字段库', value: '' }, ...opts]
}

function sourceLabel(source: string) {
  const map: Record<string, string> = {
    lead_basic: '前端提交',
    player_info: '玩家信息',
    extra: '补充信息',
    lead_flow: '流转状态',
    lead_aggregation: '聚合',
    lead_time: '注册提交时间',
    follow_record: '后端跟进',
    order_summary: '订单聚合',
    order_core: '订单核心',
    order_time: '订单时间',
    lead_joined: '关联注册',
    order_meta: '元数据',
    extension: '自定义扩展',
    raw_payload: '数据回传原始'
  }
  return map[source] || source
}

// 排序用的上下箭头(内联 SVG,不用 emoji / 箭头字符)
const ChevronUp = () =>
  h('svg', {
    width: 14, height: 14, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
    'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round'
  }, [h('path', { d: 'M18 15l-6-6-6 6' })])

const ChevronDown = () =>
  h('svg', {
    width: 14, height: 14, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
    'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round'
  }, [h('path', { d: 'M6 9l6 6 6-6' })])

// 已配置列表的列
const configuredColumns = computed<DataTableColumns<EditorField>>(() => [
  {
    title: '顺序',
    key: '__sort',
    width: 84,
    render: (_r, idx) => h(NSpace, { size: 4 }, () => [
      h(
        NTooltip,
        {},
        {
          trigger: () => h(
            NButton,
            { size: 'tiny', disabled: idx === 0, onClick: () => move(idx, -1) },
            () => h(ChevronUp)
          ),
          default: () => '上移'
        }
      ),
      h(
        NTooltip,
        {},
        {
          trigger: () => h(
            NButton,
            { size: 'tiny', disabled: idx === configuredFields.value.length - 1, onClick: () => move(idx, 1) },
            () => h(ChevronDown)
          ),
          default: () => '下移'
        }
      )
    ])
  },
  {
    title: '显示名',
    key: 'label',
    width: 130,
    ellipsis: { tooltip: true },
    render: (r) =>
      h(NSpace, { size: 4, align: 'center' }, () => [
        h('span', null, r.label),
        r.overrideLabel !== '' ? h(NTag, { size: 'tiny', type: 'warning' }, () => '已覆盖') : null
      ])
  },
  {
    title: '字段库名',
    key: '__default',
    width: 96,
    ellipsis: { tooltip: true },
    render: (r) => r.inheritedLabel || '—'
  },
  { title: 'code', key: 'code', width: 148, ellipsis: { tooltip: true } },
  { title: '数据源', key: 'source', width: 84, render: (r) => h(NTag, { size: 'small', type: 'info' }, () => sourceLabel(r.source)) },
  { title: '列宽', key: 'width', width: 56, render: (r) => `${r.width}` },
  {
    title: '操作',
    key: 'actions',
    width: 116,
    fixed: 'right',
    render: (r, idx) => h(NSpace, { size: 6 }, () => [
      h(NButton, { size: 'tiny', type: 'primary', text: true, onClick: () => openEdit(r, idx) }, () => '编辑'),
      h(NButton, { size: 'tiny', type: 'error', text: true, onClick: () => remove(idx) }, () => '移除')
    ])
  }
])

// 按 group_name 分组的可用字段
const groupedAvailable = computed(() => {
  const kw = filterKeyword.value.trim().toLowerCase()
  const filtered = availableFields.value.filter((f) =>
    !kw || f.code.toLowerCase().includes(kw) || f.label.toLowerCase().includes(kw)
  )
  const groups: Record<string, { group_key: string; name: string; items: ListViewAvailableField[] }> = {}
  for (const f of filtered) {
    if (!groups[f.group_key]) {
      groups[f.group_key] = { group_key: f.group_key, name: f.group_name, items: [] }
    }
    groups[f.group_key].items.push(f)
  }
  return Object.values(groups)
})

function isConfigured(code: string) {
  return configuredFields.value.some((f) => f.code === code)
}

function addField(item: ListViewAvailableField) {
  if (isConfigured(item.code)) return
  configuredFields.value.push({
    code: item.code,
    label: item.label,
    inheritedLabel: item.label,
    overrideLabel: '',
    source: item.source,
    formatter: item.formatter || 'default',
    inheritedFormatter: item.formatter || 'default',
    overrideFormatter: '',
    width: defaultWidthFor(item.code),
    align: defaultAlignFor(item.code),
    has_override: false,
    __key: `k${Date.now()}_${configuredFields.value.length}`
  })
}

function defaultWidthFor(code: string) {
  if (code.includes('amount') || code === 'total_order_amount') return 110
  if (code.includes('time') || code.includes('at')) return 160
  if (code === 'player_id' || code.includes('username')) return 140
  if (code === 'order_no') return 200
  if (code === 'remark' || code.includes('content')) return 200
  return 100
}

function defaultAlignFor(code: string) {
  if (code.includes('amount') || code.includes('count')) return 'right'
  if (code === 'is_target' || code === 'is_paid' || code.includes('status') || code.includes('first_charge') || code === 'game_code') return 'center'
  return 'left'
}

function move(idx: number, delta: number) {
  const newIdx = idx + delta
  if (newIdx < 0 || newIdx >= configuredFields.value.length) return
  const tmp = configuredFields.value[idx]
  configuredFields.value[idx] = configuredFields.value[newIdx]
  configuredFields.value[newIdx] = tmp
}

function remove(idx: number) {
  configuredFields.value.splice(idx, 1)
}

function openEdit(field: EditorField, idx: number) {
  editingField.value = { ...field, __key: `${idx}` }
  showEditModal.value = true
}

function confirmEdit() {
  if (!editingField.value) return
  const idx = configuredFields.value.findIndex((f) => f.code === editingField.value!.code)
  if (idx >= 0) {
    const merged = { ...editingField.value }
    merged.label = merged.overrideLabel || merged.inheritedLabel
    merged.formatter = merged.overrideFormatter || merged.inheritedFormatter
    merged.has_override = merged.overrideLabel !== ''
    configuredFields.value[idx] = merged
  }
  showEditModal.value = false
  editingField.value = null
}

async function loadDefault() {
  try {
    // 传了 viewId 就按 ID 取（视图编排页选中的是具体视图，不一定是默认视图）
    const resp: any = props.viewId
      ? await listViewApi.get(props.viewId)
      : await listViewApi.getDefault(props.entityType, props.viewName)
    view.value = resp.data
    const fields = (resp.data?.fields || []) as any[]
    configuredFields.value = fields.map((f: any) => {
      const avail = availableFields.value.find((a) => a.code === f.code)
      const inheritedLabel = avail?.label || f.label
      const inheritedFormatter = avail?.formatter || f.formatter || 'default'
      return {
        code: f.code,
        label: f.label,
        inheritedLabel,
        overrideLabel: f.has_override ? f.label : '',
        source: f.source,
        formatter: f.formatter || 'default',
        inheritedFormatter,
        overrideFormatter: f.formatter && f.formatter !== inheritedFormatter ? f.formatter : '',
        width: f.width || 100,
        align: f.align || 'left',
        has_override: !!f.has_override,
        __key: `k${f.code}`
      }
    })
    originalFields.value = JSON.parse(JSON.stringify(configuredFields.value))
    // 筛选 / 排序规则（P19）
    filterRules.value = ((resp.data?.filters || []) as any[]).map((f) => ({
      code: f.code || '',
      operator: f.operator || 'contains',
      value: normalizeFilterValue(f.code || '', f.value ?? null)
    }))
    originalFilterRules.value = JSON.parse(JSON.stringify(filterRules.value))
    sortRules.value = ((resp.data?.sorts || []) as any[]).map((s) => ({
      code: s.code || '',
      order: s.order === 'asc' ? 'asc' : 'desc'
    }))
    originalSortRules.value = JSON.parse(JSON.stringify(sortRules.value))
  } catch (e: any) {
    message.error('加载默认视图失败：' + (e?.message || ''))
  }
}

async function loadAvailable() {
  try {
    const resp: any = await listViewApi.availableFields(props.entityType)
    availableFields.value = resp.data || []
  } catch (e: any) {
    message.error('加载字段池失败：' + (e?.message || ''))
  }
  // 可筛选 / 可排序的字段（与字段池不是一回事：多值名单没法用 SQL 表达）
  try {
    const resp: any = await listViewApi.filterableFields(props.entityType)
    filterableFields.value = resp.data || []
  } catch (e: any) {
    filterableFields.value = []
  }
}

async function save() {
  if (!view.value) return
  if (configuredFields.value.length === 0) {
    message.warning('至少保留一个字段')
    return
  }
  submitting.value = true
  try {
    const payload = {
      fields: configuredFields.value.map((f) => {
        const item: Record<string, any> = {
          code: f.code,
          width: f.width,
          align: f.align
        }
        // 只有真正覆盖时才提交 —— 空值后端会剔掉，等于继承字段库
        if (f.overrideLabel !== '') item.label = f.overrideLabel
        if (f.overrideFormatter !== '') item.formatter = f.overrideFormatter
        return item
      }),
      // 筛选 / 排序（P19）
      filters: filterRules.value
        .filter((f) => f.code && f.operator)
        .map((f) => ({ code: f.code, operator: f.operator, value: f.value })),
      sorts: sortRules.value
        .filter((s) => s.code)
        .map((s) => ({ code: s.code, order: s.order }))
    }
    const resp: any = await listViewApi.update(view.value.id, payload)
    view.value = resp.data
    originalFields.value = JSON.parse(JSON.stringify(configuredFields.value))
    originalFilterRules.value = JSON.parse(JSON.stringify(filterRules.value))
    originalSortRules.value = JSON.parse(JSON.stringify(sortRules.value))
    message.success('已保存')
    emit('saved', view.value as ListView)
  } catch (e: any) {
    message.error('保存失败：' + (e?.message || ''))
  } finally {
    submitting.value = false
  }
}

function reset() {
  configuredFields.value = JSON.parse(JSON.stringify(originalFields.value))
  filterRules.value = JSON.parse(JSON.stringify(originalFilterRules.value))
  sortRules.value = JSON.parse(JSON.stringify(originalSortRules.value))
}

onMounted(async () => {
  // 先拉字段池（默认显示名要用它），再拉视图
  await loadAvailable()
  await loadDefault()
})
</script>

<style scoped>
.list-view-editor {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.editor-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 12px;
  background: #f5f7fa;
  border-radius: 4px;
}
.hint {
  font-size: 12px;
  color: #999;
  margin-right: 4px;
}
.group-block {
  margin-bottom: 16px;
}
.rule-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 8px;
}
.group-title {
  font-size: 12px;
  color: #666;
  margin-bottom: 6px;
  font-weight: 600;
}
</style>
