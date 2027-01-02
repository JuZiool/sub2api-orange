import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount, RouterLinkStub } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import misc from '@/i18n/locales/zh/misc'
import orangePurchaseGuide from '@/i18n/locales/zh/orangePurchaseGuide'
import CustomPageView from '@/views/user/CustomPageView.vue'
import OrangePurchaseToggle from './OrangePurchaseToggle.vue'

const shop = { id: 'shop', label: '额度购买', url: 'https://shop.example/store?product=5#pay', orange_purchase_guide: true }
const route = reactive({ params: { id: shop.id } })
const auth = reactive({ user: { id: 7, balance: 48.54 }, token: 'test-only', isSimpleMode: false })
vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({}) }))
vi.mock('@/stores', () => ({ useAppStore: () => ({
  publicSettingsLoaded: true,
  cachedPublicSettings: { custom_menu_items: [shop, { ...shop, id: 'bad', url: 'javascript:void(0)' },
    { id: 'docs', url: 'https://docs.example/' }] },
}) }))
vi.mock('@/api/client', () => ({ buildApiUrl: (path: string) => path }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))

const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...misc, orangePurchaseGuide } } })],
  stubs: { RouterLink: RouterLinkStub, Icon: true },
}
enableAutoUnmount(afterEach)
afterEach(() => {
  route.params.id = 'shop'
  auth.isSimpleMode = false
  auth.user.balance = 48.54
})

describe('Orange purchase guide', () => {
  it('uses only the configured store URL, reacts to balance changes and switches back to regular menus', async () => {
    const page = mount(CustomPageView, { global })
    expect(page.find('iframe').exists()).toBe(false)
    expect(page.get('a[target="_blank"]').attributes()).toMatchObject({ href: shop.url, rel: 'noopener noreferrer' })
    expect(page.getComponent(RouterLinkStub).props('to')).toBe('/redeem')
    expect(page.findAll('ol li')).toHaveLength(3)
    expect(page.get('dd').text()).toBe('$48.54')
    auth.user.balance = 0
    await nextTick()
    expect(page.get('dd').text()).toBe('$0.00')
    route.params.id = 'docs'
    await nextTick()
    expect(page.get('iframe').attributes('src')).toContain('https://docs.example/')
  })

  it('blocks unsafe URLs and disables purchases when redemption is unavailable', async () => {
    route.params.id = 'bad'
    const page = mount(CustomPageView, { global })
    expect(page.find('iframe, a[target]').exists()).toBe(false)
    expect(page.text()).toContain(orangePurchaseGuide.unavailable)
    route.params.id = 'shop'
    auth.isSimpleMode = true
    await nextTick()
    expect(page.find('iframe, a').exists()).toBe(false)
    expect(page.text()).toContain(orangePurchaseGuide.simpleMode)
  })

  it('keeps existing menus opt-in', async () => {
    const toggle = mount(OrangePurchaseToggle, { global })
    const input = toggle.get<HTMLInputElement>('input')
    expect(input.element.checked).toBe(false)
    await input.setValue(true)
    expect(toggle.emitted('update:modelValue')).toEqual([[true]])
  })
})
