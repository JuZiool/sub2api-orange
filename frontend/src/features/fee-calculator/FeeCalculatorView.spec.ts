import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/orangeFeeCalculator'
import FeeCalculatorView from './FeeCalculatorView.vue'

const { getAll, getProfits } = vi.hoisted(() => ({ getAll: vi.fn(), getProfits: vi.fn() }))
vi.mock('@/api/admin/groups', () => ({ getAll }))
vi.mock('@/api/orange', () => ({ getOrangeGroupProfits: getProfits }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isSimpleMode: false }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<slot />' } }))

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.resetAllMocks()
  localStorage.clear()
})

const group = { id: 1, name: 'A', rate_multiplier: 2 }
function render() {
  localStorage.setItem('orange.rateCalc.groups.v1', '[1]')
  getProfits.mockResolvedValue({ items: [{ group_id: 1, upstream_rate_multiplier: 1 }] })
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
  return mount(FeeCalculatorView, { global: { plugins: [i18n], stubs: { Icon: true, LoadingSpinner: true } } })
}

describe('FeeCalculatorView refresh', () => {
  it('keeps the amount and input mounted while focus and visibility share a request', async () => {
    let resolve!: (groups: typeof group[]) => void
    getAll.mockResolvedValueOnce([group]).mockReturnValueOnce(new Promise(done => { resolve = done }))
    const view = render()
    expect(view.text()).toContain(zh.rateCalculator.syncLoading)
    await flushPromises()
    await view.get('#rate-calculator-pay').setValue('100')
    const input = view.get('#rate-cost-0').element
    window.dispatchEvent(new Event('focus'))
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(getAll).toHaveBeenCalledTimes(2)
    expect(view.text()).not.toContain(zh.rateCalculator.syncLoading)
    expect(view.get('article').text()).toContain('50.00 元')
    expect(view.get('.text-3xl').text()).toContain('50.00')
    await view.get('#rate-cost-0').setValue('0.8')
    resolve([{ ...group, rate_multiplier: 4 }])
    await flushPromises()
    expect(view.get('#rate-cost-0').element).toBe(input)
    expect(view.get('article').text()).toContain('20.00 元')
  })

  it('blocks the summary only until the first valid group response', async () => {
    getAll.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([group])
    const view = render()
    await flushPromises()
    expect(view.get('[role=status]').text()).toBe(zh.rateCalculator.syncError)
    await view.get('header button').trigger('click')
    await flushPromises()
    expect(view.get('#rate-name-0').element).toHaveProperty('value', 'A')
  })

  it('keeps the previous rates and warns on failed or incomplete refresh until a retry succeeds', async () => {
    getAll.mockResolvedValueOnce([group]).mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([{ ...group, rate_multiplier: null }]).mockResolvedValueOnce([group])
    const view = render()
    await flushPromises()
    await view.get('#rate-calculator-pay').setValue('100')
    for (let attempt = 0; attempt < 2; attempt++) {
      window.dispatchEvent(new Event('focus'))
      await flushPromises()
      expect(view.get('[role=status]').text()).toBe(zh.rateCalculator.refreshFailed)
      expect(view.get('article').text()).toContain('50.00 元')
    }
    await view.get('header button').trigger('click')
    await flushPromises()
    expect(view.text()).not.toContain(zh.rateCalculator.refreshFailed)
  })
})
