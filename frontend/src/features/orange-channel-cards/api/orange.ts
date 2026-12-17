import * as monitorV2 from '@/api/channelMonitorV2'
import { groupsAPI } from '@/api/admin/groups'
import { getAvailable } from '@/api/groups'
import type { MonitorFilter, MonitorMatrixGroupBy } from '@/api/channelMonitorV2'
import type { Group } from '@/types'

const baseFilter: MonitorFilter = { range: '90m', platforms: [], groupIds: [], models: [] }

export function getOrangeGroupMatrix(admin: boolean, signal?: AbortSignal) {
  return monitorV2.getMatrix(baseFilter, 'platform_group', admin, signal)
}

export function getOrangeGroupModels(admin: boolean, groupId: number, signal?: AbortSignal) {
  const filter = { ...baseFilter, groupIds: [groupId] }
  return monitorV2.getMatrix(filter, 'platform_group_model' as MonitorMatrixGroupBy, admin, signal)
}

export async function getOrangeGroupMultipliers(admin: boolean): Promise<Map<number, number>> {
  const groups = admin ? await groupsAPI.getAllIncludingInactive() : await getAvailable()
  return new Map((groups as Group[]).map((group) => [group.id, group.rate_multiplier]))
}

export function getOrangeMonitorSnapshot(admin: boolean, signal?: AbortSignal) {
  return monitorV2.getSnapshot(baseFilter, admin, signal)
}
