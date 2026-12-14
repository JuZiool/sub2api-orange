import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/orangeDowngradeTest'
import RequestTiming from './RequestTiming.vue'

function renderTiming(props: { startedAt?: string; durationMs?: number }) {
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
  return mount(RequestTiming, { props, global: { plugins: [i18n] } })
}

describe('RequestTiming', () => {
  it('shows the request start with elapsed seconds on a separate line', () => {
    const startedAt = '2026-12-14T07:30:00Z'
    const cell = renderTiming({ startedAt, durationMs: 21500 })
    expect(cell.get('time').attributes('datetime')).toBe(startedAt)
    expect(cell.get('time').text()).toBe(new Date(startedAt).toLocaleString())
    expect(cell.get('div').text()).toBe('耗时：21.5秒')
  })

  it('distinguishes missing measurements from zero milliseconds', () => {
    expect(renderTiming({}).text()).toBe('—')
    expect(renderTiming({ startedAt: '2026-12-14T07:30:00Z', durationMs: 0 }).text()).toContain('耗时：0秒')
  })
})
