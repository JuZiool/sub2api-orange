import * as monitorV2 from '@/api/channelMonitorV2'
import { groupsAPI } from '@/api/admin/groups'
import { getAvailable } from '@/api/groups'
import { apiClient } from '@/api/client'
import type { MonitorFilter } from '@/api/channelMonitorV2'

const baseFilter: MonitorFilter = { range: '90m', platforms: [], groupIds: [], models: [] }

export interface OrangeCheck {
  group_id: number
  round_at: string
  started_at: string
  finished_at?: string
  model: string
  effort: string
  manual: boolean
  total: number
  passed: number
  errors: number
}

export interface OrangeCheckHistory {
  visible: boolean
  scheduled: boolean
  group_ids?: number[]
  planned?: string[]
  checks?: OrangeCheck[]
}

export async function getOrangeCheckHistory(admin: boolean, signal: AbortSignal) {
  const url = (admin ? '/admin' : '') + '/orange/downgrade-test/history'
  const { data } = await apiClient.get<OrangeCheckHistory>(url, { signal })
  return data
}

export function getOrangeGroupMatrix(admin: boolean, signal?: AbortSignal) {
  return monitorV2.getMatrix(baseFilter, 'platform_group', admin, signal)
}

export function getOrangeGroupModels(admin: boolean, groupId: number, signal?: AbortSignal) {
  const filter = { ...baseFilter, groupIds: [groupId] }
  return monitorV2.getMatrix(filter, 'platform_group_model', admin, signal)
}

export async function getOrangeGroupMultipliers(admin: boolean): Promise<Map<number, number>> {
  const groups = admin ? await groupsAPI.getAllIncludingInactive() : await getAvailable()
  return new Map(groups.map((group) => [group.id, group.rate_multiplier]))
}

export function getOrangeMonitorSnapshot(admin: boolean, signal?: AbortSignal) {
  return monitorV2.getSnapshot(baseFilter, admin, signal)
}
