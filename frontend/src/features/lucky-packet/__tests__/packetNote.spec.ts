import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'
import en from '@/i18n/locales/en/orangeLuckyPacket'
import zh from '@/i18n/locales/zh/orangeLuckyPacket'
import PacketNote from '../PacketNote.vue'

const receipt = { type: 'admin_balance', status: 'used', notes: '拼手气红包 #1' }

function render(row: { type: string; status: string; notes?: string | null }, locale = 'zh') {
  return mount(PacketNote, {
    props: { row },
    global: {
      plugins: [createI18n({ legacy: false, locale, messages: { zh, en } })],
      stubs: { Icon: true }
    }
  })
}

describe('PacketNote', () => {
  it('shows the saved packet number and follows row changes', async () => {
    const view = render(receipt)
    expect(view.text()).toBe('拼手气红包 #1')
    await view.setProps({ row: { ...receipt, notes: '拼手气红包 #128' } })
    expect(view.text()).toBe('拼手气红包 #128')
    await view.setProps({ row: { ...receipt, notes: '手动充值' } })
    expect(view.text()).toBe('')
  })

  it('localizes the label and keeps the number', () => {
    expect(render(receipt, 'en').text()).toBe('Lucky packet #1')
  })

  it.each([
    { ...receipt, type: 'balance' },
    { ...receipt, status: 'unused' },
    { ...receipt, notes: null },
    { ...receipt, notes: '拼手气红包 #1 补偿' }
  ])('does not label unrelated records %o', row => {
    expect(render(row).text()).toBe('')
  })
})
