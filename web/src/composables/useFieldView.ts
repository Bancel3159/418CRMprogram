import { ref, computed, type Ref } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import {
  fieldContextApi,
  listViewApi,
  type ListView,
  type ListViewClient,
  type ListViewKind,
  type ListViewFilter,
  type ListViewSort,
  type ResolvedField
} from '@/api/modules'
import { buildRender } from '@/utils/formatters'

// ============ P17 字段中心：视图 composable ============
//
// 页面只要说「我要 player 视角的列表列」，这里负责：
//   1. 拉这个数据表下的全部视图
//   2. 挑出当前生效的视图（钉死 / localStorage 记忆 / 默认视图）
//   3. 按视图编排产出 naive-ui 的 columns
//
// P19 多维表格：视图同时带筛选与排序规则 —— 这里一并暴露出去，
// 页面把 view_id 传给列表接口，后端据此改写查询。
//
// 显示名继承在后端已经完成（视图覆盖 > 字段注册表），前端拿到即可用。

export interface UseFieldViewOptions {
  /** 数据视角：player / order / lead / follow_player ... */
  entity: string
  /** 视图用途，默认 table */
  viewKind?: ListViewKind
  /** 所属端，默认 web */
  client?: ListViewClient
  /** 钉死某个视图名（页面按场景固定时用）—— 传了就不可切换 */
  name?: string
  /** 从候选视图里排除（对接池有自己的 tab，不在注册列表里出现） */
  exclude?: string[]
  /** 列宽/对齐之外是否省略溢出（默认 false） */
  ellipsis?: boolean
  /** 切换视图后的回调（页面据此重新拉数据） */
  onChange?: (viewId: number | null) => void
}

export interface UseFieldViewResult {
  /** 视图原始字段（含最终显示名） */
  fields: Ref<ResolvedField[]>
  /** naive-ui 列定义 */
  columns: Ref<DataTableColumns<any>>
  /** 加载中 */
  loading: Ref<boolean>
  /** 是否成功拿到视图 */
  loaded: Ref<boolean>
  /** 视图名 */
  viewName: Ref<string>
  /** 当前视图 id（列表接口要带 view_id，后端据此套用筛选/排序） */
  viewId: Ref<number | null>
  /** 可切换的视图（已按 name / exclude 过滤，切换器直接用它） */
  views: Ref<ListView[]>
  /** 当前视图的筛选规则 */
  filters: Ref<ListViewFilter[]>
  /** 当前视图的排序规则 */
  sorts: Ref<ListViewSort[]>
  /** 能否切换视图 */
  switchable: Ref<boolean>
  /** 切到指定视图 */
  setView: (id: number) => Promise<void>
  /** 重新拉取 */
  reload: () => Promise<void>
}

export function useFieldView(opts: UseFieldViewOptions): UseFieldViewResult {
  const fields = ref<ResolvedField[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const viewName = ref('')
  const viewId = ref<number | null>(null)
  // 接口拉回来的全部视图（原始列表）
  const allViews = ref<ListView[]>([])
  const filters = ref<ListViewFilter[]>([])
  const sorts = ref<ListViewSort[]>([])

  const kind = opts.viewKind || 'table'
  const client = opts.client || 'web'
  // 记住用户上次选的视图 —— 多维表格的「视图」就是要能随时切回来
  const storageKey = `crm_view_${opts.entity}_${kind}_${client}`

  // 可切换的视图：钉死某个视图名，或排除掉不该出现在这个页面上的视图
  //
  // ⚠️ 切换器必须用这份列表，不能用接口返回的原始列表 ——
  // 注册列表排除了「对接池」(它有自己的 tab)，但原始列表里还有它，
  // 切换器一旦列出来，用户点了却切不动(pickView 会在候选里找不到，回落到默认视图)。
  const candidates = computed(() => {
    if (opts.name) return allViews.value.filter((v) => v.name === opts.name)
    const ex = opts.exclude || []
    return allViews.value.filter((v) => !ex.includes(v.name))
  })

  const switchable = computed(() => !opts.name && candidates.value.length > 1)

  function pickView(): ListView | null {
    const list = candidates.value
    if (!list.length) return null
    if (opts.name) return list[0]
    const saved = Number(localStorage.getItem(storageKey) || 0)
    if (saved) {
      const hit = list.find((v) => v.id === saved)
      if (hit) return hit
    }
    return list.find((v) => v.is_default) || list[0]
  }

  async function loadViewList() {
    try {
      const resp: any = await listViewApi.listByEntity(opts.entity as any, kind, client)
      allViews.value = (resp.data || []) as ListView[]
    } catch {
      allViews.value = []
    }
  }

  async function reload() {
    loading.value = true
    try {
      await loadViewList()
      const v = pickView()
      if (!v) {
        fields.value = []
        viewName.value = ''
        viewId.value = null
        filters.value = []
        sorts.value = []
        loaded.value = false
        return
      }
      const resp: any = await fieldContextApi.get({
        entity: opts.entity,
        view_kind: kind,
        client,
        name: v.name
      })
      const list: ResolvedField[] = resp?.data?.fields || []
      fields.value = list
      viewName.value = resp?.data?.view?.name || v.name
      viewId.value = resp?.data?.view?.id ?? v.id
      filters.value = (resp?.data?.filters || v.filters || []) as ListViewFilter[]
      sorts.value = (resp?.data?.sorts || v.sorts || []) as ListViewSort[]
      loaded.value = true
      if (!opts.name) localStorage.setItem(storageKey, String(viewId.value))
    } catch (e) {
      // 失败时给空数组，页面自行提示
      fields.value = []
      viewName.value = ''
      loaded.value = false
    } finally {
      loading.value = false
    }
  }

  async function setView(id: number) {
    if (id === viewId.value) return
    localStorage.setItem(storageKey, String(id))
    await reload()
    opts.onChange?.(viewId.value)
  }

  const columns = computed<DataTableColumns<any>>(() =>
    fields.value.map((f) => ({
      title: f.label,
      key: f.code,
      width: f.width || undefined,
      align: (f.align as any) || 'left',
      ellipsis: opts.ellipsis ? { tooltip: true } : undefined,
      render: buildRender(f)
    }))
  )

  return {
    fields,
    columns,
    loading,
    loaded,
    viewName,
    viewId,
    views: candidates,
    filters,
    sorts,
    switchable,
    setView,
    reload
  }
}
