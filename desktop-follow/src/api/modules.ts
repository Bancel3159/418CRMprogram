import axios, { type AxiosInstance } from 'axios'
import { API_BASE_URL } from '@/config/api'
import { goLogin } from '@/utils/authRedirect'

const instance: AxiosInstance = axios.create({
  baseURL: API_BASE_URL,
  timeout: 15000,
  headers: { 'Content-Type': 'application/json' }
})

instance.interceptors.request.use((config) => {
  const token = localStorage.getItem('access_token')
  if (token && config.headers) config.headers.Authorization = `Bearer ${token}`
  return config
})

instance.interceptors.response.use(
  (response) => {
    const data = response.data
    if (data && typeof data === 'object' && 'code' in data) {
      if (data.code !== 0) return Promise.reject(new Error(data.message))
      return data
    }
    return response.data
  },
  (error) => {
    if (error.response?.status === 401) {
      localStorage.removeItem('access_token')
      // ⚠️ 不能用 window.location.href = '/login':打包版(Tauri)会跳到
      //    tauri.localhost/login → 那个地址不存在 → 白屏。交给 Vue Router 跳。
      goLogin()
    }
    return Promise.reject(error)
  }
)

export default instance

// 登录
export const authApi = {
  login: (data: any) => instance.post('/auth/login', data),
  me: () => instance.get('/auth/me')
}

// 注册
export const leadApi = {
  pool: (params: any) => instance.get('/leads/pool', { params }),
  list: (params: any) => instance.get('/leads', { params }),
  get: (id: number) => instance.get(`/leads/${id}`),
  claim: (id: number) => instance.post(`/leads/${id}/claim`),
  release: (id: number) => instance.post(`/leads/${id}/release`),
  archive: (id: number) => instance.post(`/leads/${id}/archive`),
  // 付费标记（admin / AB 主管 / 组长 可调）
  markPaid: (id: number) => instance.post(`/leads/${id}/mark-paid`),
  unmarkPaid: (id: number) => instance.post(`/leads/${id}/unmark-paid`)
}

// 个人设置（follow 端接单开关）
export const settingsApi = {
  get: () => instance.get('/users/me/settings'),
  update: (data: any) => instance.put('/users/me/settings', data)
}

// 跟进规则配置（任意登录用户可读,admin 可改）
// 返回: { "follow.new_register_days": "3", "follow.paid_offline_days": "2", ... }
export const followConfigApi = {
  get: () => instance.get('/system/configs/follow')
}

// 玩家（只读，follow 端用于查询页 + 玩家详情时间线）
export const playerApi = {
  list: (params: any) => instance.get('/players', { params }),
  kpi: () => instance.get('/players/kpi'),
  // P14:玩家详情（头部聚合 + leads 时间线 + orders + follow_records）
  // 与 web 端 PlayerDrawer 完全同一个接口,数据结构一致
  detail: (playerId: string, gameId: number | string) =>
    instance.get(`/players/${encodeURIComponent(playerId)}/${gameId}`)
}

// 订单（只读，follow 端用于查询页）
export const orderApi = {
  list: (params: any) => instance.get('/orders', { params }),
  // P14:订单聚合统计(营收卡用)
  stats: (params?: any) => instance.get('/orders/stats', { params })
}

// 游戏（下拉选项源：认领/编辑/筛选都要用）
export const gameApi = {
  list: (params?: any) => instance.get('/games', { params })
}

// 字典（下拉选项源：渠道 / 国家 / 区域等）
export const dictApi = {
  categories: () => instance.get('/dicts/categories'),
  list: (params?: any) => instance.get('/dicts', { params })
}

// ============ P10 列表视图（字段可配置）============
// 与 web 端同一个接口：default 视图的 fields 描述列定义
export type ListViewEntityType = 'player' | 'follow_player' | 'order'

export interface ListViewField {
  code: string
  label: string
  source: string
  /** 取数路径（字段注册表给出），为空时用 code */
  source_key?: string
  width: number
  align?: 'left' | 'center' | 'right'
  formatter?: string
  sortable?: boolean
  visible?: boolean
}

/** 视图（P19 多维表格：视图自带筛选 / 排序） */
export interface ListView {
  id: number
  entity_type: ListViewEntityType
  name: string
  view_kind: string
  client: string
  is_default: boolean
  is_system: boolean
  fields: ListViewField[]
  filters?: { code: string; operator: string; value?: any }[]
  sorts?: { code: string; order: 'asc' | 'desc' }[]
}

export const listViewApi = {
  // 取默认视图（entity_type + is_default=true 合并查询）
  // 传 name 可精确取同一维度下的指定视图
  getDefault: (entity_type: ListViewEntityType, name?: string) =>
    instance.get('/list-views', { params: { entity_type, is_default: 'true', name } }),

  // 列出某 entity 下的所有视图（视图切换器用）
  listByEntity: (entity_type: ListViewEntityType, view_kind?: string, client?: string) =>
    instance.get('/list-views', { params: { entity_type, view_kind, client } })
}

// ============ 币种注册表(名称 + 符号)============
// 金额只显示数字,货币符号/名称从这张表解析
export interface Currency {
  code: string
  name: string
  symbol: string
  sort: number
  status: string
  remark: string
}

export const currencyApi = {
  list: () => instance.get('/currencies')
}

// 统计（follow 端看板）
export const statsApi = {
  followMine: (params: any) => instance.get('/stats/follow/mine', { params })
}

// P11 跟进提醒(今日待办)
export const remindersApi = {
  today: (params: any) => instance.get('/leads/reminders/today', { params })
}

// P11 手动标记(主管 / admin)
export const followApi = {
  markLost: (id: number) => instance.post(`/leads/${id}/mark-lost`),
  markActive: (id: number) => instance.post(`/leads/${id}/mark-active`)
}

// P11 写跟进(任何登录用户可写自己的可见 lead)
export const followRecordApi = {
  create: (id: number, data: any) => instance.post(`/leads/${id}/follow`, data),
  // P9 兼容:历史记录 GET
  list: (id: number) => instance.get(`/leads/${id}/follow-records`)
}