import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/orangeChannelCards'
import OrangeChannelGroupCard from '../OrangeChannelGroupCard.vue'
import OrangeChannelModelDetails from '../OrangeChannelModelDetails.vue'
import { describe, expect, it } from 'vitest'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import { buildOrangeTimeline, orangeHasSamples, rowStatus } from '../orangeChannelCardsFormat'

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
    expect(slots[3].healthClass).toBe('health-idle')
    expect(slots[4].state).toBe('data')
    expect(slots[17].state).toBe('coverage')
  })

  it('does not infer sample availability for users from redacted request counts', () => {
    const redacted = row()
    expect(orangeHasSamples(redacted)).toBe(false)
    redacted.buckets.push({ bucket_start: coverage.requested_start, metrics: redacted.metrics, health: redacted.health })
    expect(orangeHasSamples(redacted)).toBe(true)
    expect(buildOrangeTimeline(redacted, { ...coverage, requested_end: undefined })[0].healthClass).toBe('health-unknown')
  })
  it('distinguishes a seeded empty row from an incomplete window', () => {
    expect(rowStatus(row(), coverage)).toBe('coverage')
    expect(rowStatus(row(), { ...coverage, coverage_complete: true })).toBe('noTraffic')
  })

  it('shows metrics below the scoring threshold without exposing request counts', async () => {
    const group = row()
    Object.assign(group.metrics, { request_count: 12345, error_rate: 0.0018, cache_rate: 0.9246 })
    Object.assign(group.metrics.ttft, { avg_ms: 2340, p50_ms: 999 })
    group.buckets.push({ bucket_start: coverage.requested_start, metrics: group.metrics, health: group.health })
    const card = mount(OrangeChannelGroupCard, {
      props: { row: group, coverage, multiplier: 0.15 },
      global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] },
    })
    expect(card.text()).toContain('0.15×')
    expect(card.text()).toContain('99.82%')
    expect(card.text()).toContain('92.46%')
    expect(card.text()).toContain('2.34s')
    expect(card.text()).toContain('样本不足')
    expect(card.text()).not.toContain('18 格')
    const buttons = card.findAll('.timeline-slot')
    expect(buttons).toHaveLength(18)
    await buttons[0].trigger('focus')
    expect(card.get('[aria-live]').text()).toContain('99.82%')
    expect(card.html()).not.toMatch(/请求数|requestCount|12345/)
    await buttons[3].trigger('click')
    expect(card.get('[aria-live]').text()).toContain('无调用')
    await buttons[17].trigger('mouseenter')
    expect(card.get('[aria-live]').text()).toContain('统计覆盖中')
    card.unmount()
  })

  it('omits request counts from the model summary and timeline even with full metrics', async () => {
    const model = { ...row(), model: 'test-model' }
    model.metrics.request_count = 12345
    model.buckets.push({ bucket_start: coverage.requested_start, metrics: { ...model.metrics, request_count: 6789 }, health: model.health })
    const drawer = mount(OrangeChannelModelDetails, {
      props: { group: row(), rows: [model], coverage, loading: false },
      global: {
        stubs: { teleport: true },
        plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zh, common: { close: '关闭' } } } })],
      },
    })
    await drawer.get('.timeline-slot').trigger('mouseenter')
    expect(drawer.get('article').text()).toContain('test-model')
    expect(drawer.get('[aria-live]').text()).toContain('成功率')
    expect(drawer.html()).not.toMatch(/请求数|requestCount|12345|6789/)
    drawer.unmount()
  })
})
