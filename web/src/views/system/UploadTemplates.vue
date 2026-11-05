<template>
  <div>
    <div class="page-header">
      <n-space>
        <n-tag type="info" size="small">按游戏隔离</n-tag>
        <n-button type="primary" @click="openCreate">新增模板</n-button>
      </n-space>
    </div>

    <n-card size="small" style="margin-bottom: 12px">
      <n-space>
        <n-select v-model:value="filterGameId" :options="gameOptions" placeholder="按游戏筛选" clearable style="width: 200px" @update:value="loadList" />
        <n-button quaternary @click="resetFilter">重置</n-button>
      </n-space>
    </n-card>

    <n-data-table :columns="columns" :data="templates" :loading="loading" :bordered="false" />

    <n-modal v-model:show="showForm" preset="card" :title="editing.id ? '编辑模板' : '新增模板'" style="width: 960px">
      <n-form :model="editing" label-placement="left" label-width="120">
        <n-grid :cols="2" :x-gap="16">
          <n-gi>
            <n-form-item label="模板名" required><n-input v-model:value="editing.name" /></n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="所属游戏" required>
              <n-select v-model:value="editing.game_id" :options="gameOptions" placeholder="选择游戏" :disabled="!!editing.id" />
            </n-form-item>
          </n-gi>
        </n-grid>

        <!-- 字段映射 -->
        <n-divider>字段映射</n-divider>
        <n-alert type="info" :show-icon="false" style="margin-bottom: 12px">
          <div>
            下面列出的是系统中关于<strong>{{ entityLabel }}</strong>的<strong>全部字段</strong>。
            「核心」字段可以从上传文件映射(选文件里的列名),「关联 / 系统」字段由系统自动生成,不需要映射。
          </div>
          <div style="margin-top: 4px">
            必填字段:<strong>{{ requiredKeys.join(' / ') }}</strong>
          </div>
        </n-alert>

        <n-space vertical size="small" style="margin-bottom: 12px">
          <n-space align="center">
            <n-upload :default-upload="false" :max="1" accept=".csv,.xlsx,.xls" @change="onHeaderFile">
              <n-button size="small">读取文件列名</n-button>
            </n-upload>
            <n-text v-if="fileColumns.length" depth="3" style="font-size: 12px">
              已读取 {{ fileColumns.length }} 列:{{ fileColumns.join('、') }}
            </n-text>
            <n-text v-else depth="3" style="font-size: 12px">
              还没读取文件列名 —— 可以直接手动填写列名
            </n-text>
          </n-space>
        </n-space>

        <n-data-table
          :columns="mappingColumns"
          :data="systemFields"
          :bordered="false"
          :single-line="false"
          size="small"
          :pagination="false"
          :row-key="(r: any) => r.key"
          :max-height="420"
        />

        <!-- 状态映射(仅订单模板) -->
        <template v-if="entityType === 'order'">
          <n-divider>状态映射(原始值  系统状态)</n-divider>
          <n-grid :cols="2" :x-gap="16" :y-gap="8">
            <n-gi>
              <n-form-item label="已支付  paid">
                <n-input v-model:value="editing.status_mapping['已支付']" placeholder="如 已支付" />
              </n-form-item>
            </n-gi>
            <n-gi>
              <n-form-item label="已退款  refunded">
                <n-input v-model:value="editing.status_mapping['已退款']" placeholder="如 已退款" />
              </n-form-item>
            </n-gi>
            <n-gi>
              <n-form-item label="待支付  pending">
                <n-input v-model:value="editing.status_mapping['待支付']" placeholder="如 待支付" />
              </n-form-item>
            </n-gi>
            <n-gi>
              <n-form-item label="已取消  cancelled">
                <n-input v-model:value="editing.status_mapping['已取消']" placeholder="如 已取消" />
              </n-form-item>
            </n-gi>
          </n-grid>

          <n-grid :cols="2" :x-gap="16">
            <n-gi>
              <n-form-item label="时间格式">
                <n-input v-model:value="editing.time_format" placeholder="2006-01-02 15:04:05" />
              </n-form-item>
            </n-gi>
            <n-gi>
              <n-form-item label="默认币种">
                <n-select
                  v-model:value="editing.currency"
                  :options="currencyOptions"
                  placeholder="文件里没有币种列时使用"
                  clearable
                  filterable
                  tag
                />
              </n-form-item>
            </n-gi>
          </n-grid>
        </template>

        <n-form-item label="备注"><n-input v-model:value="editing.remark" type="textarea" :rows="2" /></n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showForm = false">取消</n-button>
          <n-button type="primary" :loading="submitting" @click="handleSubmit">保存</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, h, onMounted, computed } from 'vue'
