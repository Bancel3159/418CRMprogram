import { ref } from 'vue'
import { gameApi, dictApi } from '@/api/modules'

// ============ 公共下拉选项(游戏 / 渠道) ============
// 模块级单例:多个页面共用一份,避免每个页面重复请求
//
// 说明:
//   - 游戏下拉 value = game.id,lead 列表接口用 game_id 过滤
//   - 渠道下拉 value = dict.code(lead.channel 存的就是字典 code,见 desktop-lead LeadNew.vue)

const gameOptions = ref<{ label: string; value: number }[]>([])
const channelOptions = ref<{ label: string; value: string }[]>([])
let loaded = false
let loadingPromise: Promise<void> | null = null

export function useOptions() {
  async function loadOptions(force = false): Promise<void> {
    if (loaded && !force) return
    if (loadingPromise) return loadingPromise

    loadingPromise = (async () => {
      try {
        const games: any = await gameApi.list({ page: 1, page_size: 100 })
        gameOptions.value = (games.data?.list || [])
          .filter((g: any) => g.status !== 'disabled')
          .map((g: any) => ({ label: `${g.code} - ${g.name}`, value: g.id }))
      } catch {
        gameOptions.value = []
      }

      try {
        const resp: any = await dictApi.list({ category: 'channel' })
        channelOptions.value = (resp.data || [])
          .filter((d: any) => d.status !== 'disabled')
          .map((d: any) => ({ label: d.label, value: d.code }))
      } catch {
        channelOptions.value = []
      }

      loaded = true
    })()

    try {
      await loadingPromise
    } finally {
      loadingPromise = null
    }
  }

  return { gameOptions, channelOptions, loadOptions }
}
