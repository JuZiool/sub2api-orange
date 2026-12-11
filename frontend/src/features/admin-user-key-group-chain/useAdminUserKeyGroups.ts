import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { saveAdminKeyChain, savingAdminKeys } from './saveState'
import type { ApiKey } from '@/types'
import type { GroupOptionView } from '@/features/key-group-chain/types'
import type { AdminChainMode, OrangeAdminApiKey } from './types'

// Orange 特有：每个卡片独立保存状态，不使用用户端表单的模块级暂存。
export function useAdminUserKeyGroups(getRow: () => ApiKey, refresh: () => void) {
  const { t } = useI18n()
  const app = useAppStore()
  const saved = ref<OrangeAdminApiKey | null>(null)
  const saving = computed(() => savingAdminKeys.has(getRow().id))
  let epoch = 0
  watch(getRow, () => { epoch++; saved.value = null })
  onUnmounted(() => { epoch++ })
  const row = computed(() => saved.value ?? getRow() as OrangeAdminApiKey)
  const chain = computed(() => row.value.orange_group_chain)
  const context = computed(() => row.value.orange_group_context)
  const rates = computed(() => context.value?.user_group_rates ?? {})
  const options = computed<GroupOptionView[]>(() => (context.value?.items ?? [])
    .filter((option) => option.can_bind)
    .map(({ group }) => ({
      value: group.id, label: group.name, description: group.description ?? null,
      rate: group.rate_multiplier, userRate: rates.value[group.id] ?? null,
      peakRateEnabled: group.peak_rate_enabled, peakStart: group.peak_start,
      peakEnd: group.peak_end, peakRateMultiplier: group.peak_rate_multiplier,
      platform: group.platform, subscriptionType: group.subscription_type
    })))

  async function save(mode: AdminChainMode, ids: number[], revision = chain.value?.revision): Promise<boolean> {
    if (saving.value || !revision) return false
    const version = epoch
    const original = row.value
    try {
      const result = await saveAdminKeyChain(original.id, { action: 'replace', mode, group_ids: ids, expected_revision: revision })
      if (version !== epoch) return false
      saved.value = { ...result.api_key, orange_group_context: original.orange_group_context }
      app.showSuccess(result.auto_granted_group_access
        ? t('admin.users.groupChangedWithGrant', { group: result.granted_group_name })
        : t('orangeAdminUserKeys.saved'))
      refresh()
      return true
    } catch (error: unknown) {
      if (version === epoch) app.showError((error as { message?: string })?.message || t('orangeAdminUserKeys.saveFailed'))
      return false
    }
  }
  return { row, chain, context, rates, options, saving, save }
}
