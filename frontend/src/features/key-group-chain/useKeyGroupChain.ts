// Orange 特有：分组链表单、可见配置快照与提交校验。
import { reactive } from 'vue'
import { useAppStore } from '@/stores/app'
import type { ApiKey, Group } from '@/types'
import {
  fallbackGroupOf,
  isAggregatedKey,
  sortedKeyGroups
} from './chain'
import {
  clearStagedKeyGroupChain,
  getKeyGroupChain,
  setKeyGroupChain,
  stageKeyGroupChain
} from './api'
import type {
  KeyGroupChainFormState,
  KeyGroupChainKey,
  TranslateKey
} from './types'

/** 分组链表单状态（由 KeyGroupChainFormFields 维护；提交前由 prepare 读取）。 */
export const keyGroupChainForm = reactive<KeyGroupChainFormState>({
  fallbackGroupId: null,
  aggregateMode: false,
  aggregateGroupIds: [],
  /** 当前弹窗是否为编辑模式（决定提交成功后按 update 还是 create 回写链）。 */
  isEdit: false,
  /** 当前编辑的密钥 id（关闭弹窗后上游会清空 selectedKey，这里提前记住）。 */
  editKeyId: null as number | null
})

// 详情只包含当前可见成员。未编辑分组时省略整个配置，以免误删临时停用的成员。
let generation = 0
let baseline: string | null = null

function signature(primary: number | null): string {
  const { aggregateMode, aggregateGroupIds, fallbackGroupId } = keyGroupChainForm
  return JSON.stringify([primary, aggregateMode, aggregateMode ? aggregateGroupIds : fallbackGroupId])
}

export function resetKeyGroupChainForm(): void {
  generation++
  baseline = null
  clearStagedKeyGroupChain()
  keyGroupChainForm.fallbackGroupId = null
  keyGroupChainForm.aggregateMode = false
  keyGroupChainForm.aggregateGroupIds = []
  keyGroupChainForm.isEdit = false
  keyGroupChainForm.editKeyId = null
}

/**
 * Orange 特有：按列表行初始化链状态。
 * 列表响应里的链字段只用于首屏占位，权威数据由 hydrateKeyGroupChain 按接口回填。
 */
export function initKeyGroupChainFormFromKey(key: ApiKey): void {
  generation++
  const chainKey = key as KeyGroupChainKey
  const aggregate = isAggregatedKey(chainKey)
  keyGroupChainForm.isEdit = true
  keyGroupChainForm.editKeyId = key.id
  keyGroupChainForm.aggregateMode = aggregate
  keyGroupChainForm.aggregateGroupIds = aggregate
    ? sortedKeyGroups(chainKey).map((entry) => entry.group_id)
    : key.group_id
      ? [key.group_id]
      : []
  keyGroupChainForm.fallbackGroupId = fallbackGroupOf(chainKey)?.group_id ?? null
  baseline = signature(key.group_id)
}

/**
 * Orange 特有：编辑弹窗打开后按 GET /keys/:id/group-chain 回填分组链。
 * 接口不可用时保留列表字段的回填结果，弹窗仍可正常使用。
 *
 * 后端在读取链时会剔除用户已无权限的成员、必要时把第一个可用成员提升为主分组并写回数据库，
 * 前端按返回的 members 原样回填即可（不做可用性判定，也不弹提示）。
 *
 * @param key 正在编辑的密钥
 * @param isStillEditing 用于丢弃过期响应（用户已关闭弹窗或改选其它密钥）
 * @param setPrimaryGroupId 回填主分组到上游 formData.group_id
 */
export async function hydrateKeyGroupChain(
  key: ApiKey,
  isStillEditing: () => boolean,
  setPrimaryGroupId: (groupId: number | null) => void
): Promise<void> {
  const request = ++generation
  const initial = signature(key.group_id)
  try {
    const chain = await getKeyGroupChain(key.id)
    if (request !== generation || !isStillEditing() || signature(key.group_id) !== initial) return
    const members = [...(chain.members ?? [])].sort((a, b) => a.priority - b.priority)
    const primaryId = members[0]?.group_id ?? key.group_id ?? null
    if (chain.mode === 'aggregate' && members.length > 1) {
      keyGroupChainForm.aggregateMode = true
      keyGroupChainForm.aggregateGroupIds = members.map((member) => member.group_id)
      keyGroupChainForm.fallbackGroupId = null
      baseline = signature(primaryId)
      setPrimaryGroupId(primaryId)
      return
    }
    const fallbackId =
      chain.mode === 'fallback' && members.length === 2
        ? (members.find((member) => member.group_id !== primaryId)?.group_id ?? null)
        : null
    keyGroupChainForm.aggregateMode = false
    keyGroupChainForm.fallbackGroupId = fallbackId
    keyGroupChainForm.aggregateGroupIds = primaryId === null ? [] : [primaryId]
    baseline = signature(primaryId)
    setPrimaryGroupId(primaryId)
  } catch (error) {
    // 接口不可用时保留列表字段的回填结果，弹窗仍可正常使用
    console.error('Failed to load key group chain:', error)
  }
}

/**
 * Orange 特有：提交前校验分组链并暂存待写入的链。
 * 返回 false 表示校验失败（已弹出错误提示），调用方应中止提交。
 *
 * 校验顺序与历史行为一致：先兜底分组（非聚合模式），再聚合链（至少 2 组、同平台、无重复）。
 */