import { NCard, NDataTable, NButton, NSpace, NTag, NModal, NForm, NFormItem, NInput, NSelect, NGrid, NGi, NDivider, NAlert, NUpload, NText, useMessage, type DataTableColumns, type UploadFileInfo } from 'naive-ui'
import { uploadTemplateApi, gameApi, currencyApi, type UploadTemplate, type Game, type Currency } from '@/api/modules'

const props = withDefaults(defineProps<{ entityType?: 'order' | 'player' }>(), {
  entityType: 'order'
})

const message = useMessage()
const templates = ref<UploadTemplate[]>([])
const loading = ref(false)
const showForm = ref(false)
const submitting = ref(false)
const filterGameId = ref<number | null>(null)
const gameOptions = ref<{ label: string; value: number }[]>([])
const currencyOptions = ref<{ label: string; value: string }[]>([])
const systemFields = ref<any[]>([])
const fileColumns = ref<string[]>([])

const entityLabel = computed(() => (props.entityType === 'player' ? '玩家(注册)' : '订单'))

interface SystemField {
  key: string
  label: string
  group: string
  type: string
  required: boolean
  mappable: boolean
  remark?: string
}

const requiredKeys = computed(() => systemFields.value.filter((f: SystemField) => f.required).map((f: SystemField) => f.key))

const editing = ref<any>(newTemplate())

function newTemplate() {
  return {
    id: null,
    name: '',
    game_id: null,
    entity_type: props.entityType,
    column_mappings: {} as Record<string, string>,
    time_format: '2006-01-02 15:04:05',
    status_mapping: {} as Record<string, string>,
    currency: '',
    remark: ''
  }
}

const columns: DataTableColumns<UploadTemplate> = [
  { title: 'ID', key: 'id', width: 60 },
  { title: '名称', key: 'name' },
  { title: '游戏', key: 'game', width: 120, render: (r) => r.game ? `${r.game.code} - ${r.game.name}` : '-' },
  { title: '币种', key: 'currency', width: 90, render: (r) => r.currency || '-' },
  {
    title: '字段映射', key: 'column_mappings', width: 240, ellipsis: { tooltip: true },
    render: (r) => {
      const keys = Object.keys(r.column_mappings || {})
      const mapped = keys.filter(k => r.column_mappings[k]).length
      const need = requiredKeys.value.length || (props.entityType === 'player' ? 3 : 4)
      return h(NTag, { type: mapped >= need ? 'success' : 'warning', size: 'small' }, () => `${mapped} 项已映射`)
    }
  },
  { title: '备注', key: 'remark', ellipsis: { tooltip: true } },
  {
    title: '操作', key: 'actions', width: 160,
    render: (r) => h(NSpace, {}, () => [
      h(NButton, { size: 'small', text: true, type: 'primary', onClick: () => openEdit(r) }, () => '编辑'),
      h(NButton, { size: 'small', text: true, type: 'error', onClick: () => handleDelete(r) }, () => '删除')
    ])
  }
]

// 字段映射表:最后一列是「上传文件列名」
const mappingColumns = computed<DataTableColumns<SystemField>>(() => [
  { title: '系统字段', key: 'key', width: 170 },
  { title: '名称', key: 'label', width: 110 },
  { title: '分组', key: 'group', width: 70, render: (r) => h(NTag, { size: 'small', type: 'info' }, () => r.group) },
  {
    title: '必填',
    key: 'required',
    width: 60,
    render: (r) => r.required ? h(NTag, { size: 'small', type: 'error' }, () => '必填') : '—'
  },
  {
    title: '上传文件列名',
    key: '__mapping',
    width: 260,
    render: (r) => {
      if (!r.mappable) {
        return h(NText, { depth: 3 }, { default: () => '系统自动生成' })
      }
      return h(NSelect, {
        value: editing.value.column_mappings[r.key] || null,
        options: fileColumns.value.map(c => ({ label: c, value: c })),
        placeholder: r.required ? '必填:选择或输入文件列名' : '可不映射',
        filterable: true,
        tag: true,
        clearable: true,
        size: 'small',
        'onUpdate:value': (v: string | null) => {
          if (v === null || v === '') {
            delete editing.value.column_mappings[r.key]
          } else {
            editing.value.column_mappings[r.key] = v
          }
        }
      })
    }
  },
  {
    title: '说明',
    key: 'remark',
    width: 180,
    ellipsis: { tooltip: true },
    render: (r) => r.remark || '—'
  }
])

