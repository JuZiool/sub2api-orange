import type { ApiKey, Group, PaginatedResponse } from '@/types'

// Orange 特有：管理员保留完整配置，状态只用于展示，不在查询时修剪。
export type AdminChainMode = 'none' | 'fallback' | 'aggregate'
export type AdminChainState = 'available' | 'missing' | 'disabled' | 'no_permission' | 'scope_mismatch'
export interface AdminChainMember {
  group_id: number
  priority: number
  group: Group | null
  state: AdminChainState
}
export interface AdminKeyChain {
  api_key_id: number
  primary_group_id: number | null
  mode: AdminChainMode
  members: AdminChainMember[]
  revision: string
  constraints: { max_group_count: number }
}
export interface AdminKeyGroupOption {
  group: Group
  can_bind: boolean
  auto_grant: boolean
}
export interface AdminKeyGroupContext {
  items: AdminKeyGroupOption[]
  user_group_rates: Record<number, number>
}
export interface OrangeAdminApiKey extends ApiKey {
  orange_group_chain: AdminKeyChain
  orange_group_context?: AdminKeyGroupContext
}
export type AdminChainUpdate = {
  action: 'replace'
  mode: AdminChainMode
  group_ids: number[]
  expected_revision: string
} | { action: 'change_primary'; primary_group_id: number | null }
export interface AdminChainResult {
  api_key: OrangeAdminApiKey
  auto_granted_group_access: boolean
  granted_group_name?: string
  fallback_cleared: boolean
}
export type AdminKeysPage = PaginatedResponse<OrangeAdminApiKey>
