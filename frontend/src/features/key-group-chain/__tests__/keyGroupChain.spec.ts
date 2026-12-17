import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'

const {
  put,
  get,
  updateKey,
  createKey,
  showError,
  showSuccess,
  showWarning
} = vi.hoisted(() => ({
  put: vi.fn(),
  get: vi.fn(),
  updateKey: vi.fn(),
  createKey: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  showWarning: vi.fn()
}))

vi.mock('@/api', () => ({
  apiClient: { get, put },
  keysAPI: { update: updateKey, create: createKey, list: vi.fn() }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError, showSuccess, showWarning })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key })
  }
})

import FallbackGroupPicker from '../FallbackGroupPicker.vue'
import KeyGroupChainRowCell from '../KeyGroupChainRowCell.vue'
import KeyGroupChainFormFields from '../KeyGroupChainFormFields.vue'
import {
  keyGroupChainForm,
  hydrateKeyGroupChain,
  initKeyGroupChainFormFromKey,
  prepareKeyGroupChainSubmit,
  resetKeyGroupChainForm,
  handleKeyGroupChainGroupChange
} from '../useKeyGroupChain'
import { keysAPI } from '../api'
import {
  aggregateGroupOptionsForPriority,
  replaceAggregateGroupAtPriority
} from '../chain'
import type { ApiKey, Group } from '@/types'
import type { GroupOptionView } from '../types'

const groupOptions: GroupOptionView[] = [
  {
    value: 1,
    label: 'A',
    description: null,
    rate: 1,
    userRate: null,
    peakRateEnabled: false,
    peakStart: '',
    peakEnd: '',
    peakRateMultiplier: 0,
    subscriptionType: 'standard',
    platform: 'anthropic'
  },
  {
    value: 2,
    label: 'B',
    description: null,
    rate: 1,
    userRate: null,
    peakRateEnabled: false,
    peakStart: '',
    peakEnd: '',
    peakRateMultiplier: 0,
    subscriptionType: 'standard',
    platform: 'anthropic'
  },
  {
    value: 3,
    label: 'C',
    description: null,
    rate: 1,
    userRate: null,
    peakRateEnabled: false,
    peakStart: '',
    peakEnd: '',
    peakRateMultiplier: 0,
    subscriptionType: 'standard',
    platform: 'openai'
  }
]

const groups = groupOptions.map((o) => ({ id: o.value, platform: o.platform })) as unknown as Group[]

const row = (overrides: Partial<ApiKey> & Record<string, unknown> = {}): ApiKey =>
  ({
    id: 1,
    group_id: 1,
    group: { id: 1, name: 'A', platform: 'anthropic' },
    groups: [
      { group_id: 1, priority: 1, group: { id: 1, name: 'A', platform: 'anthropic' } },
      { group_id: 2, priority: 2, group: { id: 2, name: 'B', platform: 'anthropic' } }
    ],
    group_chain_mode: 'fallback',
    ...overrides
  }) as unknown as ApiKey

const stubs = {
  GroupBadge: { props: ['name'], template: '<span data-test="badge">{{ name }}</span>' },
  GroupOptionItem: { props: ['name'], template: '<span data-test="option-item">{{ name }}</span>' },
  Icon: { template: '<i />' },
}

