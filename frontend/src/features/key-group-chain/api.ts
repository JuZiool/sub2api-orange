// Orange 特有：创建、编辑密钥和链共用请求，列表独立改组使用原有链事务。
import { apiClient, keysAPI as upstreamKeysAPI } from '@/api'
import type { ApiKeyGroupChain, KeyGroupChainIntent, OrangeKeyGroupWrite } from './types'

interface StagedKeyGroupChain {
  kind: 'create' | 'edit'
  keyId: number | null
  chain?: OrangeKeyGroupWrite
  preserveGroups?: boolean
}

let staged: StagedKeyGroupChain | null = null

export function stageKeyGroupChain(value: StagedKeyGroupChain): void {
  staged = value
}

export function clearStagedKeyGroupChain(): void {
  staged = null
}

/** Orange 特有：读取密钥的分组优先级链。 */
export async function getKeyGroupChain(id: number): Promise<ApiKeyGroupChain> {
  const { data } = await apiClient.get<ApiKeyGroupChain>(`/keys/${id}/group-chain`)
  return data
}

/** Orange 特有：保存密钥的分组优先级链（groupIds 有序，[0] = 新链首/主分组；[] = 清除链）。 */
export async function setKeyGroupChain(
  id: number,
  groupIds: number[],
  mode?: KeyGroupChainIntent
): Promise<ApiKeyGroupChain> {
  const { data } = await apiClient.put<ApiKeyGroupChain>(`/keys/${id}/group-chain`, {
    group_ids: groupIds,
    ...(mode ? { mode } : {})
  })
  return data
}

// 先取走本次提交的数据，再发起异步请求。保存失败由原表单统一处理并保持打开。
export const keysAPI: typeof upstreamKeysAPI = {
  ...upstreamKeysAPI,
  create: (...args) => {
    if (staged?.kind === 'create') {
      if (staged.chain) args[8] = staged.chain
      staged = null
    }
    return upstreamKeysAPI.create(...args)
  },
  update: (id, updates) => {
    if (staged?.kind !== 'edit' || staged.keyId !== id || !('group_id' in updates)) {
      return upstreamKeysAPI.update(id, updates)
    }
    const { chain, preserveGroups } = staged
    staged = null
    const payload = { ...updates, ...(chain ? { orange_group_chain: chain } : {}) }
    if (preserveGroups) delete payload.group_id
    return upstreamKeysAPI.update(id, payload)
  }
}
