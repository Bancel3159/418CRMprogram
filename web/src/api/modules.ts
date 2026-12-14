import http from './client'

// ============ 认证 ============
export interface LoginParams {
  username: string
  password: string
  turnstile_token?: string
  // 登录端标识:后端按端校验角色(admin / 主管 / 组长才能登后台)
  client?: 'web' | 'lead' | 'follow'
}

export interface LoginResp {
  access_token: string
  refresh_token: string
  expires_at: string
  user: User
}

export const authApi = {
  login: (data: LoginParams) => http.post<any, any>('/auth/login', data),
  refresh: (refreshToken: string) => http.post<any, any>('/auth/refresh', { refresh_token: refreshToken }),
  me: () => http.get<any, any>('/auth/me'),
  logout: () => http.post<any, any>('/auth/logout')
}

// ============ 用户 ============
export type Role = 'admin' | 'a_manager' | 'a_lead' | 'a_staff' | 'b_manager' | 'b_lead' | 'b_staff'
export type UserStatus = 'enabled' | 'disabled'

export interface User {
  id: number
  username: string
  real_name: string
  role: Role
  dept_id: number | null
  group_id: number | null
  superior_id: number | null        // 归属 / 上级(指向另一用户)
  status: UserStatus
  last_login_at: string | null
  created_at: string
  dept?: Department
  superior?: Pick<User, 'id' | 'username' | 'real_name' | 'role'>
}

export const userApi = {
  list: (params?: any) => http.get<any, any>('/users', { params }),
  create: (data: any) => http.post<any, any>('/users', data),
  get: (id: number) => http.get<any, any>(`/users/${id}`),
  update: (id: number, data: any) => http.put<any, any>(`/users/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/users/${id}`),
  resetPassword: (id: number, new_password: string) => http.post<any, any>(`/users/${id}/reset-password`, { new_password }),
  // 所有启用用户的精简列表(供上级筛选 / 新建编辑时下拉用,不分页)
  options: () => http.get<any, any>('/users/options')
}

// ============ 部门 ============
export type DeptType = 'company' | 'dept_a' | 'dept_b' | 'group'

export interface Department {
  id: number
  name: string
  parent_id: number | null
  type: DeptType
  children?: Department[]
}

export const deptApi = {
  list: () => http.get<any, any>('/departments'),
  create: (data: any) => http.post<any, any>('/departments', data),
  get: (id: number) => http.get<any, any>(`/departments/${id}`),
  update: (id: number, data: any) => http.put<any, any>(`/departments/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/departments/${id}`)
}

// ============ 游戏 ============
export type GameStatus = 'enabled' | 'disabled'
export type PartnerType = '' | 'api' | 'webhook'

export interface Game {
  id: number
  code: string
  name: string
  company: string
  status: GameStatus
  remark: string
  partner_type: PartnerType
  partner_config: Record<string, any>
  partner_enabled: boolean
}

export const gameApi = {
  list: (params?: any) => http.get<any, any>('/games', { params }),
  create: (data: any) => http.post<any, any>('/games', data),
  get: (id: number) => http.get<any, any>(`/games/${id}`),
  update: (id: number, data: any) => http.put<any, any>(`/games/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/games/${id}`)
}

// ============ 字典 ============
export type DictCategory = 'channel' | 'country' | 'community' | 'region' | 'follow_type'
export type DictStatus = 'enabled' | 'disabled'

export interface Dict {
  id: number
  category: DictCategory
  code: string
  label: string
  sort: number
  status: DictStatus
  remark: string
}

export const dictApi = {
  categories: () => http.get<any, any>('/dicts/categories'),
  list: (params?: any) => http.get<any, any>('/dicts', { params }),
  create: (data: any) => http.post<any, any>('/dicts', data),
  get: (id: number) => http.get<any, any>(`/dicts/${id}`),
  update: (id: number, data: any) => http.put<any, any>(`/dicts/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/dicts/${id}`)
}

// ============ 广播模板 ============
export interface BroadcastTemplate {
  id: number
  name: string
  template: string
  enabled: boolean
  weight: number
  remark: string
}

