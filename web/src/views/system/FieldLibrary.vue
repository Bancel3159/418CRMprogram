<template>
  <div class="field-library">
    <div class="toolbar">
      <n-radio-group v-model:value="mode" size="small">
        <n-radio-button value="concept">按字段概念</n-radio-button>
        <n-radio-button value="flat">按数据表</n-radio-button>
      </n-radio-group>
      <n-input
        v-model:value="keyword"
        placeholder="搜字段名 / 含义 / code"
        clearable
        style="width: 230px"
      />
      <n-space align="center">
        <n-button size="small" type="primary" @click="openCreate">新建扩展字段</n-button>
        <n-button size="small" :loading="restoring" @click="restoreDefaults">恢复出厂显示名</n-button>
      </n-space>
    </div>

    <div class="tip">
      <span class="tip-title">怎么用</span>
      点字段名直接改，改一次所有列表同步生效；「使用于」里的勾选就是这个字段在哪个列表显示，
      勾上等于显示，取消等于隐藏。
      <span v-if="mode === 'concept'" class="tip-sub">
        「按字段概念」把同一个东西在多张表里的取值合成一行 —— 比如「玩家 ID」在注册表 / 玩家表 / 订单表 / 后端表各有落点，这里只占一行。
      </span>
    </div>

    <n-data-table
      :columns="columns"
      :data="rows"
      :loading="loading"
      :bordered="false"
      :single-line="false"
      size="small"
      :row-key="(r: any) => r.key"
      :scroll-x="scrollX"
      :expandable="mode === 'concept' ? expandable : undefined"
    />
    <n-empty v-if="!loading && rows.length === 0" description="没有匹配的字段" />

    <!-- 高级设置：语义键 / 形态 / 分组 / 格式化 / 启用 / 备注 -->
    <n-modal v-model:show="showAdvanced" preset="card" title="字段高级设置" style="width: 520px">
      <n-form v-if="advancedRow" :model="advancedRow" label-placement="left" label-width="90">
        <n-form-item label="字段名">
          <n-text depth="3" style="font-size: 12px">
            {{ advancedRow.label }} —— 在表格里点字段名就能改
          </n-text>
        </n-form-item>
        <n-form-item label="语义键">
          <n-input v-model:value="advancedRow.canonical_key" placeholder="如 creator / player_country" />
          <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
            语义键相同且值形态相同的字段，是同一个东西在不同视角的取值路径，改显示名会一起同步
          </n-text>
        </n-form-item>
        <n-form-item label="值形态">
          <n-select v-model:value="advancedRow.value_shape" :options="shapeOptions" />
          <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
            单值 = 一条记录的一个值；多值 = 多次提交的名字列表；ID = 用户主键
          </n-text>
        </n-form-item>
        <n-grid :cols="2" :x-gap="16">
          <n-gi>
            <n-form-item label="分组">
              <n-input v-model:value="advancedRow.group_name" placeholder="如 前端提交" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="排序">
              <n-input-number v-model:value="advancedRow.sort" :min="0" style="width: 100%" />
            </n-form-item>
          </n-gi>
        </n-grid>
        <n-form-item label="格式化">
          <n-select v-model:value="advancedRow.formatter" :options="FORMATTERS" />
        </n-form-item>
        <n-form-item label="启用">
          <n-switch v-model:value="advancedRow.enabled" />
        </n-form-item>
        <n-form-item label="内部备注">
          <n-input v-model:value="advancedRow.remark" type="textarea" :rows="2" />
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showAdvanced = false">取消</n-button>
          <n-button type="primary" :loading="saving" @click="saveAdvanced">保存</n-button>
        </n-space>
      </template>
    </n-modal>

    <!-- 新建扩展字段 -->
    <n-modal v-model:show="showCreate" preset="card" title="新建扩展字段" style="width: 520px">
      <n-form :model="newField" label-placement="left" label-width="90">
        <n-form-item label="code" required>
          <n-input v-model:value="newField.code" placeholder="小写字母/数字/下划线，如 clan_tag" />
        </n-form-item>
        <n-form-item label="字段名" required>
          <n-input v-model:value="newField.label" placeholder="如 公会标签" />
        </n-form-item>
        <n-form-item label="字段含义">
          <n-input v-model:value="newField.description" placeholder="一句话说明这个字段装的是什么" />
        </n-form-item>
        <n-form-item label="类型">
          <n-select v-model:value="newField.data_type" :options="dataTypeOptions" />
        </n-form-item>
        <n-grid :cols="2" :x-gap="16">
          <n-gi>
            <n-form-item label="必填">
              <n-switch v-model:value="newField.required" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="排序">
              <n-input-number v-model:value="newField.sort" :min="0" style="width: 100%" />
            </n-form-item>
          </n-gi>
        </n-grid>
        <n-form-item label="参与表单">
          <n-switch v-model:value="newField.in_forms" />
        </n-form-item>
        <n-form-item label="占位提示">
          <n-input v-model:value="newField.placeholder" />
        </n-form-item>
        <n-form-item v-if="newField.data_type === 'select'" label="候选项">
          <n-input
            v-model:value="newField.optionsJson"
            type="textarea"
            :rows="3"
            placeholder='[{"label":"一队","value":"t1"}]'
          />
        </n-form-item>
        <n-form-item label="内部备注">
          <n-input v-model:value="newField.remark" type="textarea" :rows="2" />
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showCreate = false">取消</n-button>
          <n-button type="primary" :loading="creating" @click="createField">创建</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, h } from 'vue'
