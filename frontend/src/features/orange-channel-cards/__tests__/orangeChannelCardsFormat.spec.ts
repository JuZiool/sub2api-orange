import { describe, expect, it } from 'vitest'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import { buildOrangeTimeline, orangeHasSamples } from '../orangeChannelCardsFormat'

const coverage: MonitorCoverage = {
  requested_start: '2026-12-17T08:00:00.000Z',
  requested_end: '2026-12-17T09:30:00.000Z',
  coverage_start: '2026-12-17T08:10:00.000Z',
  data_through: '2026-12-17T09:20:00.000Z',
  computed_at: '2026-12-17T09:21:00.000Z',
  aggregation_lag_seconds: 60,
  coverage_complete: false,
  bucket_seconds: 300,
}

function row(buckets: MonitorMatrixRow['buckets'] = []): MonitorMatrixRow {
  return {
    platform: 'openai', group_id: 4, group_name: '测试分组', buckets,
    metrics: { success_requests: 0, error_requests: 0, request_count: 0, token_count: 0, rpm: 0, tpm: 0, error_rate: 0, cache_rate: 0, cache_rate_numerator: 0, cache_rate_denominator: 0, ttft: { sample_count: 0, p50_ms: null, p95_ms: null, avg_ms: null }, duration: { sample_count: 0, p50_ms: null, p95_ms: null, avg_ms: null } },
    health: { overall: 'unknown', error_rate: 'unknown', ttft: 'unknown', cache: 'unknown', minimum_sample: 5 },
  }
}

describe('Orange channel status cards', () => {
  it('aligns sparse five minute buckets into an oldest-to-newest 18 slot window', () => {
    const bucket = { bucket_start: '2026-12-17T08:20:00.000Z', metrics: row().metrics, health: row().health }
    const slots = buildOrangeTimeline(row([bucket]), coverage)

    expect(slots).toHaveLength(18)
    expect(slots[0].start).toBe(coverage.requested_start)
    expect(slots[17].end).toBe(coverage.requested_end)
    expect(slots[3].state).toBe('no-traffic')
    expect(slots[3].healthClass).toBe('health-unknown')
    expect(slots[4].state).toBe('data')
    expect(slots[17].state).toBe('coverage')
  })

  it('does not infer sample availability for users from redacted request counts', () => {
    const redacted = row()
    expect(orangeHasSamples(redacted, false)).toBe(false)
    expect(orangeHasSamples(redacted, true)).toBe(false)
  })
})
