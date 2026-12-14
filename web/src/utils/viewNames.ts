// 视图 / 实体 的友好名
//
// DB 里存的是「默认视图」这种技术叫法，客户看到的是页面 ——
// 这里做一层映射，列表页的视图切换器和字段库都用同一份。

// 视图的友好名 —— key = entity_type:client
export const VIEW_BASE: Record<string, string> = {
  'lead:web': '注册列表',
  'player:web': '玩家列表',
  'order:web': '订单列表',
  'follow_player:follow': '我的玩家'
}

/** 视图的显示名：默认视图 → 对应页面的叫法 */
export function viewFriendlyName(v: {
  entity_type: string
  client: string
  name: string
}): string {
  const base = VIEW_BASE[`${v.entity_type}:${v.client}`] || ''
  if (base && (v.name === '默认视图' || v.name === base)) return base
  return v.name
}

/** 数据表（实体）的显示名 */
export const ENTITY_LABEL: Record<string, string> = {
  lead: '注册表',
  player: '玩家表',
  follow_player: '后端表',
  order: '订单表',
  follow_record: '跟进记录表'
}

export function entityLabel(e: string): string {
  return ENTITY_LABEL[e] || e
}

/** 端（客户端）的显示名 */
export function clientLabel(c: string): string {
  if (c === 'lead') return '录入端'
  if (c === 'follow') return '后端'
  return 'web 后台'
}