import {
  NButton, NSpace, NTag, NInput, NSelect, NDataTable, NModal, NForm, NFormItem,
  NInputNumber, NSwitch, NText, NTooltip, NGrid, NGi, NRadioGroup, NRadioButton,
  NCheckbox, useMessage, useDialog,
  type DataTableColumns
} from 'naive-ui'
import { fieldApi, listViewApi, type FieldDefinition, type ListView } from '@/api/modules'
import { FORMATTERS } from '@/utils/formatters'
import { entityLabel, viewFriendlyName } from '@/utils/viewNames'

const message = useMessage()
const dialog = useDialog()

// ==================== 状态 ====================

const fields = ref<FieldDefinition[]>([])
const views = ref<ListView[]>([])
const loading = ref(false)
const keyword = ref('')
const restoring = ref(false)
const saving = ref(false)
const creating = ref(false)

// mode：concept = 按字段概念（同一东西合并成一行）/ flat = 按数据表平铺
const mode = ref<'concept' | 'flat'>('concept')

// 就地编辑中的单元格：{ key, field, value }
const editCell = ref<{ key: string; field: 'label' | 'description'; value: string } | null>(null)

// 高级设置弹窗
const showAdvanced = ref(false)
const advancedRow = ref<any>(null)

// 新建扩展字段弹窗
const showCreate = ref(false)
const newField = ref<any>({
  code: '',
  label: '',
  description: '',
  data_type: 'text',
  required: false,
  sort: 0,
  in_forms: true,
  enabled: true,
  placeholder: '',
  remark: '',
  optionsJson: ''
})

// ==================== 常量 ====================

const ENTITY_ORDER = ['lead', 'player', 'follow_player', 'order']

// 视图在「使用于」列里的排列顺序：注册 → 玩家 → 订单 → 后端
const VIEW_SORT = ['lead', 'player', 'order', 'follow_player']

const sortedViews = computed(() => {
  return [...views.value].sort((a, b) => {
    const d = VIEW_SORT.indexOf(a.entity_type) - VIEW_SORT.indexOf(b.entity_type)
    if (d !== 0) return d
    if (a.is_default !== b.is_default) return a.is_default ? -1 : 1
    return a.id - b.id
  })
})

const shapeOptions = [
  { label: '单值', value: 'single' },
  { label: '多值列表', value: 'multi' },
  { label: '用户 ID', value: 'id' }
]

const dataTypeOptions = [
  { label: '单行文本', value: 'text' },
  { label: '多行文本', value: 'textarea' },
  { label: '数字', value: 'number' },
  { label: '日期', value: 'date' },
  { label: '日期时间', value: 'datetime' },
  { label: '下拉', value: 'select' },
  { label: '是/否', value: 'bool' },
  { label: '文件上传', value: 'upload' }
]

const dataTypeLabel = (t: string) => {
  const map: Record<string, string> = {
    text: '单行文本',
    textarea: '多行文本',
    number: '数字',
    date: '日期',
    datetime: '日期时间',
    select: '下拉',
    bool: '是/否',
    upload: '文件上传'
  }
  return map[t] || t
}

const storageLabel = (s: string) => {
  if (s === 'column') return '实体列'
  if (s === 'jsonb') return '扩展字段'
  if (s === 'derived') return '聚合计算'
  return s
}

