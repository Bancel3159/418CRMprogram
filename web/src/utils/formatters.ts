import { h, type VNode } from 'vue'
import { NTag } from 'naive-ui'
import { formatAmount, currencyLabel, currencyListLabel } from './currency'
import type { ResolvedField } from '@/api/modules'

// ============ P17 字段中心：公共渲染层 ============
//
// 以前 Players.vue 和 orders/List.vue 各写了一份 renderCellFor / formatByFormatter / getRaw，
// 逻辑还不一致（前者处理 extension.*，后者处理 raw_payload.* 和 lead_.*）。
// 这里合成一份 —— 字段定义由后端 field_definitions 给出，前端只负责「取值 + 格式化」。

// formatter 白名单（配置中心下拉用，admin 不能填前端不认识的 formatter）
export const FORMATTERS = [
  { value: 'default', label: '默认' },
  { value: 'datetime', label: '日期时间' },
  { value: 'date', label: '日期' },
  { value: 'number', label: '数字' },
  { value: 'money', label: '金额' },
  { value: 'currency_tag', label: '货币标签' },
  { value: 'currency_list', label: '货币列表' },
  { value: 'target_tag', label: '目标标签' },
  { value: 'paid_tag', label: '付费标签' },
  { value: 'lead_status_tag', label: '注册状态标签' },
  { value: 'order_status_tag', label: '订单状态标签' },
  { value: 'source_tag', label: '来源标签' },
  { value: 'attribution_tag', label: '归属状态标签' },
  { value: 'first_charge_tag', label: '首充标签' },
  { value: 'user_list', label: '人员列表' }
]

// 空值占位
export const EMPTY_CELL = '—'

/**
 * 按路径取值：'game.code' → obj.game.code
 */
export function getByPath(obj: any, path: string): any {
  if (!path || obj === null || obj === undefined) return undefined
  if (typeof obj === 'object' && path in obj) return obj[path]
  const parts = path.split('.')
  let cur: any = obj
  for (const p of parts) {
    if (cur === null || cur === undefined) return undefined
    cur = cur[p]
  }
  return cur
}

/**
 * 取字段的原始值。
 *
 * 三种来源：
 *   - extension.<key>  → row.extension[key]（扩展字段，值在 leads.extension JSONB）
 *   - raw_payload.<key> → row.raw_payload[key]（订单回传原始字段）
 *   - 其它              → 按后端给的 source_key 路径取（实体列 / 聚合字段）
 */
export function getFieldValue(row: any, f: ResolvedField): any {
  if (f.code.startsWith('extension.')) {
    return row?.extension?.[f.code.substring('extension.'.length)]
  }
  if (f.code.startsWith('raw_payload.')) {
    return row?.raw_payload?.[f.code.substring('raw_payload.'.length)]
  }
  return getByPath(row, f.source_key || f.code)
}

/**
 * 取到的是对象时，取它的展示名（real_name / username / name / label / code）
 */
export function pickObjectLabel(v: any): any {
  if (v && typeof v === 'object' && !Array.isArray(v)) {
    return v.real_name || v.username || v.name || v.label || v.code || EMPTY_CELL
  }
  return v
}

const LEAD_STATUS_MAP: Record<string, string> = {
  pending: '等待对接',
  claimed: '已对接',
  archived: '已流失'
}

const ORDER_STATUS_MAP: Record<string, { t: string; l: string }> = {
  paid: { t: 'success', l: '已支付' },
  refunded: { t: 'default', l: '已退款' },
  pending: { t: 'warning', l: '待支付' },
  cancelled: { t: 'error', l: '已取消' }
}

/**
 * 按 formatter 渲染单元格值
 */
export function formatByFormatter(fmt: string, val: any, code: string, row: any): VNode | string | number {
  switch (fmt) {
    case 'datetime':
      return new Date(val).toLocaleString('zh-CN', { hour12: false })
    case 'date':
      return new Date(val).toLocaleDateString('zh-CN')
    case 'number':
      return typeof val === 'number' ? val.toLocaleString('zh-CN') : String(val)
    case 'money':
      // 金额只显示数字，货币单独一列（currency_list / currency_tag）
      return formatAmount(val)
    case 'currency_list': {
      const list = Array.isArray(val) ? (val as string[]) : []
      return currencyListLabel(list) || EMPTY_CELL
    }
    case 'currency_tag':
      // 币种显示「名称(符号)」，取不到注册表就退回 code
      return currencyLabel(val as string) || (val ? String(val) : EMPTY_CELL)
    case 'target_tag':
      return h(NTag, { size: 'small', type: val === 'target' ? 'success' : 'default' }, () =>
        val === 'target' ? '目标' : '非目标'
      )
    case 'paid_tag':
      return h(NTag, { size: 'small', type: val ? 'success' : 'default' }, () => (val ? '已付' : '未付'))
    case 'lead_status_tag':
      return h(NTag, { size: 'small' }, () => LEAD_STATUS_MAP[val as string] || String(val))
    case 'order_status_tag': {
      const m = ORDER_STATUS_MAP[val as string]
      return h(NTag, { size: 'small', type: (m?.t as any) || 'default' }, () => m?.l || String(val))
    }
    case 'source_tag': {
      const map: Record<string, { t: string; l: string }> = {
        manual: { t: 'info', l: '手动' },
        api: { t: 'info', l: 'API' },
        webhook: { t: 'info', l: 'Webhook' }
      }
      const m = map[val as string] || { t: 'default', l: String(val) }
      return h(NTag, { type: m.t as any, size: 'small' }, () => m.l)
    }
    case 'attribution_tag': {
      const map: Record<string, { t: string; l: string }> = {
        auto_attributed: { t: 'success', l: '自动' },
        manual_attributed: { t: 'success', l: '人工' },
        pending_attribution: { t: 'warning', l: '待绑定' }
      }
      const m = map[val as string] || { t: 'default', l: String(val) }
      return h(NTag, { type: m.t as any, size: 'small' }, () => m.l)
    }
    case 'first_charge_tag':
      return h(NTag, { size: 'small', type: val ? 'success' : 'default' }, () => (val ? '首单' : '否'))
    case 'user_list': {
      // creator_names / claimer_names —— 后端给花名数组；老数据只有 id 时退化成"N 人"
      const list = (Array.isArray(val) ? val : (row?.[code] as any[])) as (string | number)[] | undefined
      if (!list || list.length === 0) return EMPTY_CELL
      const names = list.filter((v) => typeof v === 'string')
      if (names.length === list.length) return names.join('、')
      return `${list.length} 人`
    }
    default:
      return pickObjectLabel(val)
  }
}

/**
 * 给一个字段构造 naive-ui 的 render 函数
 */
export function buildRender(f: ResolvedField): (row: any) => VNode | string | number {
  const fmt = f.formatter || 'default'
  return (row: any) => {
    const raw = getFieldValue(row, f)
    if (raw === undefined || raw === null || raw === '') return EMPTY_CELL
    if (fmt === 'user_list') return formatByFormatter(fmt, raw, f.code, row)
    return formatByFormatter(fmt, raw, f.code, row)
  }
}
