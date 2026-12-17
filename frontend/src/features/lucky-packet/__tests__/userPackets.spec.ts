import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/orangeLuckyPacket'
import UserPackets from '../UserPackets.vue'
import PacketRecords from '../PacketRecords.vue'
import PacketSettings from '../PacketSettings.vue'

const { api, copy, refresh } = vi.hoisted(() => ({
  api: { limits: vi.fn(), list: vi.fn(), send: vi.fn(), detail: vi.fn(), settings: vi.fn(), save: vi.fn() },
  copy: vi.fn(), refresh: vi.fn().mockResolvedValue(undefined)
}))
vi.mock('../api/orange', () => ({ packetApi: api }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 100, balance: 10 }, refreshUser: refresh }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn() }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))

const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zh, common: { noData: '暂无数据' } } } })],
  stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /></div>' }, Icon: true }
}
const limits = { enabled: true, max_cents: 1000, daily_cents: 3000, max_shares: 100 }
const packet = { id: 27, source: 'user', state: 'open', total_cents: 333, shares: 3, used: 1,
  claimed_cents: 100, refunded_cents: 0, created_at: '2026-12-17T01:00:00Z', expires_at: '2026-12-18T01:00:00Z' }

beforeEach(() => {
  vi.clearAllMocks()
  sessionStorage.clear()
  api.limits.mockResolvedValue({ ...limits, available_cents: 3000, has_history: false })
})

describe('User-funded packets', () => {
  it('keeps the request key across a timeout and reload, then fetches the original code', async () => {
    api.send.mockRejectedValueOnce(new Error('timeout')).mockResolvedValue({ id: 27 })
    api.detail.mockResolvedValue({ ...packet, code: 'HB-SHARE' })
    const view = mount(UserPackets, { global })
    await flushPromises()
    await view.get('button').trigger('click')
    const [amount, shares] = view.findAll('input')
    await amount.setValue('3.33')
    await shares.setValue('3')
    await view.get('form').trigger('submit')
    expect(api.send).not.toHaveBeenCalled()
    expect(view.text()).toContain('$6.67')
    await view.findAll('button').find(b => b.text() === '确认扣款并发出')!.trigger('click')
    await flushPromises()
    expect(view.text()).toContain('重试原请求')
    view.unmount()
    const retry = mount(UserPackets, { global })
    await flushPromises()
    await retry.get('button').trigger('click')
    await retry.findAll('button').find(b => b.text() === '重试原请求')!.trigger('click')
    await flushPromises()
    expect(api.send.mock.calls[0]).toEqual([333, 3, expect.any(String)])
    expect(api.send.mock.calls[1]).toEqual(api.send.mock.calls[0])
    expect(retry.text()).toContain('HB-SHARE')
    expect(sessionStorage.length).toBe(0)
    expect(refresh).toHaveBeenCalled()
  })

  it('keeps history accessible after closing new sends', async () => {
    api.limits.mockResolvedValue({ ...limits, enabled: false, has_history: true })
    const view = mount(UserPackets, { global })
    await flushPromises()
    expect(view.text()).toBe('我发出的')
  })

  it('looks up email and never offers an admin the user share code', async () => {
    const p = { ...packet, email: 'alice@example.com', sender_id: 99881 }
    api.list.mockResolvedValue({ items: [p], more: false })
    api.detail.mockResolvedValue({ ...p, claims: [{ email: 'bob@example.com', cents: 100, claimed_at: packet.created_at }] })
    const view = mount(PacketRecords, { props: { admin: true }, global })
    await flushPromises()
    await view.findAll('input')[1].setValue(p.email)
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(true, expect.objectContaining({ email: p.email }))
    await view.get('article button').trigger('click')
    expect(copy).toHaveBeenCalledWith(p.email)
    await view.findAll('button').find(b => b.text() === '详情')!.trigger('click')
    await flushPromises()
    expect(view.text()).toContain('bob@example.com')
    expect(view.text()).not.toContain('99881')
    expect(view.text()).not.toContain('复制红包码')
  })

  it('saves all settings together and rejects an inconsistent daily limit', async () => {
    api.settings.mockResolvedValue(limits)
    const view = mount(PacketSettings, { global })
    await flushPromises()
    const [enabled, max, daily] = view.findAll('input')
    await enabled.setValue(false)
    await max.setValue('9.99')
    await daily.setValue('9.98')
    await view.get('form').trigger('submit')
    expect(api.save).not.toHaveBeenCalled()
    await daily.setValue('20')
    await view.get('form').trigger('submit')
    expect(api.save).toHaveBeenCalledWith({ ...limits, enabled: false, max_cents: 999, daily_cents: 2000 })
  })
})