const shapeLabel = (s: string) => {
  if (s === 'multi') return '多值'
  if (s === 'id') return 'ID'
  return '单值'
}

// 分组展示顺序
const GROUP_ORDER = [
  '前端提交', '玩家信息', '补充信息', '流转状态', '时间',
  '聚合', '后端跟进', '订单核心', '订单聚合', '关联注册', '元数据'
]
const groupOrderIndex = (name: string) => {
  const i = GROUP_ORDER.indexOf(name)
  return i < 0 ? 99 : i
}

// ==================== 行模型 ====================

interface Row {
  key: string
  label: string
  description: string
  entities: string[]
  members: FieldDefinition[]
  canonicalKey: string
  valueShape: string
  dataType: string
  storage: string
  builtin: boolean
  enabled: boolean
  isExtension: boolean
}

// 同义组键 = 语义键 + 值形态
//
// ⚠️ 语义键相同但值形态不同（ID vs 名字 vs 多值列表）是不同的东西，
// 必须分开成组，否则改一个显示名会波及形态完全不同的字段。
const groupKeyOf = (f: Pick<FieldDefinition, 'canonical_key' | 'value_shape'>) =>
  f.canonical_key ? `${f.canonical_key}::${f.value_shape || 'single'}` : ''

function primaryMember(members: FieldDefinition[]) {
  for (const e of ENTITY_ORDER) {
    const m = members.find((x) => x.entity === e)
    if (m) return m
  }
  return members[0]
}

const conceptRows = computed<Row[]>(() => {
  const map = new Map<string, FieldDefinition[]>()
  for (const f of fields.value) {
    const key = groupKeyOf(f) || `ext:${f.entity}:${f.code}`
    if (!map.has(key)) map.set(key, [])
    map.get(key)!.push(f)
  }
  const out: Row[] = []
  for (const [key, members] of map) {
    const p = primaryMember(members)
    out.push({
      key,
      label: p.label,
      description: p.description || '',
      entities: members.map((m) => m.entity).sort(
        (a, b) => ENTITY_ORDER.indexOf(a) - ENTITY_ORDER.indexOf(b)
      ),
      members,
      canonicalKey: p.canonical_key,
      valueShape: p.value_shape,
      dataType: p.data_type,
      storage: p.storage,
      builtin: members.every((m) => m.builtin),
      enabled: members.every((m) => m.enabled),
      isExtension: members.some((m) => m.storage === 'jsonb')
    })
  }
  return out.sort((a, b) => {
    const pa = primaryMember(a.members)
    const pb = primaryMember(b.members)
    const d = groupOrderIndex(pa.group_name || '') - groupOrderIndex(pb.group_name || '')
    if (d !== 0) return d
    if ((pa.sort || 0) !== (pb.sort || 0)) return (pa.sort || 0) - (pb.sort || 0)
    return a.label.localeCompare(b.label, 'zh-CN')
  })
})

const flatRows = computed<Row[]>(() => {
  return fields.value.map((f) => ({
    key: `${f.entity}::${f.code}`,
    label: f.label,
    description: f.description || '',
    entities: [f.entity],
    members: [f],
    canonicalKey: f.canonical_key,
    valueShape: f.value_shape,
    dataType: f.data_type,
    storage: f.storage,
    builtin: f.builtin,
    enabled: f.enabled,
    isExtension: f.storage === 'jsonb'
  }))
})

const rows = computed<Row[]>(() => {
  const base = mode.value === 'concept' ? conceptRows.value : flatRows.value
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return base
  return base.filter((r) => {
    if (r.label.toLowerCase().includes(kw)) return true
    if ((r.description || '').toLowerCase().includes(kw)) return true
    return r.members.some((m) => m.code.toLowerCase().includes(kw))
  })
})

const scrollX = computed(() => (mode.value === 'concept' ? 1010 : 1390))

// ==================== 数据加载 ====================

async function load() {
  loading.value = true
  try {
    const [f, v]: any[] = await Promise.all([fieldApi.list(), listViewApi.list()])
    fields.value = f.data || []
    views.value = v.data || []
  } catch (e: any) {
    message.error('加载字段库失败：' + (e?.message || ''))
  } finally {
    loading.value = false
  }
}

// ==================== 就地改名 / 改说明 ====================

function startEdit(row: Row, field: 'label' | 'description') {
  editCell.value = {
    key: row.key,
    field,
    value: field === 'label' ? row.label : (row.description || '')
  }
}

