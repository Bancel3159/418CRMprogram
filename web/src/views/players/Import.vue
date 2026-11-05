<template>
  <div>
    <div class="page-header">
      <div>
        <div class="page-title">手动导入玩家</div>
        <div class="page-sub">按游戏上传 CSV / Excel,自动匹配玩家上传模板字段并入库为「待对接」注册</div>
      </div>
      <n-button @click="$router.back()">返回玩家列表</n-button>
    </div>

    <n-grid :cols="2" :x-gap="16" responsive="screen" item-responsive class="import-grid">
      <!-- 左侧：操作区 -->
      <n-gi span="2 m:1">
        <n-card size="small" :bordered="false" title="第一步 选择游戏与模板">
          <n-form label-placement="top">
            <n-form-item label="游戏" required>
              <n-select
                v-model:value="gameId"
                :options="gameOptions"
                placeholder="选择游戏"
                filterable
                class="field-select"
                :loading="loadingGames"
                @update:value="onGameChange"
              />
            </n-form-item>
            <n-form-item label="玩家上传模板" required>
              <n-select
                v-model:value="templateId"
                :options="templateOptions"
                :placeholder="gameId ? '选择该游戏的模板' : '请先选择游戏'"
                :disabled="!gameId"
                :loading="loadingTemplates"
                class="field-select"
              />
            </n-form-item>
            <n-form-item label="文件" required>
              <n-upload
                :default-upload="false"
                :max="1"
                accept=".csv,.xlsx,.xls"
                @change="handleFileChange"
                v-model:file-list="fileList"
              >
                <n-button>选择文件</n-button>
              </n-upload>
              <div class="tip">支持 .csv / .xlsx / .xls,单个文件</div>
            </n-form-item>
          </n-form>

          <n-divider style="margin: 4px 0 12px" />

          <n-space>
            <n-button :disabled="!canPreview" :loading="previewing" @click="doPreview">仅预览</n-button>
            <n-button type="primary" :disabled="!canImport" :loading="importing" @click="doImport">导入入库</n-button>
          </n-space>
          <div v-if="!canImport" class="tip" style="margin-top: 8px">
            需要选齐游戏、模板、文件才能预览
          </div>
        </n-card>

        <n-card size="small" :bordered="false" title="使用流程" style="margin-top: 16px">
          <ol class="steps">
            <li>到「游戏管理 → 玩家上传模板」按游戏配置字段映射模板</li>
            <li>选择游戏 + 模板 + 上传文件(CSV / Excel)</li>
            <li>点「仅预览」先看解析结果(不入库)</li>
            <li>点「导入入库」,导入的注册统一落在「待对接」状态,创建人 = 当前登录人</li>
          </ol>
          <n-alert type="info" :show-icon="false" style="margin-top: 8px">
            重复判定:同一游戏下「玩家 ID + 玩家账号」相同(文件内重复或库里已有)会被跳过
          </n-alert>
        </n-card>
      </n-gi>

      <!-- 右侧：预览 + 导入结果 -->
      <n-gi span="2 m:1">
        <n-card v-if="previewResult" size="small" :bordered="false" title="预览结果">
          <n-alert :type="previewResult.errors?.length ? 'warning' : 'success'" :show-icon="false">
            共解析 <strong>{{ previewResult.total_rows }}</strong> 行有效数据
            <span v-if="previewResult.errors?.length">,{{ previewResult.errors.length }} 行错误</span>
          </n-alert>

          <n-data-table
            v-if="previewResult.preview?.length"
            :columns="previewColumns"
            :data="previewResult.preview"
            :bordered="false"
            size="small"
            :pagination="false"
            style="margin-top: 12px"
          />

          <template v-if="previewResult.errors?.length">
            <n-divider style="margin: 12px 0" />
            <div class="err-title">解析错误</div>
            <n-ul>
              <n-li v-for="(err, i) in previewResult.errors" :key="i">
                第 {{ err.row_number }} 行 - {{ err.field }}: {{ err.message }}
              </n-li>
            </n-ul>
          </template>
        </n-card>

        <n-card v-if="importResult" size="small" :bordered="false" title="导入结果" style="margin-top: 16px">
          <n-alert :type="importResult.summary.failed > 0 ? 'warning' : 'success'" :show-icon="false">
            <p>总行数: <strong>{{ importResult.summary.total }}</strong></p>
            <p>新增: {{ importResult.summary.inserted }} | 跳过(已存在): {{ importResult.summary.skipped }} | 失败: {{ importResult.summary.failed }}</p>
          </n-alert>

          <template v-if="importResult.row_errors?.length">
            <n-divider style="margin: 12px 0" />
            <div class="err-title">错误明细</div>
            <n-ul>
              <n-li v-for="(err, i) in importResult.row_errors" :key="i">
                第 {{ err.row_number }} 行 - {{ err.field }}: {{ err.message }}
              </n-li>
            </n-ul>
          </template>

          <n-button style="margin-top: 12px" @click="$router.push('/players')">返回玩家列表</n-button>
        </n-card>

        <n-card v-if="!previewResult && !importResult" size="small" :bordered="false">
          <n-empty description="左侧选好游戏、模板和文件后,可先预览解析结果" />
        </n-card>
      </n-gi>
    </n-grid>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, h } from 'vue'
