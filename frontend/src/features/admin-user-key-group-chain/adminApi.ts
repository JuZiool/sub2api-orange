// Orange 特有：仅包装本弹窗的读写，其余管理员 API 原样透传。
import { reactive } from 'vue'
import { adminAPI as upstream } from '@/api/admin'
import { getAdminOrangeKeyGroupOptions, getAdminOrangeUserKeys } from '@/api/orange'
import { useAppStore } from '@/stores/app'
import { i18n } from '@/i18n'
import { saveAdminKeyChain } from './saveState'
import type { ApiKey } from '@/types'
import type { AdminKeyGroupContext, AdminKeysPage, OrangeAdminApiKey } from './types'

const errors = reactive(new Map<number, string>())
const versions = new Map<number, number>()
const contexts = new Map<number, { ids: Set<number>; context: AdminKeyGroupContext }>()
export const orangeAdminKeysError = (userId: number): string => errors.get(userId) ?? ''
export const orangeAdminUserRate = (key: ApiKey) => (key as OrangeAdminApiKey).orange_group_context?.user_group_rates[key.group_id ?? 0]

async function getUserApiKeys(userId: number): Promise<AdminKeysPage> {
  const version = (versions.get(userId) ?? 0) + 1
  versions.set(userId, version)
  errors.delete(userId)
  try {
    const [first, context] = await Promise.all([getAdminOrangeUserKeys(userId), getAdminOrangeKeyGroupOptions(userId)])
    const items = [...first.items]
    // 原弹窗没有分页控件，逐页加载完整列表，避免只展示前 20/100 条。
    for (let page = 2; page <= first.pages; page++) {
      if (versions.get(userId) !== version) return { ...first, items: [] }
      const next = await getAdminOrangeUserKeys(userId, page)
      items.push(...next.items)
    }
    const unique = [...new Map(items.map((key) => [key.id, key])).values()]
    if (versions.get(userId) !== version) return { ...first, items: [] }
    for (const key of unique) {
      key.orange_group_context = context
    }
    // 只保留近期用户的分组选项，不在模块中缓存密钥或其他凭据。
    contexts.delete(userId)
    contexts.set(userId, { ids: new Set(unique.map((key) => key.id)), context })
    if (contexts.size > 8) contexts.delete(contexts.keys().next().value!)
    return { ...first, items: unique }
  } catch (error: unknown) {
    if (versions.get(userId) === version) errors.set(userId, error instanceof Error ? error.message : (error as { message?: string })?.message ?? '')
    // 即使服务端没有错误文本，也必须标记加载失败，不能伪装为空列表。
    if (versions.get(userId) === version && !errors.get(userId)) errors.set(userId, 'load_failed')
    throw error
  }
}

export const adminAPI = {
  ...upstream,
  users: { ...upstream.users, getUserApiKeys },
  apiKeys: {
    ...upstream.apiKeys,
    async updateApiKeyGroup(id: number, groupId: number | null) {
      const result = await saveAdminKeyChain(id, { action: 'change_primary', primary_group_id: groupId })
      result.api_key.orange_group_context = [...contexts.values()].find((entry) => entry.ids.has(id))?.context
      if (result.fallback_cleared) useAppStore().showInfo(i18n.global.t('orangeAdminUserKeys.fallbackCleared'))
      return result
    }
  }
}
