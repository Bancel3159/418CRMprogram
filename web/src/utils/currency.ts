// 金额 / 货币展示工具
//
// 规则(2026-11-05):
//   - 金额**只显示数字**,不再硬编码 ¥ / CNY
//   - 币种信息由「币种注册表」(后端 /currencies)解析:code → 名称 + 符号
//   - 看板 / 订单列表 / 玩家详情 共用这一份注册表
import { currencyApi, type Currency } from '@/api/modules'

type CurrencyMap = Record<string, Currency>

let cache: CurrencyMap = {}
let loaded = false
let inflight: Promise<void> | null = null

/** 加载币种注册表(并发只发一次) */
export function loadCurrencies(force = false): Promise<void> {
  if (loaded && !force) return Promise.resolve()
  if (inflight) return inflight
  inflight = currencyApi
    .list()
    .then((resp: any) => {
      const list = (resp?.data || []) as Currency[]
      const map: CurrencyMap = {}
      for (const c of list) map[c.code] = c
      cache = map
      loaded = true
    })
    .catch(() => {
      // 拉取失败不阻塞页面:退化成显示 code
      loaded = true
    })
    .finally(() => {
      inflight = null
    })
  return inflight
}

/** 币种符号(取不到就返回空串) */
export function currencySymbol(code?: string | null): string {
  if (!code) return ''
  return cache[code]?.symbol || ''
}

/** 币种名称(取不到就返回 code) */
export function currencyName(code?: string | null): string {
  if (!code) return ''
  return cache[code]?.name || code
}

/** 币种完整描述:美元($) */
export function currencyLabel(code?: string | null): string {
  if (!code) return ''
  const c = cache[code]
  if (!c) return code
  return c.symbol ? `${c.name}(${c.symbol})` : c.name
}

/** 多币种汇总:美元($) / 欧元(€) */
export function currencyListLabel(codes?: string[] | null): string {
  if (!codes || codes.length === 0) return ''
  return codes.map(c => currencyLabel(c)).join(' / ')
}

/** 金额格式化:纯数字 + 千分位,不带任何符号 */
export function formatAmount(v: any, digits = 2): string {
  const n = Number(v || 0)
  if (!isFinite(n)) return '0'
  return n.toLocaleString('zh-CN', { minimumFractionDigits: digits, maximumFractionDigits: digits })
}

/** 金额 + 币种符号:1,234.56 $ */
export function formatAmountWithCurrency(v: any, code?: string | null, digits = 2): string {
  const sym = currencySymbol(code)
  return sym ? `${formatAmount(v, digits)} ${sym}` : formatAmount(v, digits)
}
