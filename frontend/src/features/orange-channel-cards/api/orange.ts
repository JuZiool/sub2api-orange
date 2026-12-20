import * as monitorV2 from '@/api/channelMonitorV2'
import { groupsAPI } from '@/api/admin/groups'
import { getAvailable } from '@/api/groups'
import { apiClient } from '@/api/client'
import type { MonitorFilter, MonitorRange } from '@/api/channelMonitorV2'

function monitorFilter(range: MonitorRange, groupIds: number[] = []): MonitorFilter {
  return { range, platforms: [], groupIds, models: [] }
}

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
  requested_start?: string
  requested_end?: string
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

export function getOrangeGroupMatrix(admin: boolean, range: MonitorRange, signal?: AbortSignal) {
  return monitorV2.getMatrix(monitorFilter(range), 'platform_group', admin, signal)
}

export function getOrangeGroupModels(admin: boolean, groupId: number, range: MonitorRange, signal?: AbortSignal) {
  return monitorV2.getMatrix(monitorFilter(range, [groupId]), 'platform_group_model', admin, signal)
}

export async function getOrangeGroupMultipliers(admin: boolean): Promise<Map<number, number>> {
  const groups = admin ? await groupsAPI.getAllIncludingInactive() : await getAvailable()
  return new Map(groups.map((group) => [group.id, group.rate_multiplier]))
}

export function getOrangeMonitorSnapshot(admin: boolean, range: MonitorRange, signal?: AbortSignal) {
  return monitorV2.getSnapshot(monitorFilter(range), admin, signal)
}
