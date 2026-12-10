/** Orange 特有：聚合密钥行的调序与分组替换，共用保存状态与服务端回显。 */
import { computed, ref, watch } from 'vue'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'
import { clearStagedKeyGroupChain, setKeyGroupChain } from './api'
import { isAggregatedKey, moveAggregateGroupToPriority, replaceAggregateGroupAtPriority, sortedKeyGroups } from './chain'
import type { ApiKeyGroupChain, KeyGroupChainKey, TranslateKey } from './types'

export function useAggregateGroupRow(getRow: () => ApiKey, refresh: () => void, t: TranslateKey) {
  const appStore = useAppStore()
  const saving = ref(false)
  const savedChain = ref<ApiKeyGroupChain | null>(null)
  // 父级刷新后，重新以列表响应为准。
  watch(getRow, () => { savedChain.value = null })

  const chainRow = computed<KeyGroupChainKey>(() => {
    const row = getRow()
    const chain = savedChain.value
    if (!chain || chain.api_key_id !== row.id) return row
    return {
      ...row,
      group_id: chain.primary_group_id,
      group: chain.members[0]?.group,
      groups: chain.members,
      group_chain_mode: chain.mode
    }
  })
  const sortedGroups = computed(() => sortedKeyGroups(chainRow.value))
  const sortedGroupIds = computed(() => sortedGroups.value.map((entry) => entry.group_id))
  const isAggregated = computed(() => isAggregatedKey(chainRow.value))

  async function save(groupIds: number[] | null, successKey: string): Promise<void> {
    if (saving.value) return
    if (!isAggregated.value || !groupIds) {
      appStore.showError(t('orangeKeyGroupChain.invalidChain'))
      return
    }
    if (groupIds.every((id, index) => id === sortedGroupIds.value[index])) return

    saving.value = true
    clearStagedKeyGroupChain()
    const keyId = getRow().id
    try {
      const chain = await setKeyGroupChain(keyId, groupIds, 'aggregate')
      if (getRow().id === keyId) savedChain.value = chain
      appStore.showSuccess(t(successKey))
      refresh()
    } catch (error: any) {
      appStore.showError(error?.response?.data?.detail || t('keys.groupChain.saveFailed'))
    } finally {
      saving.value = false
    }
  }

  function changePriority(groupIndex: number, priority: number): Promise<void> {
    return save(
      moveAggregateGroupToPriority(sortedGroupIds.value, groupIndex, priority - 1),
      'orangeKeyGroupChain.priorityChangedSuccess'
    )
  }

  function replaceGroup(groupIndex: number, groupId: number): Promise<void> {
    return save(
      replaceAggregateGroupAtPriority(sortedGroupIds.value, groupIndex, groupId),
      'orangeKeyGroupChain.groupChangedSuccess'
    )
  }

  return { chainRow, isAggregated, sortedGroups, sortedGroupIds, saving, changePriority, replaceGroup }
}