export const broadcastApi = {
  list: () => http.get<any, any>('/broadcast-templates'),
  create: (data: any) => http.post<any, any>('/broadcast-templates', data),
  get: (id: number) => http.get<any, any>(`/broadcast-templates/${id}`),
  update: (id: number, data: any) => http.put<any, any>(`/broadcast-templates/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/broadcast-templates/${id}`),
  render: (data: any) => http.post<any, any>('/broadcast-templates/render', data)
}

// ============ 注册 ============
export type LeadStatus = 'pending' | 'claimed' | 'archived'
export type IsTarget = 'target' | 'not_target'

export interface Lead {
  id: number
  game_id: number
  creator_id: number
  channel: string
  player_username: string
  player_game_name: string
  player_id: string
  region: string
  player_country: string
  player_age: number
  is_target: IsTarget
  community: string
  token_code: string
  screenshots: string[]
  status: LeadStatus
  claimed_by: number | null
  claimed_at: string | null
  released_by: number | null
  released_at: string | null
  extension: Record<string, any>
  remark: string
  created_at: string
  game?: Game
  creator?: User
  claimed_by_user?: User
}

export const leadApi = {
  pool: (params?: any) => http.get<any, any>('/leads/pool', { params }),
  list: (params?: any) => http.get<any, any>('/leads', { params }),
  create: (data: any) => http.post<any, any>('/leads', data),
  get: (id: number) => http.get<any, any>(`/leads/${id}`),
  update: (id: number, data: any) => http.put<any, any>(`/leads/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/leads/${id}`),
  claim: (id: number) => http.post<any, any>(`/leads/${id}/claim`),
  release: (id: number) => http.post<any, any>(`/leads/${id}/release`),
  archive: (id: number) => http.post<any, any>(`/leads/${id}/archive`),
  // P13 全字段强制编辑(admin only)— 玩家流转 / 数据调整
  forceEdit: (id: number, data: any) => http.put<any, any>(`/leads/${id}/force-edit`, data)
}

