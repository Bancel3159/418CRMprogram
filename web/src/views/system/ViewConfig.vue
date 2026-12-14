<template>
  <div class="view-config">
    <div class="toolbar">
      <n-space align="center" wrap>
        <span class="hint">数据表</span>
        <n-select
          v-model:value="tableKey"
          :options="tableOptions"
          style="width: 230px"
          @update:value="onTableChange"
        />
        <n-button type="primary" size="small" @click="openCreate">新建视图</n-button>
      </n-space>
      <n-text depth="3" style="font-size: 12px">
        同一张数据表可以有多个视图，每个视图自己挑字段、自己排序，还能自带筛选条件
      </n-text>
    </div>

    <div class="view-layout">
      <!-- 左：这张表的视图列表 -->
      <div class="view-left">
        <n-card size="small" :bordered="false" title="视图">
          <div class="view-list">
            <div
              v-for="v in tableViews"
              :key="v.id"
              class="view-item"
              :class="{ active: v.id === selectedViewId }"
              @click="selectView(v.id)"
            >
              <div class="view-item-main">
                <span class="view-item-name">{{ viewFriendlyName(v) }}</span>
                <n-tag size="tiny" :type="v.is_default ? 'success' : 'default'" :bordered="false">
                  {{ v.is_default ? '默认' : kindLabel(v.view_kind) }}
                </n-tag>
                <n-tag size="tiny" type="info" :bordered="false">{{ clientLabel(v.client) }}</n-tag>
                <span class="view-item-count">{{ (v.fields || []).length }} 列</span>
                <n-tag v-if="(v.filters || []).length" size="tiny" type="warning" :bordered="false">
                  筛选 {{ (v.filters || []).length }}
                </n-tag>
                <n-tag v-if="(v.sorts || []).length" size="tiny" type="info" :bordered="false">
                  排序 {{ (v.sorts || []).length }}
                </n-tag>
              </div>
              <n-space size="small" :wrap="false">
                <n-button size="tiny" text @click.stop="renameView(v)">重命名</n-button>
                <n-button size="tiny" text :disabled="v.is_default" @click.stop="setDefaultView(v)">设默认</n-button>
                <n-button size="tiny" text @click.stop="duplicateView(v)">复制</n-button>
                <n-button size="tiny" text type="error" :disabled="v.is_system" @click.stop="removeView(v)">删除</n-button>
              </n-space>
            </div>
          </div>
          <n-empty v-if="tableViews.length === 0" description="这张表还没有视图" />
        </n-card>
      </div>

      <!-- 右：这个视图的字段编排 -->
      <div class="view-right">
        <n-card size="small" :bordered="false">
          <ListViewEditor
            v-if="current"
            :key="`v${current.id}`"
            :entity-type="current.entity_type"
            :view-id="current.id"
          />
          <n-empty v-else description="在左侧选一个视图来编排字段" />
        </n-card>
      </div>
    </div>

    <!-- 新建视图 -->
    <n-modal v-model:show="showCreate" preset="card" title="新建视图" style="width: 480px">
      <n-form :model="newView" label-placement="left" label-width="84">
        <n-form-item label="视图名" required>
          <n-input v-model:value="newView.name" placeholder="如 高价值玩家 / 待跟进" />
        </n-form-item>
        <n-form-item label="数据表">
          <n-select v-model:value="newView.entity_type" :options="tableOptions" />
        </n-form-item>
        <n-form-item label="归属端">
          <n-select v-model:value="newView.client" :options="clientOptions" />
        </n-form-item>
        <n-form-item label="类型">
          <n-select v-model:value="newView.view_kind" :options="kindOptions" />
        </n-form-item>
        <n-form-item label="字段来源">
          <n-select
            v-model:value="newView.template_id"
            :options="templateOptions"
            placeholder="留空 = 新视图从空字段开始"
            clearable
          />
          <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
            复制一个已有视图的字段作为起点，之后再自由增删排序
          </n-text>
        </n-form-item>
        <n-form-item label="设为默认">
          <n-switch v-model:value="newView.is_default" />
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showCreate = false">取消</n-button>
          <n-button type="primary" :loading="creating" @click="createView">创建</n-button>
        </n-space>
      </template>
    </n-modal>

    <!-- 重命名 -->
    <n-modal v-model:show="showRename" preset="card" title="重命名视图" style="width: 420px">
      <n-form label-placement="left" label-width="72">
        <n-form-item label="视图名">
          <n-input v-model:value="renameValue" @keyup.enter="confirmRename" />
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showRename = false">取消</n-button>
          <n-button type="primary" :loading="renaming" @click="confirmRename">保存</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import {
  NSpace, NSelect, NTag, NText, NEmpty, NCard, NButton,
  NModal, NForm, NFormItem, NInput, NSwitch, useMessage, useDialog
} from 'naive-ui'
import {
  listViewApi,
  type ListView,
  type ListViewEntityType,
  type ListViewKind,
  type ListViewClient
} from '@/api/modules'
import ListViewEditor from '@/components/ListViewEditor.vue'
import { viewFriendlyName } from '@/utils/viewNames'

