import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import type { OrangeCheck, OrangeCheckHistory } from './api/orange'

export const checkColors = {
  passed: 'bg-emerald-500',
  partial: 'bg-amber-500',
  failed: 'bg-red-500',
  error: 'bg-violet-500',
  missing: 'bg-gray-300 dark:bg-dark-600',
  running: 'orange-status-color health-pending',
}

export type CheckState = keyof typeof checkColors
export const checkBadges: Record<CheckState, string> = {
  passed: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300',
  partial: 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300',
  failed: 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300',
  error: 'bg-violet-50 text-violet-700 dark:bg-violet-900/30 dark:text-violet-300',
  missing: 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300',
  running: 'bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300',
}
export type CheckSlot = { start: string; state: CheckState; check?: OrangeCheck }

export function checkState(check: OrangeCheck, now: number): CheckState {
  // 检测服务最长执行 45 分钟，容器中断后不应一直显示检测中。
  if (!check.finished_at) return now - Date.parse(check.round_at) > 45 * 60_000 ? 'error' : 'running'
  if (check.errors || !check.total) return 'error'
  if (check.passed === check.total) return 'passed'
  return check.passed ? 'partial' : 'failed'
}

export function buildCheckTimeline(history: OrangeCheckHistory, row: MonitorMatrixRow, coverage: MonitorCoverage, now = Date.now()) {
  const from = Date.parse(history.requested_start ?? coverage.requested_start)
  const end = history.requested_end ?? coverage.requested_end
  const to = end ? Date.parse(end) : from + 90 * 60_000
  const inWindow = (at: string) => Date.parse(at) >= from && Date.parse(at) < to
  const configured = history.group_ids?.includes(Number(row.group_id))
  const checks = (history.checks ?? []).filter(check => configured && check.group_id === row.group_id &&
    (!row.model || (row.model !== '__other__' && row.model === check.model)) && inWindow(check.round_at))
  const slots: CheckSlot[] = checks.map(check => ({ start: check.round_at, state: checkState(check, now), check }))
  // 按实际开跑的分钟匹配计划。手动加测和更改计划前的历史保留各自的真实时点。
  const minute = (at: string) => Math.floor(Date.parse(at) / 60_000)
  const observed = new Set(checks.map(check => minute(check.round_at)))
  if (configured && history.scheduled) {
    for (const start of history.planned ?? []) {
      if (inWindow(start) && !observed.has(minute(start))) slots.push({ start, state: 'missing' })
    }
  }
  slots.sort((a, b) => Date.parse(a.start) - Date.parse(b.start))
  const latest = [...slots].reverse().find(slot => slot.check)
  const status: CheckState | 'disabled' | 'paused' | 'waiting' =
    latest?.state ?? (!configured ? 'disabled' : history.scheduled ? 'waiting' : 'paused')
  return { slots, status, show: history.visible && (!row.model || !!latest), from, to }
}
