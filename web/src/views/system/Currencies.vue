<template>
  <div>
    <n-card size="small" style="margin-bottom: 12px">
      <p style="margin: 0 0 4px 0"><strong>说明</strong></p>
      <p style="margin: 0; color: #666; font-size: 12px; line-height: 1.6">
        • 这里维护的是<strong>币种注册表</strong>:代码 / 名称 / 符号<br>
        • 系统里所有金额<strong>只显示数字</strong>,货币符号与名称统一从这张表解析<br>
        • 数据看板、订单列表、玩家详情、订单上传模板共用这一份注册表
      </p>
    </n-card>

    <div class="card-section" style="padding: 12px 16px; margin-bottom: 16px">
      <n-space>
        <n-button type="primary" @click="openCreate">新增币种</n-button>
        <n-button quaternary @click="loadList">刷新</n-button>
      </n-space>
    </div>

    <n-data-table :columns="columns" :data="currencies" :loading="loading" :bordered="false" />

    <n-modal v-model:show="showForm" preset="card" :title="editing.code ? '编辑币种' : '新增币种'" style="width: 520px">
      <n-form :model="editing" label-placement="left" label-width="90">
        <n-form-item label="代码" required>
          <n-input v-model:value="editing.code" :disabled="!!editing.code" placeholder="如 USD / EUR / JPY" />
        </n-form-item>
        <n-form-item label="名称" required>
          <n-input v-model:value="editing.name" placeholder="如 美元" />
        </n-form-item>
        <n-form-item label="符号" required>
          <n-input v-model:value="editing.symbol" placeholder="如 $" />
        </n-form-item>
        <n-form-item label="排序">
          <n-input-number v-model:value="editing.sort" :min="0" />
        </n-form-item>
        <n-form-item v-if="editing.code" label="状态">
          <n-select v-model:value="editing.status" :options="statusOptions" />
        </n-form-item>
        <n-form-item label="备注">
          <n-input v-model:value="editing.remark" type="textarea" :rows="2" />
        </n-form-item>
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
import { ref, onMounted, h } from 'vue'
import { NDataTable, NButton, NTag, NModal, NForm, NFormItem, NInput, NSelect, NSpace, NInputNumber, useMessage, type DataTableColumns } from 'naive-ui'
import { currencyApi, type Currency } from '@/api/modules'

const message = useMessage()
const currencies = ref<Currency[]>([])
const loading = ref(false)
const showForm = ref(false)
const submitting = ref(false)
const editing = ref<any>({ code: '', name: '', symbol: '', sort: 0, status: 'enabled', remark: '' })

const statusOptions = [
  { label: '启用', value: 'enabled' },
  { label: '禁用', value: 'disabled' }
]

const columns: DataTableColumns<Currency> = [
  { title: '代码', key: 'code', width: 110 },
  { title: '名称', key: 'name', width: 160 },
  { title: '符号', key: 'symbol', width: 100, render: (row) => h(NTag, { size: 'small' }, () => row.symbol) },
  { title: '排序', key: 'sort', width: 80 },
  {
    title: '状态', key: 'status', width: 90,
    render: (row) => h(NTag, { type: row.status === 'enabled' ? 'success' : 'default', size: 'small' }, () => row.status === 'enabled' ? '启用' : '禁用')
  },
  { title: '备注', key: 'remark', ellipsis: { tooltip: true } },
  {
    title: '操作', key: 'actions', width: 160,
    render: (row) => h(NSpace, {}, () => [
      h(NButton, { size: 'small', text: true, type: 'primary', onClick: () => openEdit(row) }, () => '编辑'),
      h(NButton, { size: 'small', text: true, type: 'error', onClick: () => handleDelete(row) }, () => '删除')
    ])
  }
]

async function loadList() {
  loading.value = true
  try {
    const resp: any = await currencyApi.list()
    currencies.value = (resp.data || []) as Currency[]
  } catch (e: any) {
    message.error('加载币种列表失败:' + (e?.message || ''))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = { code: '', name: '', symbol: '', sort: currencies.value.length + 1, status: 'enabled', remark: '' }
  showForm.value = true
}

function openEdit(row: Currency) {
  editing.value = {
    code: row.code,
    name: row.name,
    symbol: row.symbol,
    sort: row.sort,
    status: row.status,
    remark: row.remark || ''
  }
  showForm.value = true
}

async function handleSubmit() {
  if (!editing.value.code || !editing.value.name || !editing.value.symbol) {
    message.warning('代码、名称、符号都要填')
    return
  }
  submitting.value = true
  try {
    if (editing.value.code) {
      await currencyApi.update(editing.value.code, {
        name: editing.value.name,
        symbol: editing.value.symbol,
        sort: editing.value.sort,
        status: editing.value.status,
        remark: editing.value.remark
      })
      message.success('更新成功')
    } else {
      await currencyApi.create({
        code: editing.value.code,
        name: editing.value.name,
        symbol: editing.value.symbol,
        sort: editing.value.sort,
        remark: editing.value.remark
      })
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

async function handleDelete(row: Currency) {
  if (!confirm(`确认删除币种「${row.name}(${row.symbol})」?历史订单里的币种代码不会受影响。`)) return
  try {
    await currencyApi.delete(row.code)
    message.success('已删除')
    loadList()
  } catch (e: any) {
    message.error(e?.message || '删除失败')
  }
}

onMounted(loadList)
</script>
