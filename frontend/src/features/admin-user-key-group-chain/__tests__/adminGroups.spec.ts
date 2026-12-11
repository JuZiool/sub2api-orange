import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import OrangeAdminUserKeyGroups from '../OrangeAdminUserKeyGroups.vue'
import OrangeAdminKeyGroupEditor from '../OrangeAdminKeyGroupEditor.vue'
import { savingAdminKeys } from '../saveState'
import { deferred, key } from './fixtures'
import type { AdminChainResult } from '../types'

const { update, get, success, failure } = vi.hoisted(() => ({ update: vi.fn(), get: vi.fn(), success: vi.fn(), failure: vi.fn() }))
vi.mock('@/api/orange', () => ({ updateAdminOrangeKeyChain: update, getAdminOrangeKeyChain: get }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: success, showError: failure }) }))
vi.mock('@/i18n', () => ({ i18n: { global: { t: (value: string) => value } } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (value: string) => value }) }))
enableAutoUnmount(afterEach)
beforeEach(() => { vi.clearAllMocks(); savingAdminKeys.clear() })
const stubs = { GroupBadge: true, GroupOptionItem: true, BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' } }
const result = (api_key = key()): AdminChainResult => ({ api_key, auto_granted_group_access: false, fallback_cleared: false })

describe('admin key group operations', () => {
  it('renders a two-member aggregate and persists reordered IDs with the revision', async () => {
    update.mockResolvedValue(result(key(7, 'aggregate', [2, 1])))
    const wrapper = mount(OrangeAdminUserKeyGroups, { props: { apiKey: key() }, global: { stubs } })
    expect(wrapper.findAll('[data-test^="aggregate-priority-"]')).toHaveLength(2)
    expect(wrapper.find('fieldset').exists()).toBe(false)
    await wrapper.get('[data-test="aggregate-priority-7-2"]').setValue('1')
    await flushPromises()
    expect(update).toHaveBeenCalledWith(7, { action: 'replace', mode: 'aggregate', group_ids: [2, 1], expected_revision: 'revision-7' })
    expect(wrapper.emitted('refresh')).toHaveLength(1)
  })

  it('keeps the old priority and reports failure without refresh', async () => {
    update.mockRejectedValue(new Error('permission denied'))
    const wrapper = mount(OrangeAdminUserKeyGroups, { props: { apiKey: key() }, global: { stubs } })
    await wrapper.get('[data-test="aggregate-priority-7-2"]').setValue('1')
    await flushPromises()
    expect((wrapper.get('[data-test="aggregate-priority-7-2"]').element as HTMLSelectElement).value).toBe('2')
    expect(failure).toHaveBeenCalledWith('permission denied')
    expect(success).not.toHaveBeenCalled()
    expect(wrapper.emitted('refresh')).toBeUndefined()
  })

  it('sets and clears fallback through the admin atomic replacement', async () => {
    update.mockResolvedValueOnce(result(key(7, 'fallback'))).mockResolvedValueOnce(result(key(7, 'none', [1])))
    const wrapper = mount(OrangeAdminUserKeyGroups, { props: { apiKey: key(7, 'none', [1]) }, slots: { default: '<button>primary</button>' }, global: { stubs } })
    await wrapper.get('select').setValue('2'); await flushPromises()
    expect(update).toHaveBeenLastCalledWith(7, expect.objectContaining({ mode: 'fallback', group_ids: [1, 2] }))
    await wrapper.get('select').setValue('0'); await flushPromises()
    expect(update).toHaveBeenLastCalledWith(7, expect.objectContaining({ mode: 'none', group_ids: [1] }))
  })

  it('ignores a late save after switching to another key', async () => {
    const pending = deferred<AdminChainResult>()
    update.mockReturnValue(pending.promise)
    const wrapper = mount(OrangeAdminUserKeyGroups, { props: { apiKey: key() }, global: { stubs } })
    await wrapper.get('[data-test="aggregate-priority-7-2"]').setValue('1')
    await wrapper.setProps({ apiKey: key(8) })
    pending.resolve(result(key(7, 'aggregate', [2, 1]))); await flushPromises()
    expect(wrapper.find('[data-test="aggregate-priority-8-1"]').exists()).toBe(true)
    expect(wrapper.emitted('refresh')).toBeUndefined()
    expect(success).not.toHaveBeenCalled()
  })

  it('disables all controls while the legacy primary entry is saving', async () => {
    const wrapper = mount(OrangeAdminUserKeyGroups, { props: { apiKey: key(7, 'fallback') }, slots: { default: '<button>primary</button>' }, global: { stubs } })
    savingAdminKeys.add(7); await flushPromises()
    expect(wrapper.get('fieldset').attributes('disabled')).toBeDefined()
    expect(wrapper.get('select').attributes('disabled')).toBeDefined()
  })

  it('closes aggregate Teleport pickers when the containing list scrolls', async () => {
    const list = document.createElement('div'); document.body.appendChild(list)
    const wrapper = mount(OrangeAdminUserKeyGroups, { attachTo: list, props: { apiKey: key() }, global: { stubs } })
    await wrapper.get('[data-test="aggregate-group-trigger-7-1"]').trigger('click')
    expect(document.querySelector('input[type="text"]')).not.toBeNull()
    list.dispatchEvent(new Event('scroll')); await flushPromises()
    expect(document.querySelector('input[type="text"]')).toBeNull()
    wrapper.unmount(); list.remove()
  })
})

describe('admin full group editor', () => {
  it('blocks save on failed fresh reads and retries with the authoritative revision', async () => {
    const fresh = key(); fresh.orange_group_chain.revision = 'fresh-revision'
    get.mockRejectedValueOnce(new Error('read failed')).mockResolvedValueOnce(fresh)
    const wrapper = mount(OrangeAdminKeyGroupEditor, { props: { show: true, row: key(), saving: false }, global: { stubs } })
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('read failed')
    const save = () => wrapper.findAll('button').find((button) => button.text() === 'common.save')!
    expect(save().attributes('disabled')).toBeDefined()
    await wrapper.get('[role="alert"] button').trigger('click'); await flushPromises()
    await save().trigger('click')
    expect(wrapper.emitted('save')?.[0]).toEqual(['aggregate', [1, 2], 'fresh-revision'])
  })

  it('retains unavailable members until explicitly removed', async () => {
    const fresh = key(); fresh.orange_group_chain.members[1].state = 'missing'; fresh.orange_group_chain.members[1].group = null
    get.mockResolvedValue(fresh)
    const wrapper = mount(OrangeAdminKeyGroupEditor, { props: { show: true, row: key(), saving: false }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('orangeAdminUserKeys.states.missing')
    await wrapper.findAll('button').find((button) => button.text() === 'common.save')!.trigger('click')
    expect(wrapper.emitted('save')?.[0]).toEqual(['aggregate', [1, 2], 'revision-7'])
    await wrapper.findAll('button').filter((button) => button.text() === 'orangeAdminUserKeys.remove')[1].trigger('click')
    expect(wrapper.text()).toContain('orangeAdminUserKeys.removals')
  })
})