const message = useMessage()
const dialog = useDialog()

const views = ref<ListView[]>([])
const tableKey = ref<string>('player')
const selectedViewId = ref<number | null>(null)

// 新建视图弹窗
const showCreate = ref(false)
const creating = ref(false)
const newView = ref<{
  name: string
  entity_type: string
  client: ListViewClient
  view_kind: ListViewKind
  template_id: number | null
  is_default: boolean
}>({
  name: '',
  entity_type: 'player',
  client: 'web',
  view_kind: 'table',
  template_id: null,
  is_default: false
})

// 重命名弹窗
const showRename = ref(false)
const renaming = ref(false)
const renameValue = ref('')
const renameTargetId = ref<number | null>(null)

// 数据表（= 实体），一张表可以挂多个视图
const tableOptions = [
  { label: '玩家表', value: 'player' },
  { label: '注册表', value: 'lead' },
  { label: '后端玩家表', value: 'follow_player' },
  { label: '订单表', value: 'order' },
  { label: '跟进记录表', value: 'follow_record' }
]

const clientOptions = [
  { label: 'web 后台', value: 'web' },
  { label: '录入端', value: 'lead' },
  { label: '后端', value: 'follow' }
]

const kindOptions = [
  { label: '列表视图', value: 'table' },
  { label: '表单视图', value: 'form' },
  { label: '详情视图', value: 'detail' }
]

const clientLabel = (c: string) =>
  c === 'lead' ? '录入端' : c === 'follow' ? '后端' : 'web 后台'

const kindLabel = (k: string) => {
  if (k === 'form') return '表单'
  if (k === 'detail') return '详情'
  return '列表'
}

// 当前数据表下的视图
const tableViews = computed(() => views.value.filter((v) => v.entity_type === tableKey.value))

const current = computed(
  () => views.value.find((v) => v.id === selectedViewId.value) || null
)

// 新建时可作为字段模板的视图（只能选同一张表）
const templateOptions = computed(() =>
  tableViews.value.map((v) => ({ label: v.name, value: v.id }))
)

function selectView(id: number) {
  selectedViewId.value = id
}

function onTableChange(key: string) {
  const list = views.value.filter((v) => v.entity_type === key)
  const def = list.find((v) => v.is_default) || list[0]
  selectedViewId.value = def ? def.id : null
}

function openCreate() {
  newView.value = {
    name: '',
    entity_type: tableKey.value,
    client: 'web',
    view_kind: 'table',
    template_id: tableViews.value.find((v) => v.is_default)?.id ?? null,
    is_default: false
  }
  showCreate.value = true
}

