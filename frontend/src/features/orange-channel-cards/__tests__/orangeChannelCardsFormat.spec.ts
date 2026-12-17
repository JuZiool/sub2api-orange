import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/orangeChannelCards'
import OrangeChannelGroupCard from '../OrangeChannelGroupCard.vue'
import OrangeChannelModelDetails from '../OrangeChannelModelDetails.vue'
import { describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import OrangeChannelTimeline from '../OrangeChannelTimeline.vue'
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
    expect(card.find('[aria-live]').exists()).toBe(false)
    expect(tooltip()).toBeNull()
    await buttons[0].trigger('focus')
    expect(tooltip()?.textContent).toContain('99.82%')
    expect(tooltip()?.textContent).toContain('92.46%')
    expect(tooltip()?.textContent).toContain('2.34s')
    expect(tooltip()?.textContent).toContain('样本不足')
    expect(tooltip()?.textContent).not.toMatch(/请求数|requestCount|12345/)
    expect(buttons[0].attributes('aria-label')).toContain('2.34s')
    expect(card.html()).not.toMatch(/请求数|requestCount|12345/)
    await buttons[3].trigger('click')
    expect(tooltip()?.textContent).toContain('该时段暂无调用记录')
    expect(tooltip()?.querySelector('dl')).toBeNull()
    await buttons[17].trigger('pointerenter')
    expect(tooltip()?.textContent).toContain('统计覆盖中')
    expect(tooltip()?.textContent).toContain('统计数据尚未覆盖该时段')
    card.unmount()
    expect(tooltip()).toBeNull()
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
    await drawer.get('.timeline-slot').trigger('pointerenter')
    expect(drawer.get('article').text()).toContain('test-model')
    expect(drawer.get('[role="tooltip"]').text()).toContain('成功率')
    expect(drawer.get('[role="tooltip"]').text()).toContain('test-model')
    expect(drawer.html()).not.toMatch(/请求数|requestCount|12345|6789/)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(drawer.find('[role="tooltip"]').exists()).toBe(false)
    expect(drawer.emitted('close')).toBeUndefined()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(drawer.emitted('close')).toHaveLength(1)
    drawer.unmount()
  })
})

const tooltip = () => document.body.querySelector<HTMLElement>('[role="tooltip"]')
function timeline(name = '分组甲') {
  return mount(OrangeChannelTimeline, {
    props: { row: { ...row(), group_name: name }, coverage },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] },
  })
}

describe('Orange timeline tooltip', () => {
  it('keeps a single panel across gaps and cards, then dismisses on leave', async () => {
    vi.useFakeTimers()
    const first = timeline()
    const second = timeline('分组乙')
    try {
      const slots = first.findAll('button')
      await slots[0].trigger('pointerenter')
      const panel = tooltip()
      await slots[0].trigger('pointerleave')
      await slots[3].trigger('pointerenter')
      await vi.advanceTimersByTimeAsync(100)
      expect(tooltip()).toBe(panel)
      expect(panel?.textContent).toContain('无调用')
      await second.get('button').trigger('pointerenter')
      expect(document.querySelectorAll('[role="tooltip"]')).toHaveLength(1)
      expect(tooltip()?.textContent).toContain('分组乙')
      await second.get('button').trigger('pointerleave')
      await vi.advanceTimersByTimeAsync(100)
      expect(tooltip()).toBeNull()
    } finally {
      first.unmount()
      second.unmount()
      vi.useRealTimers()
    }
  })

  it('handles touch focus before click, repeated taps and outside dismissal', async () => {
    const bar = timeline()
    const slot = bar.get('button')
    await slot.trigger('pointerenter', { pointerType: 'touch' })
    expect(tooltip()).toBeNull()
    await slot.trigger('focus')
    await slot.trigger('click')
    await slot.trigger('pointerleave', { pointerType: 'touch' })
    expect(tooltip()).not.toBeNull()
    await slot.trigger('click')
    expect(tooltip()).toBeNull()
    await slot.trigger('click')
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await nextTick()
    expect(tooltip()).toBeNull()
    await slot.trigger('focus')
    await slot.trigger('blur')
    expect(tooltip()).toBeNull()
    bar.unmount()
  })

  it('updates the active interval on refresh and clears it when it expires', async () => {
    const bar = timeline()
    await bar.get('button').trigger('focus')
    const fresh = row()
    fresh.health.overall = 'warning'
    fresh.buckets.push({ bucket_start: coverage.requested_start, metrics: fresh.metrics, health: fresh.health })
    await bar.setProps({ row: fresh })
    expect(tooltip()?.textContent).toContain('波动')
    await bar.setProps({ coverage: { ...coverage, requested_end: '2026-12-17T09:35:00.000Z' } })
    expect(tooltip()).toBeNull()
    bar.unmount()
  })

  it('flips below a top-edge cell, clamps horizontally and closes on scroll', async () => {
    const bar = timeline()
    const slot = bar.get('button')
    vi.spyOn(slot.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(24, 8, 16, 24))
    const width = vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(256)
    try {
      await slot.trigger('focus')
      expect(tooltip()?.dataset.side).toBe('bottom')
      expect(tooltip()?.style.left).toBe('12px')
      expect(tooltip()?.style.getPropertyValue('--arrow')).toBe('20px')
    } finally {
      width.mockRestore()
    }
    document.body.dispatchEvent(new Event('scroll'))
    await nextTick()
    expect(tooltip()).toBeNull()
    bar.unmount()
  })
})
