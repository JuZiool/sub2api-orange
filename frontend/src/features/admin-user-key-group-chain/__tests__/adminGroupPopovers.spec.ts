// Orange 特有：使用真实 BaseDialog，覆盖 click.stop 与 Teleport 的交互边界。
import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import UserApiKeysModal from '@/components/admin/user/UserApiKeysModal.vue'
import { group, key } from './fixtures'
import type { AdminUser } from '@/types'

const { list, options, update } = vi.hoisted(() => ({ list: vi.fn(), options: vi.fn(), update: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { users: {}, apiKeys: {}, groups: { getAll: vi.fn(async () => [group(1), group(2), group(3)]) } } }))
vi.mock('@/api/orange', () => ({ getAdminOrangeUserKeys: list, getAdminOrangeKeyGroupOptions: options, updateAdminOrangeKeyChain: update }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn(), showInfo: vi.fn() }) }))
vi.mock('@/i18n', () => ({ i18n: { global: { t: (value: string) => value } } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (value: string) => value }) }))
vi.mock('@/utils/format', () => ({ formatDateTime: () => '2026-12-11' }))

enableAutoUnmount(afterEach)
let host: HTMLDivElement
beforeEach(() => {
  vi.clearAllMocks()
  host = document.createElement('div'); document.body.appendChild(host)
  list.mockResolvedValue({ items: [key(7, 'aggregate', [1, 2, 3]), key(8), key(9, 'none', [1])], pages: 1, total: 3, page: 1, page_size: 100 })
  options.mockResolvedValue(key().orange_group_context)
})
afterEach(() => host.remove())

async function open() {
  const wrapper = mount(UserApiKeysModal, {
    attachTo: host,
    props: { show: false, user: { id: 77, email: 'test@example.com', username: 'test' } as AdminUser },
    // 仅屏蔽过渡动画，保留真实弹窗及其 click.stop 事件边界。
    global: { stubs: { Transition: true, GroupBadge: true, GroupOptionItem: true, Icon: true } }
  })
  await wrapper.setProps({ show: true }); await flushPromises()
  return wrapper
}
const element = (selector: string) => {
  const node = document.querySelector<HTMLElement>(selector)
  expect(node, selector).not.toBeNull()
  return new DOMWrapper(node!)
}
const trigger = (id: number, priority: number) => element(`[data-test="aggregate-group-trigger-${id}-${priority}"]`)
const popovers = () => document.querySelectorAll('.fixed.z-\\[100000020\\]')
const search = () => element('input[placeholder="keys.searchGroup"]')

describe('group popover exclusivity inside the real admin dialog', () => {
  it('closes the previous member picker when another member is clicked', async () => {
    await open()
    await trigger(7, 1).trigger('click')
    expect(document.querySelector('[data-test="aggregate-group-option-7-1-1"]')).not.toBeNull()
    await trigger(7, 2).trigger('click')
    expect(popovers()).toHaveLength(1)
    expect(document.querySelector('[data-test="aggregate-group-option-7-1-1"]')).toBeNull()
    expect(document.querySelector('[data-test="aggregate-group-option-7-2-2"]')).not.toBeNull()
    expect(update).not.toHaveBeenCalled()
  })

  it('keeps only the new picker when switching between key cards', async () => {
    await open()
    await trigger(7, 1).trigger('click')
    await trigger(8, 1).trigger('click')
    expect(popovers()).toHaveLength(1)
    expect(document.querySelector('[data-test="aggregate-group-option-7-1-1"]')).toBeNull()
    expect(document.querySelector('[data-test="aggregate-group-option-8-1-1"]')).not.toBeNull()
  })

  it('closes the old selector when switching between standard and aggregate groups', async () => {
    await open()
    await element('fieldset button').trigger('click')
    expect(popovers()).toHaveLength(1)
    expect(document.querySelector('input[placeholder="keys.searchGroup"]')).toBeNull()
    await trigger(7, 1).trigger('click')
    expect(popovers()).toHaveLength(1)
    expect(document.querySelector('[data-test="aggregate-group-option-7-1-1"]')).not.toBeNull()
    await element('fieldset button').trigger('click')
    expect(popovers()).toHaveLength(1)
    expect(document.querySelector('input[placeholder="keys.searchGroup"]')).toBeNull()
    expect(update).not.toHaveBeenCalled()
  })

  it('preserves search interactions, closes on selection, and toggles the active trigger', async () => {
    await open()
    await trigger(7, 1).trigger('click')
    await search().trigger('click'); await search().setValue('Group 1')
    expect(popovers()).toHaveLength(1)
    await element('[data-test="aggregate-group-option-7-1-1"]').trigger('click')
    expect(popovers()).toHaveLength(0)
    await trigger(7, 1).trigger('click')
    await trigger(7, 1).trigger('click')
    expect(popovers()).toHaveLength(0)
    expect(update).not.toHaveBeenCalled()
  })

  it('closes on dialog content clicks and removes teleports when the dialog closes', async () => {
    const wrapper = await open()
    await trigger(7, 1).trigger('click')
    await element('.modal-title').trigger('click')
    expect(popovers()).toHaveLength(0)
    expect(document.querySelector('[role="dialog"]')).not.toBeNull()
    await element('fieldset button').trigger('click')
    await element('.modal-title').trigger('click')
    expect(popovers()).toHaveLength(0)
    await trigger(8, 1).trigger('click')
    await wrapper.setProps({ show: false }); await flushPromises()
    expect(popovers()).toHaveLength(0)
    expect(document.querySelector('[role="dialog"]')).toBeNull()
  })
})