describe('fallback picker', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('renders current fallback and picks candidate', async () => {
    const wrapper = mount(FallbackGroupPicker, {
      props: { row: row(), groupOptions, userGroupRates: {} },
      global: { stubs }
    })
    expect(wrapper.get('[data-test="fallback-group-trigger"]').text()).toContain('B')
    await wrapper.get('[data-test="fallback-group-trigger"]').trigger('click')
    await nextTick()
    const items = document.body.querySelectorAll('[data-test="option-item"]')
    // 候选只剩同平台且非主分组的分组 B（当前兜底），再加“不设置兜底分组”行
    expect(Array.from(items).map((el) => el.textContent)).toEqual(['B'])
    const buttons = document.body.querySelectorAll('button')
    const optionButton = Array.from(buttons).find((el) => el.textContent?.includes('B'))
    expect(optionButton).toBeTruthy()
    optionButton!.click()
    await flushPromises()
    // 与当前兜底相同 → 不发请求
    expect(put).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('writes chain when selection changes', async () => {
    put.mockResolvedValue({ data: {} })
    const wrapper = mount(FallbackGroupPicker, {
      props: { row: row(), groupOptions, userGroupRates: {} },
      global: { stubs }
    })
    await wrapper.get('[data-test="fallback-group-trigger"]').trigger('click')
    await nextTick()
    const buttons = document.body.querySelectorAll('button')
    const nullRow = Array.from(buttons).find((el) => el.textContent?.includes('keys.noFallbackGroup'))
    expect(nullRow).toBeTruthy()
    nullRow!.click()
    await flushPromises()
    expect(put).toHaveBeenCalledWith('/keys/1/group-chain', { group_ids: [], mode: 'fallback' })
    expect(showSuccess).toHaveBeenCalledWith('keys.fallbackGroupChangedSuccess')
    wrapper.unmount()
  })
})

describe('aggregate group selection', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('limits candidates to the same platform and subscription type without duplicates', () => {
    const options = [
      ...groupOptions,
      { ...groupOptions[0], value: 4, label: 'D' },
      { ...groupOptions[0], value: 5, label: 'E', subscriptionType: 'flex' }
    ]
    const candidates = aggregateGroupOptionsForPriority(options, [1, 2], 1)
    expect(candidates.map((option) => option.value)).toEqual([2, 4])
  })

  it('replaces one priority in place and rejects duplicate or invalid replacements', () => {
    expect(replaceAggregateGroupAtPriority([1, 2, 4], 1, 5)).toEqual([1, 5, 4])
    expect(replaceAggregateGroupAtPriority([1, 2, 4], 1, 4)).toBeNull()
    expect(replaceAggregateGroupAtPriority([1, 2], 3, 5)).toBeNull()
  })

  it('saves a selected row member while preserving the other priorities', async () => {
    put.mockResolvedValue({ data: {
      api_key_id: 1,
      mode: 'aggregate',
      primary_group_id: 1,
      members: [
        { group_id: 1, priority: 1, group: { id: 1, name: 'A', platform: 'anthropic' } },
        { group_id: 4, priority: 2, group: { id: 4, name: 'D', platform: 'anthropic' } }
      ]
    } })
    const options = [
      ...groupOptions,
      { ...groupOptions[0], value: 4, label: 'D' }
    ]
    const wrapper = mount(KeyGroupChainRowCell, {
      props: {
        row: row({
          group_chain_mode: 'aggregate',
          groups: [
            { group_id: 1, priority: 1, group: { id: 1, name: 'A', platform: 'anthropic' } },
            { group_id: 2, priority: 2, group: { id: 2, name: 'B', platform: 'anthropic' } }
          ]
        }),
        groupOptions: options,
        userGroupRates: {}
      },
      global: { stubs }
    })

    await wrapper.get('[data-test="aggregate-group-trigger-1-2"]').trigger('click')
    await nextTick()
    document.body.querySelector<HTMLButtonElement>('[data-test="aggregate-group-option-1-2-4"]')!.click()
    await flushPromises()

    expect(put).toHaveBeenCalledWith('/keys/1/group-chain', {
      group_ids: [1, 4],
      mode: 'aggregate'
    })
    expect(showSuccess).toHaveBeenCalledWith('orangeKeyGroupChain.groupChangedSuccess')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
    wrapper.unmount()
  })
})

