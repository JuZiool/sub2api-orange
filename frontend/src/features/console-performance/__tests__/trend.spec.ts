import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('vue-chartjs', () => ({
  Line: {
    props: ['data', 'options', 'updateMode'],
    template: '<canvas :data-mode="updateMode" :data-value="data.datasets[0].data[0]" />'
  }
}))

const point = { date: '2026-12-13', input_tokens: 23, output_tokens: 1, requests: 1,
  cache_read_tokens: 0, cache_creation_tokens: 0, cost: 0, actual_cost: 0 }

describe('Orange admin trend refresh', () => {
  it('keeps the same canvas hidden and inert only during an in-place refresh', async () => {
    const view = mount(TokenUsageTrend, { props: { trendData: [], loading: true, retainCanvas: true } })
    expect(view.find('canvas').exists()).toBe(false)
    await view.setProps({ trendData: [point], loading: false })
    const canvas = view.get('canvas').element
    expect(view.get('canvas').attributes('data-mode')).toBe('none')
    await view.setProps({ loading: true })
    expect(view.get('.invisible[inert] canvas').element).toBe(canvas)
    expect(view.find('[role=status]').exists()).toBe(true)
    await view.setProps({ trendData: [{ ...point, input_tokens: 0 }], loading: false })
    expect(view.get('canvas').element).toBe(canvas)
    expect(view.get('canvas').attributes('data-value')).toBe('0')
    expect(view.find('[inert], .invisible, [role=status]').exists()).toBe(false)
    await view.setProps({ trendData: [] })
    expect(view.find('canvas').exists()).toBe(false)
    expect(view.text()).toContain('noDataAvailable')
    view.unmount()
  })

  it('does not change loading for pages without the opt-in', async () => {
    const view = mount(TokenUsageTrend, { props: { trendData: [point] } })
    expect(view.get('canvas').attributes('data-mode')).toBeUndefined()
    await view.setProps({ loading: true })
    expect(view.find('canvas').exists()).toBe(false)
    expect(view.find('[role=status]').exists()).toBe(true)
    view.unmount()
  })
})
