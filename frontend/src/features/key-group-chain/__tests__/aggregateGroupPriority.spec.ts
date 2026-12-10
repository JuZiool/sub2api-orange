import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'

const { put, showError, showSuccess } = vi.hoisted(() => ({
  put: vi.fn(), showError: vi.fn(), showSuccess: vi.fn()
}))
vi.mock('@/api', () => ({ apiClient: { put }, keysAPI: {} }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

import KeyGroupChainRowCell from '../KeyGroupChainRowCell.vue'
import { moveAggregateGroupToPriority } from '../chain'
import type { ApiKeyGroupChain, GroupOptionView, KeyGroupChainKey } from '../types'

const group = (id: number) => ({ id, name: `Group ${id}`, platform: 'openai' })
const members = (ids: number[]) => ids.map((id, index) => ({
  group_id: id, priority: index + 1, group: group(id)
}))
const chain = (ids: number[]) => ({
  api_key_id: 1, primary_group_id: ids[0], mode: 'aggregate', members: members(ids)
}) as ApiKeyGroupChain
const keyRow = (ids = [11, 22, 33, 44, 55]) => ({
  id: 1, group_id: ids[0], group: group(ids[0]),
  group_chain_mode: 'aggregate', groups: members(ids)
}) as KeyGroupChainKey
const options = [11, 22, 33, 44, 55, 66].map((id) => ({
  value: id, label: `Group ${id}`, platform: 'openai', subscriptionType: 'standard'
})) as GroupOptionView[]

const wrappers: VueWrapper[] = []
function mountRow(row = keyRow()) {
  const wrapper = mount(KeyGroupChainRowCell, {
    props: { row, groupOptions: options, userGroupRates: {} },
    global: { stubs: {
      GroupBadge: { props: ['name'], template: '<span data-test="badge">{{ name }}</span>' },
      GroupOptionItem: { props: ['name'], template: '<span>{{ name }}</span>' }
    } }
  })
  wrappers.push(wrapper)
  return wrapper
}
const displayedNames = (wrapper: VueWrapper) => wrapper.findAll('[data-test="badge"]').map((el) => el.text())

beforeEach(() => {
  vi.resetAllMocks()
})
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
})