// ============ 文件上传 ============
export const uploadApi = {
  upload: (file: File, subDir = 'screenshots') => {
    const form = new FormData()
    form.append('files', file)
    form.append('sub_dir', subDir)
    return http.post<any, any>('/upload', form, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  }
}

// ============ P7：订单 / 订单上传模板 / 合作方 ============

export type OrderStatus = 'paid' | 'refunded' | 'pending' | 'cancelled'
export type OrderSource = 'manual' | 'api' | 'webhook'
export type AttributionStatus = 'auto_attributed' | 'manual_attributed' | 'pending_attribution'

export interface Order {
  id: number
  lead_id: number | null
  game_id: number
  player_id: string
  order_no: string
  amount: number
  currency: string
  status: OrderStatus
  order_time: string
  paid_at: string | null
  source: OrderSource
  partner_id: number | null
  attribution_status: AttributionStatus
  attributed_at: string | null
  attributed_by: number | null
  matched_lead_count: number
  is_first_charge: boolean
  remark: string
  raw_payload: Record<string, any>
  import_batch: string
  imported_by: number | null
  created_at: string
  game?: Game
  lead?: Lead
  partner?: Partner
  importer?: User
  attributor?: User
}

// 合作方(已合并到 Game.partner_config,这里只保留订单关联需要的最小字段)
export interface Partner {
  id: number
  code: string
  name: string
  status?: string
  remark?: string
}

export interface OrderStats {
  total_revenue: number
  total_orders: number
  paid_players: number
  arpu: number
  pending_orders: number
  a_team_revenue: number
  a_team_orders: number
  b_team_revenue: number
  b_team_orders: number
}

export const orderApi = {
  list: (params?: any) => http.get<any, any>('/orders', { params }),
  get: (id: number) => http.get<any, any>(`/orders/${id}`),
  stats: (params?: any) => http.get<any, any>('/orders/stats', { params }),
  bind: (id: number, lead_id: number) => http.patch<any, any>(`/orders/${id}/bind`, { lead_id }),
  delete: (id: number) => http.delete<any, any>(`/orders/${id}`),
  import: (gameId: number, templateId: number, file: File) => {
    const form = new FormData()
    form.append('game_id', String(gameId))
    form.append('template_id', String(templateId))
    form.append('file', file)
    return http.post<any, any>('/orders/import', form, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  },
  importPreview: (gameId: number, templateId: number, file: File) => {
    const form = new FormData()
    form.append('game_id', String(gameId))
    form.append('template_id', String(templateId))
    form.append('file', file)
    return http.post<any, any>('/orders/import/preview', form, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  }
}

export interface UploadTemplate {
  id: number
  name: string
  game_id: number
  column_mappings: Record<string, string>
  time_format: string
  status_mapping: Record<string, string>
  currency: string
  sample_file_url: string
  remark: string
  created_by: number | null
  game?: Game
  creator?: User
}

export const uploadTemplateApi = {
  list: (params?: any) => http.get<any, any>('/upload-templates', { params }),
  create: (data: any) => http.post<any, any>('/upload-templates', data),
  get: (id: number) => http.get<any, any>(`/upload-templates/${id}`),
  update: (id: number, data: any) => http.put<any, any>(`/upload-templates/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/upload-templates/${id}`),
  // 系统字段清单(entity=order | player)—— 上传模板「字段映射」表的数据源
  systemFields: (entity: 'order' | 'player') =>
    http.get<any, any>('/upload-templates/system-fields', { params: { entity } }),
  // 读取上传文件的表头列名(multipart: file)
  inspectHeader: (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return http.post<any, any>('/upload-templates/inspect-header', fd, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  }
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
  list: () => http.get<any, any>('/currencies'),
  create: (data: any) => http.post<any, any>('/currencies', data),
  update: (code: string, data: any) => http.put<any, any>(`/currencies/${code}`, data),
  delete: (code: string) => http.delete<any, any>(`/currencies/${code}`)
}

// ============ 合作方(已合并到 Game.partner_config,以下为兼容保留) ============
// PartnerType 定义见上方「游戏」小节

// ============ P8：操作日志 ============

export interface AuditLog {
  id: number
  user_id: number | null
  username: string
  role: string
  action: string
  target_type: string
  target_id: number | null
  target_label: string
  before: Record<string, any>
  after: Record<string, any>
  extension: Record<string, any>
  ip: string
  user_agent: string
  status: 'success' | 'failure'
  error_message: string
  created_at: string
}

export const auditApi = {
  list: (params?: any) => http.get<any, any>('/audit/logs', { params }),
  get: (id: number) => http.get<any, any>(`/audit/logs/${id}`),
  stats: () => http.get<any, any>('/audit/stats')
}

// ============ P8：注册扩展字段 ============

export interface ExtensionField {
  id: number
  code: string
  label: string
  type: 'text' | 'textarea' | 'number' | 'select' | 'date'
  required: boolean
  enabled: boolean
  sort: number
  options: Record<string, any>
  placeholder: string
  remark: string
  created_by: number | null
  created_at: string
}

export const extensionFieldApi = {
  list: () => http.get<any, any>('/lead-extension-fields'),
  adminList: () => http.get<any, any>('/lead-extension-fields/admin'),
  create: (data: any) => http.post<any, any>('/lead-extension-fields', data),
  update: (id: number, data: any) => http.put<any, any>(`/lead-extension-fields/${id}`, data),
  delete: (id: number) => http.delete<any, any>(`/lead-extension-fields/${id}`)
}

// ============ P9:玩家列表(按 player_id+game_id 聚合)============

export interface PlayerSummary {
  player_id: string
  game_id: number
  game_code?: string
  game_name?: string
  latest_lead_id?: number   // P13 强制编辑入口用
  latest_username: string
  latest_country: string
  latest_is_target: string
  latest_region?: string
  latest_channel?: string
  latest_player_age?: number  // 最新 lead 的玩家年龄(0 = 未填)
  lead_status?: string
  is_paid?: boolean
  lead_count: number
  order_count: number
  paid_order_count: number
  total_order_amount: number
  first_lead_at: string | null
  last_lead_at: string | null
  last_follow_at: string | null
  creator_ids: number[]
  claimed_by_ids: number[]
  creator_names?: string[]
  claimer_names?: string[]
  lead_ids: number[]
  currencies?: string[]   // 该玩家名下订单涉及的币种(code 列表)
}

export interface PlayerFollowRecord {
  id: number
  lead_id: number
  follower_id: number | null
  follow_type: string
  content: string
  created_at: string
  follower?: { id: number; username: string; real_name: string } | null
}

export interface PlayerDetailResponse {
  summary: PlayerSummary
  leads: Lead[]
  orders: any[]   // 复用现有 Order 类型(orders 模块里有)
  follow_records: PlayerFollowRecord[]
}

export const playerApi = {
  list: (params?: any) => http.get<any, any>('/players', { params }),
  kpi: () => http.get<any, any>('/players/kpi'),
  detail: (player_id: string, game_id: number) =>
    http.get<any, any>(`/players/${encodeURIComponent(player_id)}/${game_id}`),
  // 玩家上传导入(admin)
  importPreview: (game_id: number, template_id: number, file: File) => {
    const fd = new FormData()
    fd.append('game_id', String(game_id))
    fd.append('template_id', String(template_id))
    fd.append('file', file)
    return http.post<any, any>('/players/import/preview', fd, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  },
  import: (game_id: number, template_id: number, file: File) => {
    const fd = new FormData()
    fd.append('game_id', String(game_id))
    fd.append('template_id', String(template_id))
    fd.append('file', file)
    return http.post<any, any>('/players/import', fd, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  }
}

// ============ 列表视图(玩家 / 订单 字段可配置)============

export type ListViewEntityType = 'player' | 'follow_player' | 'order' | 'lead' | 'follow_record'

// 视图用途：列表 / 录入表单 / 详情
export type ListViewKind = 'table' | 'form' | 'detail'

// 视图所属端：web 后台 / desktop-lead 录入 / desktop-follow 维护
export type ListViewClient = 'web' | 'lead' | 'follow'

// ============ P17 字段中心 ============

// 字段注册表里的一条字段定义
export interface FieldDefinition {
  id: number
  code: string
  entity: string
  label: string
  canonical_key: string
  /** 值形态：single 单值 / multi 多值数组 / id 用户ID */
  value_shape: 'single' | 'multi' | 'id'
  data_type: string
  formatter: string
  group_key: string
  group_name: string
  storage: 'column' | 'jsonb' | 'derived'
  source_key: string
  ref_source: string
  dict_category: string
  options: Array<{ label: string; value: string }>
  required: boolean
  rules: Record<string, any>
  placeholder: string
  in_forms: boolean
  builtin: boolean
  enabled: boolean
  sort: number
  remark: string
  /** 白话说明：这个字段到底是什么（出厂按语义组填充，客户可改） */
  description: string
}

// 后端解析后的字段（显示名已按「视图覆盖 > 字段注册表」继承完成）
export interface ResolvedField {
  code: string
  label: string
  source: string
  source_key: string
  formatter: string
  width: number
  align: 'left' | 'center' | 'right'
  group_key: string
  group_name: string
  storage: string
  entity: string
  has_override: boolean
}

// 字段注册表 CRUD（admin）
export const fieldApi = {
  list: (params?: { entity?: string; enabled?: boolean; in_forms?: boolean; storage?: string }) =>
    http.get<any, any>('/field-definitions', { params }),
  get: (id: number) => http.get<any, any>(`/field-definitions/${id}`),
  // 反查：该字段被哪些视图引用 / 同 canonical_key 的其它字段
  usage: (id: number) => http.get<any, any>(`/field-definitions/${id}/usage`),
  create: (data: Partial<FieldDefinition>) => http.post<any, any>('/field-definitions', data),
  update: (id: number, data: Partial<FieldDefinition> & { sync_canonical?: boolean }) =>
    http.put<any, any>(`/field-definitions/${id}`, data),
  remove: (id: number) => http.delete<any, any>(`/field-definitions/${id}`),
  // 恢复出厂显示名（只回填 label，不动启用状态 / 排序）
  restoreDefaultLabels: () => http.post<any, any>('/field-labels/restore-defaults')
}

// 列表页一次拉完「视图 + 字段」（省一次往返）
export const fieldContextApi = {
  get: (params: { entity: string; view_kind?: ListViewKind; client?: ListViewClient; name?: string }) =>
    http.get<any, any>('/field-context', { params })
}

export interface ListViewField {
  code: string
  label: string
  source: string
  width: number
  align?: 'left' | 'center' | 'right'
  formatter?: string
  sortable?: boolean
  visible?: boolean
}

export interface ListView {
  id: number
  entity_type: ListViewEntityType
  name: string
  view_kind: ListViewKind
  client: ListViewClient
  is_default: boolean
  is_system: boolean
  fields: ListViewField[]
  /** P19：视图自带的筛选 / 排序规则 */
  filters?: ListViewFilter[]
  sorts?: ListViewSort[]
  created_by: number | null
  created_at: string
  updated_at: string
}

export interface ListViewAvailableField {
  code: string
  label: string
  source: string
  formatter: string
  group_key: string
  group_name: string
}

/** 视图的筛选规则：只看哪些行 */
export interface ListViewFilter {
  code: string
  operator: string
  value?: any
}

/** 视图的排序规则：按什么排 */
export interface ListViewSort {
  code: string
  order: 'asc' | 'desc'
}

/** 可参与筛选 / 排序的字段（后端按 entity 给出映射表） */
export interface ListViewFilterableField {
  code: string
  label: string
  type: 'text' | 'number' | 'date' | 'bool'
}

export const listViewApi = {
  // 取默认视图（entity_type + is_default=true 合并查询）
  // 传 name 可精确取同一维度下的指定视图（如 lead 的「对接池」）
  getDefault: (entity_type: ListViewEntityType, name?: string) =>
    http.get<any, any>('/list-views', { params: { entity_type, is_default: 'true', name } }),

  // 单个视图
  get: (id: number) => http.get<any, any>(`/list-views/${id}`),

  // 列出某 entity 的所有视图
  // 可再按 view_kind / client 收窄（列表页的视图切换器用）
  listByEntity: (entity_type: ListViewEntityType, view_kind?: ListViewKind, client?: ListViewClient) =>
    http.get<any, any>('/list-views', { params: { entity_type, view_kind, client } }),

  // 列出全部视图（视图编排页用）
  list: () => http.get<any, any>('/list-views'),

  // 可用字段池
  availableFields: (entity_type: ListViewEntityType) =>
    http.get<any, any>('/list-views/available-fields', { params: { entity_type } }),

  // 可参与筛选 / 排序的字段（视图编排页配筛选条件用）
  filterableFields: (entity_type: ListViewEntityType) =>
    http.get<any, any>('/list-views/filterable-fields', { params: { entity_type } }),

  // 更新（admin）
  // fields 里只提交 code + 覆盖项（label/formatter 留空表示继承字段库）
  update: (id: number, data: { name?: string; fields?: any[]; filters?: any[]; sorts?: any[] }) =>
    http.put<any, any>(`/list-views/${id}`, data),

  // 设为默认（admin）
  setDefault: (id: number) => http.post<any, any>(`/list-views/${id}/set-default`),

  // 新建视图（admin）
  create: (data: {
    entity_type: ListViewEntityType
    name: string
    view_kind?: ListViewKind
    client?: ListViewClient
    fields?: any[]
    filters?: any[]
    sorts?: any[]
    is_default?: boolean
  }) => http.post<any, any>('/list-views', data),

  // 复制视图（admin）—— 后端自动加「副本」后缀
  duplicate: (id: number) => http.post<any, any>(`/list-views/${id}/duplicate`),

  // 删除视图（admin）—— 系统视图不可删
  deleteView: (id: number) => http.delete<any, any>(`/list-views/${id}`)
}