export function prepareKeyGroupChainSubmit(
  formData: { group_id: number | null },
  groups: Group[],
  t: TranslateKey
): boolean {
  const appStore = useAppStore()
  const state = keyGroupChainForm
  generation++
  clearStagedKeyGroupChain()
  if (state.isEdit && baseline === signature(formData.group_id)) {
    stageKeyGroupChain({ kind: 'edit', keyId: state.editKeyId, preserveGroups: true })
    return true
  }

  // 兜底分组和聚合模式共用后端的平台、订阅类型约束。
  if (!state.aggregateMode && state.fallbackGroupId !== null) {
    const primary = groups.find((group) => group.id === formData.group_id)
    const fallback = groups.find((group) => group.id === state.fallbackGroupId)
    if (
      !primary ||
      !fallback ||
      primary.id === fallback.id ||
      primary.platform !== fallback.platform ||
      primary.subscription_type !== fallback.subscription_type
    ) {
      appStore.showError(t('orangeKeyGroupChain.fallbackGroupInvalid'))
      return false
    }
  }

  // 聚合链校验：至少 2 组、同平台、无重复
  let aggregateGroupIds: number[] | undefined
  if (state.aggregateMode) {
    const ids = state.aggregateGroupIds.filter((id): id is number => id !== null)
    if (new Set(ids).size !== ids.length) {
      appStore.showError(t('keys.aggregateGroupDuplicate'))
      return false
    }
    if (ids.length < 2) {
      appStore.showError(t('keys.aggregateGroupTooFew'))
      return false
    }
    const selected = ids.map((id) => groups.find((group) => group.id === id))
    if (selected.some((group) => !group || group.platform !== selected[0]?.platform)) {
      appStore.showError(t('keys.aggregateGroupPlatformMismatch'))
      return false
    }
    if (selected.some((group) => group?.subscription_type !== selected[0]?.subscription_type)) {
      appStore.showError(t('keys.groupChain.invalidSubscriptionType'))
      return false
    }
    aggregateGroupIds = ids
  }

  if (aggregateGroupIds) formData.group_id = aggregateGroupIds[0]
  if (formData.group_id === null) return false
  const ids = aggregateGroupIds ?? [formData.group_id]
  if (!aggregateGroupIds && state.fallbackGroupId !== null) ids.push(state.fallbackGroupId)
  if (ids.length > 1 || (state.isEdit && baseline !== null)) {
    stageKeyGroupChain({
      kind: state.isEdit ? 'edit' : 'create',
      keyId: state.editKeyId,
      chain: { group_ids: ids, mode: aggregateGroupIds ? 'aggregate' : 'fallback' }
    })
  }
  return true
}

/** 列表切主组和更新兜底在一次链事务内完成；无兜底仍走原有更新。 */
export async function handleKeyGroupChainGroupChange(
  key: ApiKey,
  newGroupId: number | null,
  groups: Group[],
  refresh: () => void,
  t: TranslateKey
): Promise<boolean> {
  const appStore = useAppStore()
  // 列表操作不属于任何一次弹窗提交：先丢弃可能残留的暂存链，避免误写到本 Key。
  clearStagedKeyGroupChain()
  const fallbackEntry = fallbackGroupOf(key as KeyGroupChainKey)
  if (!fallbackEntry || key.group_id === newGroupId) return false

  const primary = groups.find((group) => group.id === newGroupId)
  const fallback =
    groups.find((group) => group.id === fallbackEntry.group_id) ?? fallbackEntry.group
  if (!primary || newGroupId === null) {
    appStore.showError(t('keys.failedToChangeGroup'))
    return true
  }
  const fallbackCleared =
    !fallback ||
    primary.id === fallback.id ||
    primary.platform !== fallback.platform ||
    primary.subscription_type !== fallback.subscription_type
  try {
    await setKeyGroupChain(
      key.id,
      fallbackCleared ? [newGroupId] : [newGroupId, fallbackEntry.group_id],
      'fallback'
    )
  } catch (error: any) {
    appStore.showError(error?.response?.data?.detail || t('keys.groupChain.saveFailed'))
    return true
  }
  appStore.showSuccess(
    t(fallbackCleared ? 'keys.groupChangedFallbackClearedSuccess' : 'keys.groupChangedSuccess')
  )
  refresh()
  return true
}

/**
 * Orange 特有：兜底分组下拉选中后的保存动作（列表分组列的兜底行）。
 * 与历史行为一致：与当前兜底相同则静默返回；主分组为空时不处理；失败只提示。
 */
export async function saveFallbackGroupSelection(
  key: ApiKey,
  groupId: number | null,
  refresh: () => void,
  t: TranslateKey
): Promise<void> {
  const appStore = useAppStore()
  // 列表操作不属于任何一次弹窗提交：先丢弃可能残留的暂存链，避免误写到本 Key。
  clearStagedKeyGroupChain()
  const currentFallbackId = fallbackGroupOf(key as KeyGroupChainKey)?.group_id ?? null
  if (currentFallbackId === groupId) return
  if (key.group_id === null) return
  try {
    await setKeyGroupChain(key.id, groupId === null ? [] : [key.group_id, groupId], 'fallback')
    appStore.showSuccess(t('keys.fallbackGroupChangedSuccess'))
    refresh()
  } catch (error) {
    appStore.showError(t('keys.failedToChangeFallbackGroup'))
  }
}