describe('aggregate group priority in the key list', () => {
  it('moves the fourth group first and uses the saved order for the next change before list refresh', async () => {
    put.mockResolvedValueOnce({ data: chain([44, 11, 22, 33, 55]) })
      .mockResolvedValueOnce({ data: chain([44, 22, 33, 55, 11]) })
    const wrapper = mountRow()

    await wrapper.get('[data-test="aggregate-priority-1-44"]').setValue('1')
    await flushPromises()
    expect(put).toHaveBeenNthCalledWith(1, '/keys/1/group-chain', {
      group_ids: [44, 11, 22, 33, 55], mode: 'aggregate'
    })
    expect(displayedNames(wrapper)).toEqual(['Group 44', 'Group 11', 'Group 22', 'Group 33', 'Group 55'])
    expect(showSuccess).toHaveBeenCalledWith('orangeKeyGroupChain.priorityChangedSuccess')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
    expect(wrapper.get<HTMLSelectElement>('[data-test="aggregate-priority-1-44"]').element.value).toBe('1')

    await wrapper.get('[data-test="aggregate-priority-1-11"]').setValue('5')
    await flushPromises()
    expect(put).toHaveBeenNthCalledWith(2, '/keys/1/group-chain', {
      group_ids: [44, 22, 33, 55, 11], mode: 'aggregate'
    })
    expect(displayedNames(wrapper)).toEqual(['Group 44', 'Group 22', 'Group 33', 'Group 55', 'Group 11'])
  })

  it('keeps the original order and selector values when saving fails, then allows retry', async () => {
    put.mockRejectedValueOnce({ response: { data: { detail: 'Group access denied' } } })
      .mockResolvedValueOnce({ data: chain([55, 11, 22, 33, 44]) })
    const wrapper = mountRow()
    const priority = wrapper.get<HTMLSelectElement>('[data-test="aggregate-priority-1-55"]')
    await priority.setValue('1')
    await flushPromises()

    expect(displayedNames(wrapper)).toEqual(['Group 11', 'Group 22', 'Group 33', 'Group 44', 'Group 55'])
    expect(priority.element.value).toBe('5')
    expect(priority.element.disabled).toBe(false)
    expect(showError).toHaveBeenCalledWith('Group access denied')
    expect(showSuccess).not.toHaveBeenCalled()
    expect(wrapper.emitted('refresh')).toBeUndefined()

    await priority.setValue('1')
    await flushPromises()
    expect(put).toHaveBeenCalledTimes(2)
    expect(displayedNames(wrapper)[0]).toBe('Group 55')
  })

  it('blocks reordering and replacement while a save is pending', async () => {
    let resolveSave!: (value: { data: ApiKeyGroupChain }) => void
    put.mockImplementationOnce(() => new Promise((resolve) => { resolveSave = resolve }))
    const wrapper = mountRow()
    // 打开另一组的替换菜单后调整优先级，保存时菜单也须隐藏。
    await wrapper.get('[data-test="aggregate-group-trigger-1-2"]').trigger('click')
    expect(document.body.querySelector('[data-test="aggregate-group-option-1-2-66"]')).not.toBeNull()
    await wrapper.get('[data-test="aggregate-priority-1-44"]').setValue('1')

    expect(wrapper.findAll('select').every((el) => (el.element as HTMLSelectElement).disabled)).toBe(true)
    expect(wrapper.findAll('[data-test^="aggregate-group-trigger-"]').every((el) => el.attributes('disabled') !== undefined)).toBe(true)
    expect(document.body.querySelector('[data-test="aggregate-group-option-1-2-66"]')).toBeNull()
    await wrapper.get('[data-test="aggregate-priority-1-55"]').setValue('2')
    expect(put).toHaveBeenCalledTimes(1)

    resolveSave({ data: chain([44, 11, 22, 33, 55]) })
    await flushPromises()
    expect(wrapper.findAll('select').every((el) => !(el.element as HTMLSelectElement).disabled)).toBe(true)
    expect(document.body.querySelector('[data-test="aggregate-group-option-1-2-66"]')).toBeNull()
  })

  it('does not save when choosing the current priority', async () => {
    const wrapper = mountRow()
    await wrapper.get('[data-test="aggregate-priority-1-33"]').setValue('3')
    expect(put).not.toHaveBeenCalled()
    expect(showSuccess).not.toHaveBeenCalled()
  })

  it('keeps a two-group key in aggregate mode when changing its primary group', async () => {
    put.mockResolvedValue({ data: chain([22, 11]) })
    const wrapper = mountRow(keyRow([11, 22]))
    await wrapper.get('[data-test="aggregate-priority-1-22"]').setValue('1')
    await flushPromises()
    expect(put).toHaveBeenCalledWith('/keys/1/group-chain', { group_ids: [22, 11], mode: 'aggregate' })
    expect(wrapper.findAll('select')).toHaveLength(2)
    expect(displayedNames(wrapper)).toEqual(['Group 22', 'Group 11'])
  })

  it('uses the order from a later list response', async () => {
    put.mockResolvedValue({ data: chain([55, 11, 22, 33, 44]) })
    const wrapper = mountRow()
    await wrapper.get('[data-test="aggregate-priority-1-55"]').setValue('1')
    await flushPromises()
    await wrapper.setProps({ row: keyRow([22, 11, 33, 44, 55]) })
    expect(displayedNames(wrapper)[0]).toBe('Group 22')
  })

  it('shows no priority controls for fallback or ordinary keys', () => {
    const fallback = mountRow({ ...keyRow([11, 22]), group_chain_mode: 'fallback' })
    const ordinary = mountRow({ ...keyRow([11]), group_chain_mode: 'none', groups: [] })
    expect(fallback.find('[data-test^="aggregate-priority-"]').exists()).toBe(false)
    expect(ordinary.find('[data-test^="aggregate-priority-"]').exists()).toBe(false)
    expect(put).not.toHaveBeenCalled()
  })
})

describe('aggregate priority move boundaries', () => {
  it.each([
    { ids: [11], from: 0, to: 0 },
    { ids: [11, 11], from: 0, to: 1 },
    { ids: [11, -1], from: 0, to: 1 },
    { ids: [11, 22], from: -1, to: 0 },
    { ids: [11, 22], from: 0, to: 2 },
    { ids: [11, 22], from: 0.5, to: 1 }
  ])('rejects an invalid move: $ids / $from → $to', ({ ids, from, to }) => {
    expect(moveAggregateGroupToPriority(ids, from, to)).toBeNull()
  })
})
