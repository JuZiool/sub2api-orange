import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import zh from '@/i18n/locales/zh/orangeLuckyPacket'
import en from '@/i18n/locales/en/orangeLuckyPacket'
import PacketManager from '../PacketManager.vue'
import PacketReceipt from '../PacketReceipt.vue'
import { packetCents, packetErrorKey, successKey } from '../packet'
import { createPacket, recentPackets } from '../api/orange'

vi.mock('../api/orange', () => ({ createPacket: vi.fn(), recentPackets: vi.fn() }))
const copy = vi.fn()
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))

const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zh, common: { noData: '暂无数据' } }, en } })],
  stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /></div>' }, Icon: true }
}

describe('Orange lucky packet', () => {
  it('converts exact cents and rejects invalid amounts', () => {
    expect(['10.01', '0.29', '0.1', '.5', '1000000'].map(packetCents)).toEqual([1001, 29, 10, 50, 100000000])
    expect(['0.001', '1e2', '-1', '1000000.01', ''].map(packetCents)).toEqual([0, 0, 0, 0, 0])
  })

  it('loads only when opened, validates shares and reuses the same key after timeout', async () => {
    vi.mocked(recentPackets).mockResolvedValue([])
    vi.mocked(createPacket).mockRejectedValueOnce(new Error('timeout')).mockResolvedValue({
      code: 'HB-EXAMPLE', total_cents: 29, shares: 2, remaining: 2, expires_at: '2099-01-01T00:00:00Z'
    })
    const view = mount(PacketManager, { global })
    expect(recentPackets).not.toHaveBeenCalled()
    await view.get('button').trigger('click')
    await flushPromises()
    const [amount, shares] = view.findAll('input')
    await amount.setValue('0.29')
    await shares.setValue('30')
    await view.get('form').trigger('submit')
    expect(createPacket).not.toHaveBeenCalled()
    await shares.setValue('2')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(view.text()).toContain(zh.orangePacket.failed)
    await view.get('form').trigger('submit')
    await flushPromises()
    const calls = vi.mocked(createPacket).mock.calls
    expect(calls[0]).toEqual([29, 2, expect.any(String)])
    expect(calls[1]).toEqual(calls[0])
    expect(view.text()).toContain('HB-EXAMPLE')
    await view.get('li button').trigger('click')
    expect(copy).toHaveBeenCalledWith('HB-EXAMPLE')
    view.unmount()
  })

  it('distinguishes first payout, repeat, empty and expired results', async () => {
    const result = { type: 'orange_packet', value: 1.2 }
    const receipt = mount(PacketReceipt, { props: { result }, global })
    expect(receipt.text()).toContain('1.20')
    expect(receipt.text()).toContain(zh.orangePacket.credited)
    await receipt.setProps({ result: { ...result, repeated: true } })
    expect(receipt.text()).toContain(zh.orangePacket.previous)
    expect(receipt.text()).not.toContain(zh.orangePacket.credited)
    expect(packetErrorKey('ORANGE_PACKET_EMPTY')).toBe('orangePacket.empty')
    expect(packetErrorKey('ORANGE_PACKET_EXPIRED')).toBe('orangePacket.expired')
    expect(packetErrorKey()).toBe('redeem.failedToRedeem')
    expect(successKey({ type: 'balance', value: 1 })).toBe('redeem.codeRedeemSuccess')
    receipt.unmount()
  })
})
