import type { MonitorRange } from '@/api/channelMonitorV2'

// 与 V2 ParseFilter 的固定聚合粒度一致。按响应粒度渲染，避免切换期间给旧数据套用新范围。
export const channelRanges = [
  { range: '90m', seconds: 300, slots: 18 },
  { range: '24h', seconds: 3600, slots: 24 },
  { range: '7d', seconds: 43200, slots: 14 },
  { range: '30d', seconds: 86400, slots: 30 },
] as const satisfies ReadonlyArray<{ range: MonitorRange; seconds: number; slots: number }>

export function channelRange(seconds: number) {
  return channelRanges.find(item => item.seconds === seconds) ?? channelRanges[0]
}
