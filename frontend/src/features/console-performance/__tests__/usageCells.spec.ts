import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import type { Account, AccountUsageInfo } from '@/types'
import { createUsageCells } from '../accounts/usageCells'
import { consolePerformance } from '../config'

const { rendered } = vi.hoisted(() => ({ rendered: vi.fn() }))
vi.mock('@/components/account/AccountUsageCell.vue', () => ({
  default: defineComponent({
    name: 'AccountUsageCell',
    props: ['account', 'batchedUsage', 'batchedUsageError', 'batchedUsageLoading', 'manualRefreshToken'],
    emits: ['usage-loaded', 'account-updated'],
    setup: props => () => {
      rendered(props.account.id)
      return h('span', props.batchedUsage?.five_hour?.utilization ?? '-')
    }
  })
}))

function fixture() {
  const usage = ref<Record<string, AccountUsageInfo | null>>({})
  const errors = ref<Record<string, string | null>>({})
  const loading = ref<Record<string, boolean>>({})
  const rows = ref([{ id: 1 }, { id: 2 }] as Account[])
  const { UsageCell, batchProps } = createUsageCells(usage, errors, loading)
  const tableRender = vi.fn()
  const loaded = vi.fn()
  const updated = vi.fn()
  const table = mount(defineComponent({
    setup: () => () => {
      tableRender()
      return h('div', rows.value.map((account) => h(UsageCell, {
        ...batchProps(account.id), account, manualRefreshToken: 3,
        onUsageLoaded: loaded, onAccountUpdated: updated
      })))
    }
  }))
  const cells = () => table.findAllComponents({ name: 'AccountUsageCell' })
  return { table, cells, rows, usage, errors, loading, tableRender, loaded, updated }
}

const snapshot = (n: number) => ({ five_hour: { utilization: n } } as AccountUsageInfo)

describe('Orange account usage cell boundary', () => {
  it('does not invalidate the table or sibling rows on a single-key change', async () => {
    const { table, usage, loading, errors, tableRender, cells } = fixture()
    rendered.mockClear()
    usage.value = { '1': snapshot(0) }
    await nextTick()
    expect(cells()[0].text()).toBe('0')
    loading.value = { '1': true }
    await nextTick()
    expect(cells()[0].props('batchedUsageLoading')).toBe(true)
    errors.value = { '1': 'Failed' }
    loading.value = {}
    await nextTick()
    expect(cells()[0].props('batchedUsageError')).toBe('Failed')
    expect(cells()[0].props('batchedUsageLoading')).toBe(false)
    expect(cells()[1].props('batchedUsageError')).toBeNull()
    expect(rendered.mock.calls).toEqual([[1], [1], [1]])
    expect(tableRender).toHaveBeenCalledTimes(1)
    table.unmount()
  })

  it('preserves component events and switches account on a recycled row', async () => {
    const { table, cells, rows, usage, updated, loaded } = fixture()
    usage.value = { '1': snapshot(40), '2': snapshot(60) }
    await nextTick()
    rows.value.reverse()
    await nextTick()
    const first = cells()[0]
    expect(first.text()).toBe('60')
    expect(first.props('manualRefreshToken')).toBe(3)
    first.vm.$emit('account-updated', rows.value[0])
    first.vm.$emit('usage-loaded', usage.value['2'])
    expect(updated).toHaveBeenCalledWith(rows.value[0])
    expect(loaded).toHaveBeenCalledWith(usage.value['2'])
    rows.value = [{ id: 3 } as Account]
    await nextTick()
    expect(cells()[0].text()).toBe('-')
    table.unmount()
    rendered.mockClear()
    usage.value = { '3': snapshot(100) }
    await nextTick()
    expect(rendered).not.toHaveBeenCalled()
  })

  it('passes the original props directly when disabled', async () => {
    const previous = consolePerformance.usage
    try {
      consolePerformance.usage = false
      const { table, usage, cells, tableRender } = fixture()
      usage.value = { '2': snapshot(18) }
      await nextTick()
      expect(table.findComponent({ name: 'OrangeUsageCell' }).exists()).toBe(false)
      expect(cells()[1].text()).toBe('18')
      expect(tableRender).toHaveBeenCalledTimes(2)
      table.unmount()
    } finally {
      consolePerformance.usage = previous
    }
  })
})