async function createView() {
  const f = newView.value
  if (!f.name || !f.name.trim()) {
    message.warning('视图名不能为空')
    return
  }
  creating.value = true
  try {
    const tpl = f.template_id ? views.value.find((v) => v.id === f.template_id) : null
    // 复制模板的字段（只留 code + 覆盖项，跟编辑器保存的格式一致）
    const fields = tpl
      ? (tpl.fields || []).map((x: any) => {
          const item: Record<string, any> = { code: x.code, width: x.width, align: x.align || 'left' }
          if (x.label) item.label = x.label
          if (x.formatter) item.formatter = x.formatter
          return item
        })
      : []
    // 筛选 / 排序也跟着模板复制（P19）
    const filters = tpl ? (tpl.filters || []) : []
    const sorts = tpl ? (tpl.sorts || []) : []
    const resp: any = await listViewApi.create({
      entity_type: f.entity_type as ListViewEntityType,
      name: f.name.trim(),
      view_kind: f.view_kind,
      client: f.client,
      is_default: f.is_default,
      fields,
      filters,
      sorts
    })
    message.success('已创建')
    showCreate.value = false
    await load()
    tableKey.value = f.entity_type
    selectedViewId.value = resp.data?.id ?? null
  } catch (e: any) {
    message.error('创建失败：' + (e?.message || ''))
  } finally {
    creating.value = false
  }
}

function renameView(v: ListView) {
  renameTargetId.value = v.id
  renameValue.value = v.name
  showRename.value = true
}

async function confirmRename() {
  const id = renameTargetId.value
  if (!id) return
  const name = renameValue.value.trim()
  if (!name) {
    message.warning('视图名不能为空')
    return
  }
  renaming.value = true
  try {
    await listViewApi.update(id, { name })
    message.success('已重命名')
    showRename.value = false
    await load()
  } catch (e: any) {
    message.error('重命名失败：' + (e?.message || ''))
  } finally {
    renaming.value = false
  }
}

async function setDefaultView(v: ListView) {
  try {
    await listViewApi.setDefault(v.id)
    message.success(`「${v.name}」已设为默认视图`)
    await load()
  } catch (e: any) {
    message.error('设置失败：' + (e?.message || ''))
  }
}

async function duplicateView(v: ListView) {
  try {
    const resp: any = await listViewApi.duplicate(v.id)
    message.success('已复制')
    await load()
    selectedViewId.value = resp.data?.id ?? selectedViewId.value
  } catch (e: any) {
    message.error('复制失败：' + (e?.message || ''))
  }
}

function removeView(v: ListView) {
  dialog.warning({
    title: '删除视图',
    content: `确定删除视图「${v.name}」吗？该视图的字段编排会一并删除。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await listViewApi.deleteView(v.id)
        message.success('已删除')
        if (selectedViewId.value === v.id) selectedViewId.value = null
        await load()
      } catch (e: any) {
        message.error('删除失败：' + (e?.message || ''))
      }
    }
  })
}

async function load() {
  try {
    const resp: any = await listViewApi.list()
    views.value = resp.data || []
    // 当前选中的视图没了就退回这张表的默认视图
    if (!views.value.find((v) => v.id === selectedViewId.value)) {
      onTableChange(tableKey.value)
    }
  } catch (e: any) {
    // 拦截器已提示
  }
}

onMounted(async () => {
  await load()
  onTableChange(tableKey.value)
})
</script>

<style scoped>
.view-config {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.hint {
  font-size: 12px;
  color: #999;
  margin-right: 4px;
}
.view-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.view-layout {
  display: grid;
  grid-template-columns: 360px minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}
@media (max-width: 1280px) {
  .view-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}
.view-item {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 4px;
  padding: 8px 10px;
  border: 1px solid #e8e8e8;
  border-radius: 6px;
  cursor: pointer;
}
.view-item:hover {
  border-color: #18a058;
}
.view-item.active {
  border-color: #18a058;
  background: rgba(24, 160, 88, 0.06);
}
.view-item-main {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}
.view-item-name {
  font-size: 13px;
  font-weight: 500;
}
.view-item-count {
  font-size: 11px;
  color: #999;
}
</style>
