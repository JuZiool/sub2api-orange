import { h, nextTick, reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { update } from '@/api/admin/accounts'
import AccountCapacityCell from '@/components/account/AccountCapacityCell.vue'
import AccountPriorityCell from '@/components/account/AccountPriorityCell.vue'
import type { Account } from '@/types'
import AccountTable from '../AccountTable.vue'
import { useVisibleAccountSort } from '../columns'

vi.mock('@/api/admin/accounts', () => ({ update: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const columns = ['select', 'name', 'id', 'platform_type', 'capacity', 'status', 'schedulable', 'groups', 'priority', 'actions']
  .map(key => ({ key, label: key, sortable: ['id', 'name', 'priority', 'schedulable'].includes(key) }))
const without = (...keys: string[]) => columns.filter(c => !keys.includes(c.key))
const row = {
  id: 4, name: 'Demo', platform: 'openai', type: 'apikey', status: 'active', concurrency: 12,
  schedulable: true, priority: 2, quota_daily_limit: 50, quota_weekly_limit: 150, quota_limit: 350
} as Account
const storageKey = 'account-table-sort'
const onSort = vi.fn()
const toggle = vi.fn()
const onUpdated = vi.fn()

function render(desktop = true) {
  vi.stubGlobal('matchMedia', () => ({ matches: desktop, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
  return mount(AccountTable, {
    props: { columns, data: [row] },
    attrs: { serverSideSort: true, defaultSortKey: 'name', sortStorageKey: storageKey, onSort, rowKey: 'id', virtualizeThreshold: 50 },
    slots: {
      'cell-name': ({ value }) => h('a', value),
      'cell-platform_type': ({ row }) => h('strong', row.platform),
      'cell-capacity': ({ row }) => h(AccountCapacityCell, { account: row }),
      'cell-schedulable': ({ row, value }) => h('button', { role: 'switch', onClick: () => toggle(row.id, !value) }),
      'cell-priority': ({ row }) => h(AccountPriorityCell, { account: row, onUpdated }),
      'header-groups': ({ column }) => h('span', `${column.label} header`),
      'cell-actions': ({ row }) => h('button', `edit ${row.id}`)
    }
  })
}

enableAutoUnmount(afterEach)
beforeEach(() => {
  localStorage.clear()
  vi.clearAllMocks()
})
afterEach(() => vi.unstubAllGlobals())

describe('Orange account table', () => {
  it('keeps the sticky account, other columns, quota badges, switch and inline editor in their own rows', async () => {
    const wrapper = render()
    const headers = wrapper.findAll('th')
    expect(headers.map(h => h.text())).toEqual([
      'select', 'orangeAccountColumns.account', 'id', expect.stringMatching(/^orangeAccountColumns\.scheduling/),
      'status', 'groups header', 'actions'
    ])
    const cells = wrapper.findAll('tbody td')
    expect(cells[1].classes()).toContain('sticky-col-left-second')
    expect(cells[1].text()).toBe('Demoopenai')
    expect(cells[3].text()).toMatch(/schedulable.*capacity.*priority/s)
    expect(cells[3].text()).toContain('$50.00')
    expect(cells[3].text()).toContain('$150.00')
    expect(cells[3].text()).toContain('$350.00')
    expect(cells[4].text()).toBe('active')
    expect(cells[6].text()).toBe('edit 4')
    await cells[3].get('[role=switch]').trigger('click')
    expect(toggle).toHaveBeenCalledWith(4, false)
    vi.mocked(update).mockResolvedValue({ ...row, priority: 12 })
    await cells[3].get('[data-testid=account-priority-value]').trigger('click')
    const input = cells[3].get('input')
    await input.setValue('12')
    await input.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(update).toHaveBeenCalledWith(4, { priority: 12 })
    expect(onUpdated).toHaveBeenCalledWith(expect.objectContaining({ priority: 12 }))
    expect(onSort).not.toHaveBeenCalled()
  })

  it('restores priority, sorts by each real field and resets the table when the active field disappears', async () => {
    localStorage.setItem(storageKey, JSON.stringify({ key: 'priority', order: 'desc' }))
    const wrapper = render()
    await nextTick()
    const header = wrapper.findAll('th')[3]
    const sort = header.get('select')
    expect(sort.element.value).toBe('priority:desc')
    expect(header.attributes('aria-sort')).toBe('descending')
    expect(onSort).not.toHaveBeenCalled()
    for (const value of ['priority:asc', 'schedulable:asc', 'schedulable:desc']) {
      await sort.setValue(value)
      expect(onSort).toHaveBeenLastCalledWith(...value.split(':'))
    }
    expect(onSort).toHaveBeenCalledTimes(3)
    expect(JSON.parse(localStorage.getItem(storageKey)!)).toEqual({ key: 'schedulable', order: 'desc' })
    await wrapper.setProps({ columns: without('schedulable') })
    expect(sort.findAll('option').map(o => o.element.value)).toEqual(['', 'priority:asc', 'priority:desc'])
    expect(wrapper.findAll('th')[1].attributes('aria-sort')).toBe('ascending')
    expect(JSON.parse(localStorage.getItem(storageKey)!)).toEqual({ key: 'name', order: 'asc' })
    await wrapper.findAll('th')[1].trigger('click')
    expect(onSort).toHaveBeenLastCalledWith('name', 'desc')
  })

  it('respects independent visibility, including a hidden ID and a capacity-only or empty scheduling column', async () => {
    const wrapper = render()
    await wrapper.setProps({ columns: without('platform_type', 'id', 'capacity', 'schedulable') })
    expect(wrapper.find('strong').exists()).toBe(false)
    expect(wrapper.findAll('tbody td')[2].get('[data-testid=account-priority-value]').text()).toBe('2')
    expect(wrapper.find('[role=switch]').exists()).toBe(false)
    expect(wrapper.findComponent(AccountCapacityCell).exists()).toBe(false)
    await wrapper.setProps({ columns: without('priority', 'schedulable') })
    expect(wrapper.findComponent(AccountCapacityCell).exists()).toBe(true)
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.findComponent(AccountPriorityCell).exists()).toBe(false)
    await wrapper.setProps({ columns: without('capacity', 'priority', 'schedulable') })
    expect(wrapper.get('thead').text()).not.toContain('orangeAccountColumns.scheduling')
    expect(wrapper.findAll('tbody td')).toHaveLength(6)
  })

  it('renders each field once on mobile and forwards the underlying virtualizer and rows for swipe selection', async () => {
    const wrapper = render(false)
    expect(wrapper.get('[data-field=name]').text()).toContain('Demoopenai')
    expect(wrapper.get('[data-field=scheduling]').text()).toMatch(/schedulable.*capacity.*priority/s)
    expect(wrapper.get('[data-field=scheduling]').findAll('[role=switch]')).toHaveLength(1)
    expect(wrapper.findAllComponents(AccountPriorityCell)).toHaveLength(1)
    expect(wrapper.find('[data-field=platform_type], [data-field=priority], [data-field=capacity]').exists()).toBe(false)
    expect(wrapper.text()).toContain('edit 4')
    const desktop = render()
    const data = Array.from({ length: 60 }, (_, i) => ({ ...row, id: i + 10 }))
    await desktop.setProps({ data })
    expect(desktop.vm.virtualizer.options.count).toBe(60)
    expect(desktop.vm.sortedData[59].id).toBe(69)
  })

  it.each(['priority', 'schedulable'])('normalizes hidden %s before the first fetch and reloads once on a later hide', async key => {
    const state = reactive({ sort_by: key, sort_order: 'desc' as const })
    const hidden = reactive(new Set([key]))
    useVisibleAccountSort(hidden, state, onSort)
    expect(state).toEqual({ sort_by: 'name', sort_order: 'asc' })
    hidden.clear()
    state.sort_by = key
    hidden.add('capacity')
    await nextTick()
    expect(onSort).not.toHaveBeenCalled()
    hidden.add(key)
    await nextTick()
    expect(onSort).toHaveBeenCalledTimes(1)
    expect(onSort).toHaveBeenCalledWith('name', 'asc')
  })
})