import { NCard, NForm, NFormItem, NSelect, NUpload, NButton, NSpace, NAlert, NDivider, NDataTable, NGrid, NGi, NUl, NLi, NEmpty, NTag, useMessage, type DataTableColumns, type UploadFileInfo } from 'naive-ui'
import { playerApi, gameApi, uploadTemplateApi, type Game, type UploadTemplate } from '@/api/modules'

const message = useMessage()
const gameId = ref<number | null>(null)
const templateId = ref<number | null>(null)
const gameOptions = ref<{ label: string; value: number }[]>([])
const templateOptions = ref<{ label: string; value: number }[]>([])
const templates = ref<UploadTemplate[]>([])
const fileList = ref<UploadFileInfo[]>([])
const loadingGames = ref(false)
const loadingTemplates = ref(false)
const previewing = ref(false)
const importing = ref(false)
const previewResult = ref<any>(null)
const importResult = ref<any>(null)

const currentFile = computed<File | null>(() => {
  const f = fileList.value[0]
  if (!f || !f.file) return null
  return f.file
})

const canPreview = computed(() => !!gameId.value && !!templateId.value && !!currentFile.value)
const canImport = computed(() => canPreview.value)

const previewColumns: DataTableColumns<any> = [
  { title: '玩家 ID', key: 'PlayerID', width: 160 },
  { title: '玩家账号', key: 'PlayerUsername', width: 140 },
  { title: '游戏名', key: 'PlayerGameName', width: 120 },
  { title: '渠道', key: 'Channel', width: 100 },
  { title: '区服', key: 'Region', width: 90 },
  { title: '国家', key: 'PlayerCountry', width: 90 },
  { title: '年龄', key: 'PlayerAge', width: 70 },
  {
    title: '是否目标', key: 'IsTarget', width: 90,
    render: (r) => h(NTag, { size: 'small', type: r.IsTarget === 'true' || r.IsTarget === true ? 'success' : 'default' }, () => (r.IsTarget === 'true' || r.IsTarget === true) ? '目标' : '非目标')
  },
  { title: '社区', key: 'Community', width: 100 },
  { title: '备注', key: 'Remark', ellipsis: { tooltip: true } }
]

async function loadGames() {
  loadingGames.value = true
  try {
    const resp: any = await gameApi.list({ page: 1, page_size: 100 })
    // 后端返回 { list, total, page, page_size },取 list
    const list = (resp.data?.list || resp.data || []) as Game[]
    gameOptions.value = list.map((g) => ({ label: `${g.code} - ${g.name}`, value: g.id }))
    if (!gameOptions.value.length) {
      message.warning('游戏管理里还没有游戏,请先到「游戏管理」添加')
    }
  } catch (e: any) {
    message.error('加载游戏列表失败:' + (e?.message || ''))
  } finally {
    loadingGames.value = false
  }
}

async function onGameChange() {
  templateId.value = null
  templateOptions.value = []
  templates.value = []
  previewResult.value = null
  importResult.value = null
  if (!gameId.value) return
  loadingTemplates.value = true
  try {
    const resp: any = await uploadTemplateApi.list({ game_id: gameId.value, entity_type: 'player' })
    templates.value = resp.data || []
    templateOptions.value = templates.value.map((t) => ({ label: t.name, value: t.id }))
    if (!templateOptions.value.length) {
      message.warning('该游戏还没有玩家上传模板,请先到「游戏管理 → 玩家上传模板」配置')
    }
  } catch (e: any) {
    message.error('加载模板失败:' + (e?.message || ''))
  } finally {
    loadingTemplates.value = false
  }
}

function handleFileChange(_options: { fileList: UploadFileInfo[] }) {
  // 文件已在 fileList 中,无需额外处理
}

async function doPreview() {
  if (!canPreview.value) return
  previewing.value = true
  try {
    const resp: any = await playerApi.importPreview(gameId.value!, templateId.value!, currentFile.value!)
    previewResult.value = resp.data
    message.success(`解析完成,${resp.data?.total_rows || 0} 行`)
  } catch (e: any) {
    message.error(e?.message || '预览失败')
  } finally {
    previewing.value = false
  }
}

async function doImport() {
  if (!canImport.value) return
  if (!confirm('确认导入?已存在的玩家(同游戏 + 玩家ID + 玩家账号)将被跳过,新注册统一落在「待对接」状态。')) return
  importing.value = true
  try {
    const resp: any = await playerApi.import(gameId.value!, templateId.value!, currentFile.value!)
    importResult.value = resp.data
    if (resp.data?.summary?.inserted > 0) {
      message.success(`成功导入 ${resp.data.summary.inserted} 条注册`)
    } else {
      message.warning('未导入任何注册')
    }
  } catch (e: any) {
    message.error(e?.message || '导入失败')
  } finally {
    importing.value = false
  }
}

onMounted(loadGames)
</script>

<style scoped>
.import-grid {
  max-width: 1180px;
}
.field-select {
  max-width: 340px;
}
.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
  max-width: 1180px;
}
.page-title {
  font-size: 18px;
  font-weight: 700;
  color: #0f172a;
}
.page-sub {
  font-size: 12px;
  color: #94a3b8;
  margin-top: 4px;
}
.tip {
  font-size: 12px;
  color: #94a3b8;
  margin-top: 4px;
}
.err-title {
  font-size: 13px;
  font-weight: 600;
  color: #b45309;
  margin-bottom: 4px;
}
.steps {
  margin: 0;
  padding-left: 20px;
  font-size: 13px;
  color: #475569;
  line-height: 2;
}
</style>
