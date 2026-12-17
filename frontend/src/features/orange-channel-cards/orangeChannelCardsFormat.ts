import type { MonitorCoverage, MonitorHealth, MonitorMatrixBucket, MonitorMatrixRow } from '@/api/channelMonitorV2'
import { healthScoreClass, formatMonitorMs, formatMonitorPercent } from '@/features/channel-monitor-v2/monitorFormat'

export type OrangeTimelineSlot = {
  start: string
  end: string
  bucket?: MonitorMatrixBucket
  state: 'data' | 'no-traffic' | 'coverage'
  healthClass: string
}

const WINDOW = 90 * 60 * 1000

export function buildOrangeTimeline(row: MonitorMatrixRow, coverage: MonitorCoverage): OrangeTimelineSlot[] {
  const step = Math.max(60, coverage.bucket_seconds || 300) * 1000
  const requestedEnd = Date.parse(coverage.requested_end || '')
  const fallbackEnd = Math.floor(Date.now() / step) * step + step
  const end = Number.isFinite(requestedEnd) ? requestedEnd : fallbackEnd
  const count = Math.max(1, Math.round(WINDOW / step))
  const starts = Array.from({ length: count }, (_, index) => end - WINDOW + index * step)
  const buckets = new Map((row.buckets || []).map((bucket) => [Math.floor(Date.parse(bucket.bucket_start) / step) * step, bucket]))
  const coveredFrom = Date.parse(coverage.coverage_start)
  const dataThrough = Date.parse(coverage.data_through)

  return starts.map((timestamp) => {
    const start = new Date(timestamp).toISOString()
    const bucket = buckets.get(timestamp)
    const covered = Number.isFinite(coveredFrom) && Number.isFinite(dataThrough) &&
      timestamp >= coveredFrom && timestamp + step <= dataThrough
    if (bucket) {
      return { start, end: new Date(timestamp + step).toISOString(), bucket, state: 'data', healthClass: healthScoreClass(bucket.health, 'overall', bucket.metrics.request_count) }
    }
    return {
      start,
      end: new Date(timestamp + step).toISOString(),
      state: covered ? 'no-traffic' : 'coverage',
      healthClass: 'health-unknown',
    }
  })
}

export function orangeHealthLabel(health: MonitorHealth, hasSamples: boolean, t: (key: string) => string): string {
  if (!hasSamples) return t('orangeChannelCards.sampleInsufficient')
  switch (health.overall) {
    case 'healthy': return t('orangeChannelCards.healthy')
    case 'warning': return t('orangeChannelCards.warning')
    case 'critical': return t('orangeChannelCards.critical')
    default: return t('orangeChannelCards.unknown')
  }
}

export function orangeSuccessRate(_health: MonitorHealth, errorRate: number, hasSamples: boolean): string {
  return hasSamples ? formatMonitorPercent(1 - errorRate) : '-'
}

export function orangeAverageTtft(health: MonitorHealth, averageMs: number | null, hasSamples: boolean): string {
  return hasSamples && averageMs != null && health.ttft !== 'unknown' ? formatMonitorMs(averageMs) : '-'
}

export function orangeCacheRate(health: MonitorHealth, rate: number, hasSamples: boolean): string {
  return hasSamples && health.cache !== 'unknown' ? formatMonitorPercent(rate) : '-'
}

export function orangeHasSamples(row: Pick<MonitorMatrixRow, 'metrics' | 'health'>, admin: boolean): boolean {
  if (admin) return row.metrics.request_count > 0
  return row.health.overall !== 'unknown' || row.health.score != null
}
