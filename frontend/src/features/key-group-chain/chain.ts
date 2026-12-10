/**
 * Orange 特有：密钥分组链的纯函数工具。
 *
 * 与后端 dto.APIKey 约定（见 backend/internal/handler/dto/orange_api_key_group_chain_types.go）：
 * - `groups` 是链上成员（含链首），按 priority 升序，链首即 api_keys.group_id；
 * - `group_chain_mode` 区分普通 Key / 兜底分组 / 聚合密钥，链长 2 的兜底链与
 *   两组的聚合链只能靠该字段区分。
 */
import type { ApiKeyGroupEntry, GroupOptionView, KeyGroupChainKey } from './types'

/** 聚合密钥：意图为聚合且链上分组多于 1 个（兜底链同样是 2 个成员，只能靠 mode 区分）。 */
export const isAggregatedKey = (key: KeyGroupChainKey): boolean =>
  key.group_chain_mode === 'aggregate' && (key.groups?.length ?? 0) > 1

/** 链上分组按优先级升序，链首（主分组）恒为 priority 1。 */
export const sortedKeyGroups = (key: KeyGroupChainKey): ApiKeyGroupEntry[] =>
  [...(key.groups ?? [])].sort((a, b) => a.priority - b.priority)

/** Orange 特有：把成员移动到目标位置，其余成员保留相对顺序，两个位置均从 0 开始。 */
export const moveAggregateGroupToPriority = (
  groupIds: number[],
  fromIndex: number,
  toIndex: number
): number[] | null => {
  if (
    groupIds.length < 2 ||
    groupIds.some((id) => !Number.isInteger(id) || id <= 0) ||
    new Set(groupIds).size !== groupIds.length ||
    !Number.isInteger(fromIndex) || fromIndex < 0 || fromIndex >= groupIds.length ||
    !Number.isInteger(toIndex) || toIndex < 0 || toIndex >= groupIds.length
  ) return null
  const next = [...groupIds]
  const [moved] = next.splice(fromIndex, 1)
  next.splice(toIndex, 0, moved)
  return next
}

/** 兜底分组：仅 group_chain_mode=fallback 且链长恰好 2 时存在，取非链首的那一项。 */
export const fallbackGroupOf = (key: KeyGroupChainKey): ApiKeyGroupEntry | null => {
  if (key.group_chain_mode !== 'fallback' || key.groups?.length !== 2) return null
  return key.groups.find((entry) => entry.group_id !== key.group_id) ?? null
}

/** Orange 特有：返回某个聚合优先级可替换到的分组（同平台、同订阅类型且不重复）。 */
export const aggregateGroupOptionsForPriority = (
  options: GroupOptionView[],
  groupIds: number[],
  groupIndex: number
): GroupOptionView[] => {
  if (!Number.isInteger(groupIndex) || groupIndex < 0 || groupIndex >= groupIds.length) return []
  const current = options.find((option) => option.value === groupIds[groupIndex])
  if (!current) return []
  const occupied = new Set(groupIds.filter((_, index) => index !== groupIndex))
  return options.filter(
    (option) =>
      option.platform === current.platform &&
      option.subscriptionType === current.subscriptionType &&
      (!occupied.has(option.value) || option.value === current.value)
  )
}

/** Orange 特有：替换聚合链指定优先级的分组，拒绝无效位置、重复分组或不足两组的链。 */
export const replaceAggregateGroupAtPriority = (
  groupIds: number[],
  groupIndex: number,
  nextGroupId: number
): number[] | null => {
  if (
    !Number.isInteger(groupIndex) ||
    groupIndex < 0 ||
    groupIndex >= groupIds.length ||
    groupIds.length < 2 ||
    !Number.isInteger(nextGroupId) ||
    nextGroupId <= 0
  ) {
    return null
  }
  const next = [...groupIds]
  next[groupIndex] = nextGroupId
  return new Set(next).size === next.length ? next : null
}
