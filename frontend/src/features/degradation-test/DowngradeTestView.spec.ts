import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/orangeDowngradeTest'
import DowngradeTestView from './DowngradeTestView.vue'

const latest = vi.hoisted(() => vi.fn())
vi.mock('@/api/orangeDowngradeTest', () => ({ getOrangeDowngradeLatest: latest }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<slot />' } }))

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  latest.mockReset()
})

const messages = zh.orangeDowngradeTest
const row = { group_id: 1, answer: '21', finished_at: '2026-12-14T07:30:00Z' }
function render() {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
  return mount(DowngradeTestView, { global: { plugins: [i18n] } })
}

describe('DowngradeTestView refresh', () => {
  it('keeps the table and disclosure state across a slow poll and a new run', async () => {
    let resolve!: (value: { results: typeof row[] }) => void
    latest.mockResolvedValueOnce({ results: [row] }).mockReturnValueOnce(new Promise(done => { resolve = done }))
    const view = render()
    expect(view.text()).toContain(messages.loading)
    await flushPromises()
    const details = view.get('details').element
    details.open = false
    await vi.advanceTimersByTimeAsync(60_000)
    await view.get('button').trigger('click')
    expect(latest).toHaveBeenCalledTimes(2)
    expect(view.get('pre').text()).toBe('21')
    expect(view.text()).not.toContain(messages.loading)
    resolve({ results: [{ ...row, answer: '22', finished_at: '2026-12-14T07:31:00Z' }] })
    await flushPromises()
    expect(view.get('details').element).toBe(details)
    expect(details.open).toBe(false)
    expect(view.get('pre').text()).toBe('22')
  })

  it('keeps the last result on failure and clears the warning after manual refresh', async () => {
    latest.mockResolvedValueOnce({ results: [row] }).mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ results: [] })
    const view = render()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(view.get('[role=alert]').text()).toBe(messages.refreshFailed)
    expect(view.get('pre').text()).toBe('21')
    await view.get('button').trigger('click')
    await flushPromises()
    expect(view.find('[role=alert]').exists()).toBe(false)
    expect(view.text()).toContain(messages.empty)
  })

  it('retries an initial error and treats an empty response as a valid snapshot', async () => {
    latest.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ results: [] })
      .mockRejectedValueOnce(new Error('offline'))
    const view = render()
    await flushPromises()
    expect(view.get('[role=alert]').text()).toContain(messages.loadFailed)
    await view.get('[role=alert] button').trigger('click')
    await flushPromises()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(view.text()).toContain(messages.empty)
    expect(view.text()).toContain(messages.refreshFailed)
  })
})