async function loadList() {
  loading.value = true
  try {
    const params: any = { entity_type: props.entityType }
    if (filterGameId.value) params.game_id = filterGameId.value
    const resp: any = await uploadTemplateApi.list(params)
    templates.value = resp.data || []
  } catch {} finally {
    loading.value = false
  }
}

async function loadGames() {
  const resp: any = await gameApi.list({ page: 1, page_size: 100 })
  // 后端返回 { list, total, page, page_size },取 list
  const list = (resp.data?.list || resp.data || []) as Game[]
  gameOptions.value = list.map((g: Game) => ({ label: `${g.code} - ${g.name}`, value: g.id }))
}

async function loadCurrencies() {
  try {
    const resp: any = await currencyApi.list()
    const list = (resp.data || []) as Currency[]
    currencyOptions.value = list.map(c => ({ label: `${c.name}（${c.symbol}）`, value: c.code }))
  } catch {}
}

async function loadSystemFields() {
  try {
    const resp: any = await uploadTemplateApi.systemFields(props.entityType)
    systemFields.value = (resp.data || []) as SystemField[]
  } catch (e: any) {
    message.error('加载系统字段清单失败:' + (e?.message || ''))
  }
}

// 读取示例文件的表头列名
async function onHeaderFile(options: { fileList: UploadFileInfo[] }) {
  const f = options.fileList[0]
  if (!f || !f.file) return
  try {
    const resp: any = await uploadTemplateApi.inspectHeader(f.file)
    fileColumns.value = (resp.data?.columns || []) as string[]
    message.success(`读取到 ${fileColumns.value.length} 列`)
  } catch (e: any) {
    message.error('读取表头失败:' + (e?.message || ''))
  }
}

function resetFilter() {
  filterGameId.value = null
  loadList()
}

function openCreate() {
  editing.value = newTemplate()
  fileColumns.value = []
  showForm.value = true
}

function openEdit(row: UploadTemplate) {
  editing.value = {
    id: row.id,
    name: row.name,
    game_id: row.game_id,
    entity_type: props.entityType,
    column_mappings: { ...(row.column_mappings || {}) },
    time_format: row.time_format || '2006-01-02 15:04:05',
    status_mapping: { ...(row.status_mapping || {}) },
    currency: row.currency || '',
    remark: row.remark || ''
  }
  fileColumns.value = []
  showForm.value = true
}

async function handleSubmit() {
  if (!editing.value.name || !editing.value.game_id) {
    message.warning('请填写名称并选择游戏')
    return
  }
  for (const f of requiredKeys.value) {
    if (!editing.value.column_mappings[f]) {
      message.warning(`字段映射缺少必填项: ${f}`)
      return
    }
  }
  submitting.value = true
  try {
    const payload = { ...editing.value, entity_type: props.entityType }
    if (editing.value.id) {
      await uploadTemplateApi.update(editing.value.id, payload)
      message.success('更新成功')
    } else {
      await uploadTemplateApi.create(payload)
      message.success('创建成功')
    }
    showForm.value = false
    loadList()
  } catch (e: any) {
    message.error(e?.message || '保存失败')
  } finally {
    submitting.value = false
  }
}

async function handleDelete(row: UploadTemplate) {
  if (!confirm(`确认删除「${row.name}」?`)) return
  try {
    await uploadTemplateApi.delete(row.id)
    message.success('已删除')
    loadList()
  } catch {}
}

onMounted(() => {
  loadGames()
  loadCurrencies()
  loadSystemFields()
  loadList()
})
</script>

<style scoped>
.page-header { display: flex; justify-content: flex-end; align-items: center; margin-bottom: 16px; }
</style>
