import type { MonitorCoverage, MonitorMatrixBucket, MonitorMatrixRow } from '@/api/channelMonitorV2'
import { formatMonitorMs } from '@/features/channel-monitor-v2/monitorFormat'
import { channelRange } from './orangeChannelRanges'

export type OrangeTimelineSlot = {
  start: string
  end: string
  bucket?: MonitorMatrixBucket
  state: 'data' | 'no-traffic' | 'coverage'
  healthClass: string
}

function timelineWindow(coverage: MonitorCoverage) {
  const { seconds, slots } = channelRange(coverage.bucket_seconds)
  const step = seconds * 1000
  const requestedEnd = Date.parse(coverage.requested_end || '')
  const end = Number.isFinite(requestedEnd) ? requestedEnd : Date.parse(coverage.requested_start) + slots * step
  return { step, slots, end, start: end - slots * step }
}

export function buildOrangeTimeline(row: MonitorMatrixRow, coverage: MonitorCoverage): OrangeTimelineSlot[] {
  const { step, slots, start, end } = timelineWindow(coverage)
  if (!Number.isFinite(end)) return []
  const starts = Array.from({ length: slots }, (_, index) => start + index * step)
  const buckets = new Map((row.buckets || []).map((bucket) => [Math.floor(Date.parse(bucket.bucket_start) / step) * step, bucket]))
  const coveredFrom = Date.parse(coverage.coverage_start)
  const dataThrough = Date.parse(coverage.data_through)

  return starts.map((timestamp) => {
    const start = new Date(timestamp).toISOString()
    const bucket = buckets.get(timestamp)
    const covered = Number.isFinite(coveredFrom) && Number.isFinite(dataThrough) &&
      timestamp >= coveredFrom && timestamp + step <= dataThrough
    if (bucket) {
      return { start, end: new Date(timestamp + step).toISOString(), bucket, state: 'data', healthClass: 'health-' + bucket.health.overall }
    }
    return {
      start,
      end: new Date(timestamp + step).toISOString(),
      state: covered ? 'no-traffic' : 'coverage',
      healthClass: covered ? 'health-idle' : 'health-pending',
    }
  })
}

type MetricSource = Pick<MonitorMatrixRow, 'metrics' | 'health'> & Partial<Pick<MonitorMatrixRow, 'buckets'>>

// V2 seeds empty group/model rows. A returned bucket is itself a traffic signal,
// even when the user's counts are redacted or the health threshold is not met.
export function orangeHasSamples(row: MetricSource): boolean {
  return !('buckets' in row) || Boolean(row.buckets?.length)
}

export function rowStatus(row: MonitorMatrixRow, coverage: MonitorCoverage) {
  if (orangeHasSamples(row)) return row.health.overall
  const { start, end, step } = timelineWindow(coverage)
  return coverage.coverage_complete || (Date.parse(coverage.data_through) >= end - step && Date.parse(coverage.coverage_start) <= start)
    ? 'noTraffic' : 'coverage'
}

const percent = new Intl.NumberFormat('en', { style: 'percent', maximumFractionDigits: 2 })
export function metricsFor(row: MetricSource) {
  const { error_rate, cache_rate, ttft } = row.metrics
  const present = orangeHasSamples(row)
  const avg = ttft?.avg_ms
  return {
    success: present && Number.isFinite(error_rate) ? percent.format(1 - error_rate) : '—',
    cache: present && Number.isFinite(cache_rate) ? percent.format(cache_rate) : '—',
    ttft: present && avg != null && Number.isFinite(avg)
      ? (avg >= 1000 ? (avg / 1000).toFixed(2) + 's' : formatMonitorMs(avg)) : '—',
  }
}