async function saveCell(row: Row) {
  const cell = editCell.value
  if (!cell || cell.key !== row.key) return
  editCell.value = null
  const value = cell.value.trim()

  if (cell.field === 'label') {
    if (!value) {
      message.warning('字段名不能为空')
      return
    }
    if (value === row.label) return
    try {
      // sync_canonical = 同义组一起改 —— 改一次所有列表同步生效
      const resp: any = await fieldApi.update(row.members[0].id, {
        label: value,
        sync_canonical: true
      })
      const synced = resp.data?.synced || 0
      message.success(synced > 0 ? `已改名为「${value}」，同时更新了 ${synced} 处同名字段` : `已改名为「${value}」`)
      await load()
    } catch (e: any) {
      message.error('改名失败：' + (e?.message || ''))
      await load()
    }
    return
  }

  // 说明
  try {
    await fieldApi.update(row.members[0].id, {
      description: value,
      sync_canonical: true
    })
    message.success('已保存说明')
    await load()
  } catch (e: any) {
    message.error('保存失败：' + (e?.message || ''))
    await load()
  }
}

// ==================== 使用于（行内勾选） ====================

// 该字段在某个视图里的落点成员；返回 null 表示这个数据表没有这个字段
function memberForView(row: Row, v: ListView): FieldDefinition | null {
  if (row.isExtension) return row.members[0] || null
  return row.members.find((m) => m.entity === v.entity_type) || null
}

function viewCodeOf(m: FieldDefinition) {
  return m.storage === 'jsonb' ? 'extension.' + m.code : m.code
}

// true = 已在列表里 / false = 没在列表里 / null = 该列表没有这个字段
function inView(row: Row, v: ListView): boolean | null {
  const m = memberForView(row, v)
  if (!m) return null
  const code = viewCodeOf(m)
  return (v.fields || []).some((x: any) => x.code === code)
}

function defaultWidthFor(code: string) {
  if (code.includes('amount') || code === 'total_order_amount') return 110
  if (code.includes('time') || code.includes('at')) return 160
  if (code === 'player_id' || code.includes('username')) return 140
  if (code === 'order_no') return 200
  if (code === 'remark' || code.includes('content')) return 200
  return 100
}

const busyKey = ref('')

async function toggleView(row: Row, v: ListView) {
  const m = memberForView(row, v)
  if (!m) return
  const code = viewCodeOf(m)
  const cur = (v.fields || []) as any[]
  const has = cur.some((x) => x.code === code)
  const next = has
    ? cur.filter((x) => x.code !== code)
    : [...cur, { code, width: defaultWidthFor(code), align: 'left' }]
  busyKey.value = `${row.key}|${v.id}`
  try {
    await listViewApi.update(v.id, { fields: next })
    v.fields = next
    message.success(has ? `已从「${viewFriendlyName(v)}」隐藏` : `已在「${viewFriendlyName(v)}」显示`)
  } catch (e: any) {
    message.error('操作失败：' + (e?.message || ''))
  } finally {
    busyKey.value = ''
  }
}

// ==================== 高级设置 ====================

function openAdvanced(row: Row) {
  const p = row.members[0]
  advancedRow.value = {
    ...p,
    label: row.label,
    description: row.description,
    canonical_key: row.canonicalKey,
    value_shape: row.valueShape
  }
  showAdvanced.value = true
}

async function saveAdvanced() {
  const a = advancedRow.value
  if (!a) return
  saving.value = true
  try {
    await fieldApi.update(a.id, {
      canonical_key: a.canonical_key,
      value_shape: a.value_shape,
      group_name: a.group_name,
      formatter: a.formatter,
      enabled: a.enabled,
      sort: a.sort,
      remark: a.remark
    })
    message.success('已保存')
    showAdvanced.value = false
    await load()
  } catch (e: any) {
    message.error('保存失败：' + (e?.message || ''))
  } finally {
    saving.value = false
  }
}

async function toggleEnabled(row: Row, enabled: boolean) {
  try {
    await fieldApi.update(row.members[0].id, { enabled })
    await load()
  } catch (e: any) {
    message.error('操作失败：' + (e?.message || ''))
  }
}

