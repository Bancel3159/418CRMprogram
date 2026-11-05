// 金额 / 货币展示工具(follow 端)
//
// 与 web 端同一套规则:金额只显示数字,货币符号来自「币种注册表」。
import { currencyApi, type Currency } from '@/api/modules'

type CurrencyMap = Record<string, Currency>

let cache: CurrencyMap = {}
let loaded = false
let inflight: Promise<void> | null = null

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
      loaded = true
    })
    .finally(() => {
      inflight = null
    })
  return inflight
}

export function currencySymbol(code?: string | null): string {
  if (!code) return ''
  return cache[code]?.symbol || ''
}

export function currencyName(code?: string | null): string {
  if (!code) return ''
  return cache[code]?.name || code
}

export function currencyLabel(code?: string | null): string {
  if (!code) return ''
  const c = cache[code]
  if (!c) return code
  return c.symbol ? `${c.name}(${c.symbol})` : c.name
}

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