describe('row cell', () => {
  it('renders aggregate chain instead of slot', async () => {
    const wrapper = mount(KeyGroupChainRowCell, {
      props: {
        row: row({ group_chain_mode: 'aggregate', groups: [
          { group_id: 1, priority: 1, group: { id: 1, name: 'A', platform: 'anthropic' } },
          { group_id: 2, priority: 2, group: { id: 2, name: 'B', platform: 'anthropic' } }
        ] }),
        groupOptions,
        userGroupRates: {}
      },
      slots: { default: '<div data-test="primary">primary</div>' },
      global: { stubs }
    })
    expect(wrapper.find('[data-test="aggregate-group-chain-cell"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="primary"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('1')
    expect(wrapper.text()).toContain('2')
  })

  it('renders upstream slot plus fallback picker for normal keys', () => {
    const wrapper = mount(KeyGroupChainRowCell, {
      props: { row: row(), groupOptions, userGroupRates: {} },
      slots: { default: '<div data-test="primary">primary</div>' },
      global: { stubs }
    })
    expect(wrapper.find('[data-test="primary"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="fallback-group-trigger"]').exists()).toBe(true)
  })

  it('renders chain members as returned by the backend without any availability marker', () => {
    const wrapper = mount(KeyGroupChainRowCell, {
      props: {
        row: row({
          group_chain_mode: 'aggregate',
          groups: [
            { group_id: 1, priority: 1, group: { id: 1, name: 'A', platform: 'anthropic' } },
            // 不在分组选项列表里也照常展示（后端已负责剔除无权限成员）
            { group_id: 99, priority: 2, group: { id: 99, name: 'Gone', platform: 'anthropic' } }
          ]
        }),
        groupOptions,
        userGroupRates: {}
      },
      global: { stubs }
    })
    expect(wrapper.text()).toContain('Gone')
    expect(wrapper.find('[data-test="chain-member-unavailable"]').exists()).toBe(false)
  })
})

describe('form fields', () => {
  beforeEach(() => {
    resetKeyGroupChainForm()
    vi.clearAllMocks()
  })

  it('resets the fallback or aggregate choices when changing the provider', async () => {
    const formData = reactive({ group_id: 1 as number | null })
    const wrapper = mount(KeyGroupChainFormFields, {
      props: { formData, groupOptions, formGroupOptions: groupOptions,
        showEdit: false, selectedKey: null, createProvider: 'anthropic' },
      global: { stubs: { ...stubs, Select: true } }
    })
    keyGroupChainForm.fallbackGroupId = 2
    formData.group_id = 2
    await nextTick()
    expect(keyGroupChainForm.fallbackGroupId).toBeNull()
    keyGroupChainForm.fallbackGroupId = 1
    formData.group_id = null
    await wrapper.setProps({ createProvider: 'openai' })
    expect(keyGroupChainForm.fallbackGroupId).toBeNull()
    await wrapper.get('[data-test="aggregate-mode-toggle"]').trigger('click')
    keyGroupChainForm.aggregateGroupIds = [1, 2]
    await wrapper.setProps({ createProvider: 'anthropic' })
    expect(keyGroupChainForm.aggregateGroupIds).toEqual([null, null])
    wrapper.unmount()
  })

  it('toggles aggregate mode and syncs primary group', async () => {
    const formData = reactive({ group_id: 1 as number | null })
    const wrapper = mount(KeyGroupChainFormFields, {
      props: {
        formData,
        groupOptions,
        formGroupOptions: groupOptions,
        showEdit: false,
        selectedKey: null,
        createProvider: 'anthropic'
      },
      slots: { default: '<div data-test="primary-field">primary field</div>' },
      global: {
        stubs: {
          ...stubs,
          Select: { props: ['modelValue', 'options'], template: '<select><slot /></select>' }
        }
      }
    })
    expect(wrapper.find('[data-test="primary-field"]').exists()).toBe(true)
    await wrapper.get('[data-test="aggregate-mode-toggle"]').trigger('click')
    expect(wrapper.find('[data-test="primary-field"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="aggregate-group-chain"]').exists()).toBe(true)
    expect(keyGroupChainForm.aggregateMode).toBe(true)
    expect(keyGroupChainForm.aggregateGroupIds).toEqual([1, null])
    await wrapper.get('[data-test="aggregate-mode-toggle"]').trigger('click')
    expect(keyGroupChainForm.aggregateMode).toBe(false)
    expect(formData.group_id).toBe(1)
  })
})

describe('submit preparation', () => {
  beforeEach(() => {
    resetKeyGroupChainForm()
    vi.clearAllMocks()
  })

  it('does not write a chain for a plain key', async () => {
    const formData = { group_id: 1 as number | null }
    keyGroupChainForm.isEdit = true
    keyGroupChainForm.editKeyId = 1
    expect(prepareKeyGroupChainSubmit(formData, groups, (key) => key)).toBe(true)
    updateKey.mockResolvedValue({ id: 1 })
    put.mockResolvedValue({ data: {} })
    await keysAPI.update(1, { group_id: 1 })
    expect(updateKey).toHaveBeenCalledWith(1, { group_id: 1 })
    expect(put).not.toHaveBeenCalled()
  })

  it('stages the fallback chain without any extra hint', async () => {
    keyGroupChainForm.isEdit = true
    keyGroupChainForm.editKeyId = 1
    keyGroupChainForm.fallbackGroupId = 2
    const formData = { group_id: 1 as number | null }
    expect(prepareKeyGroupChainSubmit(formData, groups, (key) => key)).toBe(true)
    expect(showWarning).not.toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
    updateKey.mockResolvedValue({ id: 1 })
    put.mockResolvedValue({ data: {} })
    await keysAPI.update(1, { group_id: 1 })
    expect(updateKey).toHaveBeenCalledWith(1, {
      group_id: 1, orange_group_chain: { group_ids: [1, 2], mode: 'fallback' }
    })
    expect(put).not.toHaveBeenCalled()
  })

  it('rejects duplicate aggregate groups', () => {
    keyGroupChainForm.aggregateMode = true
    keyGroupChainForm.aggregateGroupIds = [1, 1]
    expect(prepareKeyGroupChainSubmit({ group_id: 1 }, groups, (key) => key)).toBe(false)
    expect(showError).toHaveBeenCalledWith('keys.aggregateGroupDuplicate')
  })

  it('clears incompatible fallback when primary group changes', async () => {
    updateKey.mockResolvedValue({ id: 1 })
    put.mockResolvedValue({ data: {} })
    const refresh = vi.fn()
    const handled = await handleKeyGroupChainGroupChange(
      row({ groups: [
        { group_id: 1, priority: 1 },
        { group_id: 2, priority: 2, group: { id: 2, name: 'B', platform: 'anthropic' } }
      ] }),
      3,
      groups,
      refresh,
      (key) => key
    )
    expect(handled).toBe(true)
    expect(updateKey).not.toHaveBeenCalled()
    expect(put).toHaveBeenCalledWith('/keys/1/group-chain', { group_ids: [3], mode: 'fallback' })
    expect(showSuccess).toHaveBeenCalledWith('keys.groupChangedFallbackClearedSuccess')
    expect(refresh).toHaveBeenCalled()
  })
})

describe('auto chain update', () => {
  beforeEach(() => {
    resetKeyGroupChainForm()
    vi.clearAllMocks()
  })

  it('hydrates the chain the backend already pruned, without any prompt', async () => {
    get.mockResolvedValue({
      data: {
        api_key_id: 1,
        mode: 'aggregate',
        primary_group_id: 1,
        // 后端已把无权限成员剔除，链上只剩仍可用的两组
        members: [
          { group_id: 1, priority: 1 },
          { group_id: 2, priority: 2 }
        ],
        auto_pruned_group_ids: [99, 88],
        auto_pruned_groups: [{ group_id: 99, name: '已下线分组' }],
        auto_promoted_group_id: 0
      }
    })
    const setPrimary = vi.fn()
    await hydrateKeyGroupChain(row(), () => true, setPrimary)
    expect(keyGroupChainForm.aggregateMode).toBe(true)
    expect(keyGroupChainForm.aggregateGroupIds).toEqual([1, 2])
    expect(setPrimary).toHaveBeenCalledWith(1)
    // 站长要求静默自愈：不弹任何提示
    expect(showWarning).not.toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
  })

  it('hydrates a promoted primary group without any prompt', async () => {
    get.mockResolvedValue({
      data: {
        api_key_id: 1,
        mode: 'aggregate',
        primary_group_id: 2,
        members: [
          { group_id: 2, priority: 1 },
          { group_id: 3, priority: 2 }
        ],
        auto_pruned_group_ids: [],
        auto_promoted_group_id: 2
      }
    })
    const setPrimary = vi.fn()
    await hydrateKeyGroupChain(row(), () => true, setPrimary)
    expect(keyGroupChainForm.aggregateGroupIds).toEqual([2, 3])
    expect(setPrimary).toHaveBeenCalledWith(2)
    expect(showWarning).not.toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
  })
})

describe('Orange group chain form regressions', () => {
  beforeEach(() => {
    resetKeyGroupChainForm()
    vi.clearAllMocks()
  })

  it('preserves an unavailable fallback when only the name changes', async () => {
    initKeyGroupChainFormFromKey(row())
    get.mockResolvedValueOnce({ data: { mode: 'fallback', members: [{ group_id: 1, priority: 1 }] } })
    await hydrateKeyGroupChain(row(), () => true, vi.fn())
    expect(prepareKeyGroupChainSubmit({ group_id: 1 }, groups, (key) => key)).toBe(true)
    await keysAPI.update(1, { name: 'renamed', group_id: 1 })
    expect(updateKey).toHaveBeenCalledWith(1, { name: 'renamed' })
    expect(put).not.toHaveBeenCalled()
  })

  it('ignores a late response after the user switches to aggregate', async () => {
    get.mockResolvedValueOnce({ data: { mode: 'fallback', members: [] } })
    const wrapper = mount(KeyGroupChainFormFields, {
      props: { formData: { group_id: 1 }, groupOptions, formGroupOptions: groupOptions,
        showEdit: true, selectedKey: row(), createProvider: 'anthropic' },
      global: { stubs: { ...stubs, Select: true } }
    })
    await wrapper.get('[data-test="aggregate-mode-toggle"]').trigger('click')
    await flushPromises()
    expect(keyGroupChainForm.aggregateMode).toBe(true)
    wrapper.unmount()
  })

  it('creates aggregate keys in one request and keeps the priority order', async () => {
    keyGroupChainForm.aggregateMode = true
    keyGroupChainForm.aggregateGroupIds = [2, 1]
    const formData = { group_id: 1 }
    expect(prepareKeyGroupChainSubmit(formData, groups, (key) => key)).toBe(true)
    await keysAPI.create('aggregate', formData.group_id)
    expect(createKey).toHaveBeenCalledTimes(1)
    expect(createKey.mock.calls[0][1]).toBe(2)
    expect(createKey.mock.calls[0][8]).toEqual({ group_ids: [2, 1], mode: 'aggregate' })
    expect(put).not.toHaveBeenCalled()
  })

  it('does not apply a previous response after reopening the same key', async () => {
    initKeyGroupChainFormFromKey(row())
    get.mockResolvedValueOnce({ data: { mode: 'fallback', members: [] } })
    const setPrimary = vi.fn()
    const previous = hydrateKeyGroupChain(row(), () => true, setPrimary)
    resetKeyGroupChainForm()
    initKeyGroupChainFormFromKey(row())
    await previous
    expect(setPrimary).not.toHaveBeenCalled()
    expect(keyGroupChainForm.fallbackGroupId).toBe(2)
  })

  it('prevents balance and subscription groups from being mixed in both modes', () => {
    const mixed = [{ ...groups[0], subscription_type: 'standard' }, { ...groups[1], subscription_type: 'subscription' }] as Group[]
    keyGroupChainForm.fallbackGroupId = 2
    expect(prepareKeyGroupChainSubmit({ group_id: 1 }, mixed, (key) => key)).toBe(false)
    keyGroupChainForm.aggregateMode = true
    keyGroupChainForm.aggregateGroupIds = [1, 2]
    expect(prepareKeyGroupChainSubmit({ group_id: 1 }, mixed, (key) => key)).toBe(false)
  })

  it('propagates atomic update errors and allows an explicit clear to be retried', async () => {
    initKeyGroupChainFormFromKey(row())
    keyGroupChainForm.fallbackGroupId = null
    updateKey.mockRejectedValueOnce(new Error('denied'))
    expect(prepareKeyGroupChainSubmit({ group_id: 1 }, groups, (key) => key)).toBe(true)
    await expect(keysAPI.update(1, { group_id: 1 })).rejects.toThrow('denied')
    expect(updateKey).toHaveBeenCalledWith(1, {
      group_id: 1, orange_group_chain: { group_ids: [1], mode: 'fallback' }
    })
    expect(put).not.toHaveBeenCalled()
    expect(showSuccess).not.toHaveBeenCalled()
    updateKey.mockResolvedValueOnce({ id: 1 })
    expect(prepareKeyGroupChainSubmit({ group_id: 1 }, groups, (key) => key)).toBe(true)
    await keysAPI.update(1, { group_id: 1 })
    expect(updateKey).toHaveBeenCalledTimes(2)
    expect(updateKey.mock.calls[1]).toEqual(updateKey.mock.calls[0])
  })

  it('does not change the primary separately or claim success when the list write fails', async () => {
    put.mockRejectedValueOnce(new Error('failed'))
    const refresh = vi.fn()
    const mixed = [groups[0], { ...groups[1], subscription_type: 'subscription' }, { ...groups[0], id: 3, subscription_type: 'standard' }] as Group[]
    await handleKeyGroupChainGroupChange(row(), 3, mixed, refresh, (key) => key)
    expect(put).toHaveBeenCalledWith('/keys/1/group-chain', { group_ids: [3], mode: 'fallback' })
    expect(updateKey).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledTimes(1)
    expect(showSuccess).not.toHaveBeenCalled()
    expect(refresh).not.toHaveBeenCalled()
  })
})
