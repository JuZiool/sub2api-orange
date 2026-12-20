import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import zh from '@/i18n/locales/zh/orangeChannelCards'
import monitor from '@/i18n/locales/zh/channelMonitorV2'
import OrangeChannelCardsPage from '../OrangeChannelCardsPage.vue'

const auth = vi.hoisted(() => ({ user: { id: 1 }, isAdmin: false }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn() } }))

const ranges = [
  ['90m', 300, 18, '近 90 分钟', '5 分钟'],
  ['24h', 3600, 24, '近 24 小时', '1 小时'],
  ['7d', 43200, 14, '近 7 天', '12 小时'],
  ['30d', 86400, 30, '近 30 天', '1 天'],
] as const

function response(url: string, params: { range?: string; group_by?: string } = {}) {
  if (url.endsWith('/history')) return { data: { visible: false } }
  if (url.includes('/groups/')) return { data: [] }
  const [, bucket_seconds, count] = ranges.find(([key]) => key === params.range)!
  const start = Date.UTC(2026, 10, 1)
  const end = new Date(start + bucket_seconds * count * 1000).toISOString()
  const coverage = {
    bucket_seconds, requested_start: new Date(start).toISOString(), requested_end: end,
    coverage_start: new Date(start).toISOString(), data_through: end, coverage_complete: true,
  }
  const health = { overall: 'healthy' }
  const metrics = { error_rate: 0.05, cache_rate: 0.8, ttft: { avg_ms: 1600 } }
  const bucket = { bucket_start: new Date(start + bucket_seconds * 1000).toISOString(), health, metrics }
  if (url.endsWith('/snapshot')) {
    return { data: { config: { refresh_interval_seconds: 60 }, coverage, metrics, health, trend: params.range === '90m' ? [] : [bucket] } }
  }
  const model = params.group_by === 'platform_group_model' ? 'model-a' : undefined
  const row = { platform: 'openai', group_id: 3, group_name: 'A', model, health, metrics: { ...metrics, error_rate: 0.01 }, buckets: [bucket] }
  return { data: { coverage, items: [row] } }
}

function mountPage() {
  const messages = { ...zh, ...monitor, nav: { channelStatus: '渠道状态' }, common: { loading: '加载中', refresh: '刷新', close: '关闭' } }
  return mount(OrangeChannelCardsPage, {
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: messages } })], stubs: { teleport: true, Icon: true } },
  })
}

afterEach(() => {
  vi.useRealTimers()
  vi.resetAllMocks()
})

describe('Orange channel range selection', () => {
  it.each([false, true])('keeps the selected range for all queries and refreshes (admin=%s)', async admin => {
    vi.useFakeTimers()
    auth.isAdmin = admin
    const get = vi.mocked(apiClient.get).mockImplementation(async (url, config) => response(url, config?.params))
    const page = mountPage()
    const base = admin ? '/admin/channel-monitor-v2' : '/channel-monitor-v2'
    try {
      await flushPromises()
      const buttons = page.findAll('[aria-label="时间范围"] button')
      expect(buttons.map(button => button.text())).toEqual(['90m', '24h', '7d', '30d'])
      expect(buttons[0].attributes('aria-pressed')).toBe('true')
      for (const [index, [range, , count, label, step]] of ranges.entries()) {
        await buttons[index].trigger('click')
        await flushPromises()
        expect(buttons[index].attributes('aria-pressed')).toBe('true')
        expect(page.text()).toContain(label + '调用状态')
        expect(page.get('footer').text()).toContain('调用每格 ' + step)
        const cells = page.findAll('.timeline-slot')
        expect(cells).toHaveLength(count)
        expect(cells[1].classes()).toContain('health-healthy')
        expect(cells[0].classes()).toContain('health-idle')
        expect(page.get('[aria-label="筛选范围整体汇总"]').text()).toContain(index === 0 ? '—' : '95%')
        expect(page.get('article').text()).toContain('99%')
        expect(get).toHaveBeenCalledWith(base + '/snapshot', expect.objectContaining({ params: expect.objectContaining({ range }) }))
      }
      get.mockClear()
      await page.get('[aria-label="刷新"]').trigger('click')
      await flushPromises()
      await page.get('article .btn').trigger('click')
      await flushPromises()
      expect(page.get('[role="dialog"]').text()).toContain('近 30 天')
      expect(page.findAll('[role="dialog"] .timeline-slot')).toHaveLength(30)
      await vi.advanceTimersByTimeAsync(60_000)
      const matrices = get.mock.calls.filter(([url]) => url === base + '/matrix').map(([, config]) => config?.params)
      const group = expect.objectContaining({ range: '30d', group_by: 'platform_group' })
      const model = expect.objectContaining({ range: '30d', group_by: 'platform_group_model', group_id: [3] })
      expect(matrices).toEqual([group, model, group, model])
    } finally {
      page.unmount()
    }
  })

  it('discards late responses from the previous range', async () => {
    let release!: () => void
    const wait = new Promise<void>(resolve => { release = resolve })
    vi.mocked(apiClient.get).mockImplementation(async (url, config) => {
      if (config?.params?.range === '24h') await wait
      return response(url, config?.params)
    })
    const page = mountPage()
    try {
      await flushPromises()
      const buttons = page.findAll('[aria-label="时间范围"] button')
      await buttons[1].trigger('click')
      expect(page.find('article').exists()).toBe(false)
      await buttons[2].trigger('click')
      await flushPromises()
      release()
      await flushPromises()
      expect(page.findAll('.timeline-slot')).toHaveLength(14)
      expect(page.text()).toContain('近 7 天调用状态')
    } finally {
      page.unmount()
    }
  })
})
