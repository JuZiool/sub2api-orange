import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'
import zh from '@/i18n/locales/zh/orangeChannelCards'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import type { OrangeCheck, OrangeCheckHistory } from '../api/orange'
import { buildCheckTimeline, checkState } from '../orangeDowngradeTimelineFormat'
import OrangeChannelGroupCard from '../OrangeChannelGroupCard.vue'

const iso = (minute: number) => new Date(Date.UTC(2026, 11, 17, 7, minute)).toISOString()
const coverage = {
  requested_start: iso(0), requested_end: iso(90), coverage_start: iso(0), data_through: iso(85),
} as MonitorCoverage
const row = {
  group_id: 12, group_name: '演示', platform: 'openai', health: { overall: 'unknown' }, buckets: [], metrics: {},
} as MonitorMatrixRow
const history = (minutes: number): OrangeCheckHistory => ({
  visible: true, scheduled: true, group_ids: [12],
  planned: Array.from({ length: 90 / minutes }, (_, i) => iso(i * minutes)),
})
const check: OrangeCheck = {
  group_id: 12, round_at: iso(15), started_at: iso(15), finished_at: iso(16), total: 3, errors: 0, passed: 3,
  model: 'test-model', effort: 'high', manual: false,
}

describe('Orange quality checks', () => {
  it('keeps the server check window independent of a long call range', () => {
    const data = buildCheckTimeline({
      ...history(15), requested_start: iso(0), requested_end: iso(90), checks: [check],
    }, row, { ...coverage, requested_start: iso(-720), requested_end: iso(720) })
    expect(data.from).toBe(Date.parse(iso(0)))
    expect(data.to).toBe(Date.parse(iso(90)))
    expect(data.slots).toHaveLength(6)
    expect(data.status).toBe('passed')
  })

  it.each([[5, 18], [10, 9], [15, 6], [30, 3]])('keeps empty slots on a %i minute plan', (minutes, count) => {
    const data = buildCheckTimeline(history(minutes), row, coverage)
    expect(data.slots).toHaveLength(count)
    expect(data.status).toBe('waiting')
    expect(data.slots.every(slot => slot.state === 'missing')).toBe(true)
  })

  it('preserves off-schedule runs without duplicating regular results or filling gaps', () => {
    const data = buildCheckTimeline({ ...history(15), checks: [
      check, { ...check, manual: true, round_at: iso(18) }, { ...check, round_at: iso(25) },
      { ...check, round_at: iso(-1) }, { ...check, round_at: iso(90) }, { ...check, group_id: 99 },
    ] }, row, coverage)
    expect(data.slots).toHaveLength(8)
    expect(data.slots.filter(x => x.check).map(x => x.start)).toEqual([iso(15), iso(18), iso(25)])
    expect(data.slots[0].state).toBe('missing')
  })

  it('separates failures, partial answers, errors, and interrupted runs', () => {
    const now = Date.parse(iso(30))
    expect(checkState(check, now)).toBe('passed')
    expect(checkState({ ...check, passed: 2 }, now)).toBe('partial')
    expect(checkState({ ...check, passed: 0 }, now)).toBe('failed')
    expect(checkState({ ...check, passed: 2, errors: 1 }, now)).toBe('error')
    expect(checkState({ ...check, finished_at: undefined }, now)).toBe('running')
    expect(checkState({ ...check, finished_at: undefined }, Date.parse(iso(75)))).toBe('error')
  })

  it('restricts model history to exact matches and hides disabled user data', () => {
    const data = { ...history(15), checks: [check] }
    const model = (name: string) => buildCheckTimeline(data, { ...row, model: name }, coverage)
    expect(model('test-model').show).toBe(true)
    expect(model('another-model').show).toBe(false)
    expect(model('__other__').show).toBe(false)
    expect(buildCheckTimeline({ ...data, visible: false }, row, coverage).show).toBe(false)
    expect(buildCheckTimeline({ ...data, group_ids: [] }, row, coverage).status).toBe('disabled')
    expect(buildCheckTimeline({ ...history(15), scheduled: false }, row, coverage).status).toBe('paused')
  })

  it('shares one floating panel with the call timeline without revealing the cadence', async () => {
    const card = mount(OrangeChannelGroupCard, {
      props: { row, coverage, history: { ...history(15), checks: [check] } },
      global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] },
    })
    const panels = () => document.querySelectorAll('[role=tooltip]')
    try {
      expect(card.findAll('.timeline-slot')).toHaveLength(18)
      const cells = card.findAll('.check-cell')
      expect(cells).toHaveLength(6)
      expect(card.text()).not.toContain('每 15')
      await card.get('.timeline-slot').trigger('pointerenter')
      await cells[1].trigger('pointerenter')
      expect(panels()).toHaveLength(1)
      const panel = panels()[0].textContent
      for (const value of ['test-model', 'high', '3 / 3', '60.00s']) expect(panel).toContain(value)
      expect(panel).not.toMatch(/每 15|15 分钟|cron/i)
      await cells[0].trigger('click')
      expect(panels()[0].textContent).toContain('该时点暂无检测记录')
      await cells[0].trigger('click')
      expect(panels()).toHaveLength(0)
      await card.setProps({ history: undefined })
      expect(card.find('.check-timeline').exists()).toBe(false)
    } finally {
      card.unmount()
    }
  })
})