async function removeField(row: Row) {
  dialog.warning({
    title: '删除扩展字段',
    content: `确定删除「${row.label}」吗？该字段的数据不可恢复。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await fieldApi.remove(row.members[0].id)
        message.success('已删除')
        await load()
      } catch (e: any) {
        message.error('删除失败：' + (e?.message || ''))
      }
    }
  })
}

async function restoreDefaults() {
  restoring.value = true
  try {
    const resp: any = await fieldApi.restoreDefaultLabels()
    message.success(`已恢复 ${resp.data?.restored || 0} 个字段的出厂显示名`)
    await load()
  } catch (e: any) {
    message.error('恢复失败：' + (e?.message || ''))
  } finally {
    restoring.value = false
  }
}

// ==================== 新建扩展字段 ====================

function openCreate() {
  newField.value = {
    code: '',
    label: '',
    description: '',
    data_type: 'text',
    required: false,
    sort: 0,
    in_forms: true,
    enabled: true,
    placeholder: '',
    remark: '',
    optionsJson: ''
  }
  showCreate.value = true
}

async function createField() {
  const f = newField.value
  if (!f.code || !f.label) {
    message.warning('code 与字段名必填')
    return
  }
  let options: any[] = []
  if (f.data_type === 'select' && f.optionsJson && f.optionsJson.trim()) {
    try {
      options = JSON.parse(f.optionsJson)
      if (!Array.isArray(options)) throw new Error('not array')
    } catch {
      message.warning('候选项必须是 JSON 数组')
      return
    }
  }
  creating.value = true
  try {
    await fieldApi.create({
      code: f.code,
      label: f.label,
      description: f.description,
      entity: 'lead',
      data_type: f.data_type,
      required: f.required,
      sort: f.sort,
      in_forms: f.in_forms,
      enabled: f.enabled,
      placeholder: f.placeholder,
      remark: f.remark,
      options,
      storage: 'jsonb'
    })
    message.success('已创建')
    showCreate.value = false
    await load()
  } catch (e: any) {
    message.error('创建失败：' + (e?.message || ''))
  } finally {
    creating.value = false
  }
}

// ==================== 表格列 ====================

// 可就地编辑的单元格
function editableCell(row: Row, field: 'label' | 'description', display: any) {
  const editing = editCell.value && editCell.value.key === row.key && editCell.value.field === field
  if (editing) {
    return h(NInput, {
      size: 'small',
      value: editCell.value!.value,
      autofocus: true,
      'onUpdate:value': (v: string) => {
        if (editCell.value) editCell.value.value = v
      },
      onKeyup: (e: KeyboardEvent) => {
        if (e.key === 'Enter') saveCell(row)
        if (e.key === 'Escape') editCell.value = null
      },
      onBlur: () => saveCell(row)
    })
  }
  return h('span', { class: 'editable-cell', onClick: () => startEdit(row, field) }, display)
}

const columns = computed<DataTableColumns<Row>>(() => {
  const cols: any[] = [
    {
      title: '字段名',
      key: 'label',
      width: 132,
      render: (r: Row) =>
        h(NSpace, { size: 4, align: 'center' }, () => [
          editableCell(r, 'label', r.label),
          r.members.length > 1
            ? h(NTooltip, {}, {
                trigger: () =>
                  h(NTag, { size: 'tiny', type: 'primary', bordered: false }, () => `${r.members.length} 处`),
                default: () => '同一个东西在多张表里的取值，改名会一起同步'
              })
            : null,
          r.isExtension ? h(NTag, { size: 'tiny', type: 'info', bordered: false }, () => '扩展') : null
        ])
    },
    {
      title: '字段含义',
      key: 'description',
      width: 252,
      render: (r: Row) =>
        editableCell(
          r,
          'description',
          r.description
            ? h('span', { class: 'desc-text' }, r.description)
            : h('span', { class: 'desc-empty' }, '点这里补一句说明')
        )
    },
    {
      title: '在哪些数据表',
      key: 'entities',
      width: 140,
      render: (r: Row) =>
        h(
          NTooltip,
          {},
          {
            trigger: () =>
              h(NSpace, { size: 4, wrap: true }, () =>
                r.entities.map((e) => h(NTag, { size: 'small', type: 'info', bordered: false }, () => entityLabel(e)))
              ),
            default: () =>
              r.members.map((m) => `${entityLabel(m.entity)} → ${m.code}`).join('\n')
          }
        )
    },
    {
      title: '使用于',
      key: 'usage',
      width: 340,
      render: (r: Row) => {
        const usable = sortedViews.value.filter((v) => inView(r, v) !== null)
        if (usable.length === 0) {
          return h('span', { class: 'desc-empty' }, '暂无可用列表')
        }
        return h(NSpace, { size: 12, wrap: true }, () =>
          usable.map((v) => {
            const state = inView(r, v)
            const busy = busyKey.value === `${r.key}|${v.id}`
            return h(
              NCheckbox,
              {
                size: 'small',
                checked: state === true,
                loading: busy,
                'onUpdate:checked': () => toggleView(r, v)
              },
              { default: () => viewFriendlyName(v) }
            )
          })
        )
      }
    }
  ]

  if (mode.value === 'flat') {
    cols.splice(3, 0,
      { title: 'code', key: 'code', width: 150, ellipsis: { tooltip: true },
        render: (r: Row) => r.members[0].code },
      { title: '类型', key: 'data_type', width: 80, render: (r: Row) => dataTypeLabel(r.dataType) },
      { title: '值形态', key: 'value_shape', width: 74,
        render: (r: Row) => shapeLabel(r.valueShape) },
      { title: '存储', key: 'storage', width: 78,
        render: (r: Row) => storageLabel(r.storage) }
    )
  }

  cols.push({
    title: '启用',
    key: 'enabled',
    width: 52,
    render: (r: Row) =>
      h(NSwitch, {
        size: 'small',
        value: r.enabled,
        'onUpdate:value': (v: boolean) => toggleEnabled(r, v)
      })
  })

  cols.push({
    title: '',
    key: 'actions',
    width: 78,
    render: (r: Row) =>
      h(NSpace, { size: 6 }, () => [
        h(NButton, { size: 'tiny', text: true, onClick: () => openAdvanced(r) }, () => '高级'),
        r.builtin
          ? null
          : h(NButton, { size: 'tiny', type: 'error', text: true, onClick: () => removeField(r) }, () => '删除')
      ])
  })

  return cols as DataTableColumns<Row>
})

// 展开行：这个字段在各数据表的具体落点
const expandable = {
  rowKey: (r: Row) => r.key,
  renderExpand: (r: Row) =>
    h('div', { class: 'expand-box' }, [
      h('div', { class: 'expand-title' }, '这个字段在各数据表里的落点'),
      h(
        'table',
        { class: 'expand-table' },
        [
          h(
            'thead',
            null,
            h(
              'tr',
              null,
              [
                h('th', null, '数据表'),
                h('th', null, '字段标识'),
                h('th', null, '存储'),
                h('th', null, '类型'),
                h('th', null, '字段名'),
                h('th', null, '字段含义')
              ]
            )
          ),
          h(
            'tbody',
            null,
            r.members.map((m) =>
              h(
                'tr',
                null,
                [
                  h('td', null, entityLabel(m.entity)),
                  h('td', null, h('code', null, m.code)),
                  h('td', null, storageLabel(m.storage)),
                  h('td', null, dataTypeLabel(m.data_type)),
                  h('td', null, m.label),
                  h('td', null, m.description || '—')
                ]
              )
            )
          )
        ]
      )
    ])
}

onMounted(load)
</script>

<style scoped>
.field-library {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.tip {
  font-size: 12px;
  color: #666;
  background: #f7f9fc;
  border: 1px solid #e8ecf3;
  border-radius: 6px;
  padding: 8px 12px;
  line-height: 1.7;
}
.tip-title {
  font-weight: 600;
  color: #333;
  margin-right: 8px;
}
.tip-sub {
  display: block;
  color: #888;
}
.editable-cell {
  cursor: text;
  border-bottom: 1px dashed transparent;
  padding: 1px 2px;
  border-radius: 3px;
}
.editable-cell:hover {
  border-bottom-color: #b8c4d9;
  background: #f5f8fc;
}
.desc-text {
  color: #555;
}
.desc-empty {
  color: #bbb;
  font-size: 12px;
}
.expand-box {
  padding: 10px 14px 14px;
  background: #fafbfd;
}
.expand-title {
  font-size: 12px;
  color: #888;
  margin-bottom: 8px;
}
.expand-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
.expand-table th {
  text-align: left;
  color: #888;
  font-weight: 500;
  padding: 4px 8px;
  border-bottom: 1px solid #e8ecf3;
  white-space: nowrap;
}
.expand-table td {
  padding: 5px 8px;
  border-bottom: 1px solid #f0f2f6;
  color: #555;
}
.expand-table code {
  color: #7a869a;
  background: #f2f4f8;
  padding: 1px 5px;
  border-radius: 3px;
}
</style>
