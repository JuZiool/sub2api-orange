import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import { routeLocationKey } from 'vue-router'
import HomeView from '@/views/HomeView.vue'
import AuthLayout from '@/components/layout/AuthLayout.vue'
import { isAstraEntry } from '../entry'

const { app, auth } = vi.hoisted(() => ({
  app: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Nebula', siteLogo: '/nebula.svg', docUrl: '',
    publicSettingsLoaded: true, fetchPublicSettings: vi.fn()
  },
  auth: { isAuthenticated: false, isAdmin: false, checkAuth: vi.fn() }
}))
vi.mock('@/stores', () => ({ useAppStore: () => app, useAuthStore: () => auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/i18n', () => ({ setLocale: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' }, t: (key: string) => key }) }))

function context(name: string) {
  return {
    provide: { [routeLocationKey as symbol]: { name } },
    stubs: { RouterLink: RouterLinkStub, LocaleSwitcher: true, Icon: true }
  }
}

function home(settings = {}) {
  app.cachedPublicSettings = settings
  return mount(HomeView, { global: context('Home') })
}

describe('Orange 黑洞入口', () => {
  beforeEach(() => {
    app.cachedPublicSettings = {}
    auth.isAuthenticated = false
    auth.isAdmin = false
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it('only opts in the three entry routes for the selected theme', () => {
    for (const name of ['Home', 'Login', 'Register']) {
      expect(isAstraEntry(name, 'astra')).toBe(true)
      for (const theme of ['', 'off', 'other']) expect(isAstraEntry(name, theme)).toBe(false)
    }
    for (const name of [undefined, 'ForgotPassword', 'EmailVerify', 'Dashboard']) {
      expect(isAstraEntry(name, 'astra')).toBe(false)
    }
  })

  it('keeps custom HTML, URL and compact mode ahead of the default theme', () => {
    const html = home({ home_content: '<p id="user-home">Hello</p>', compact_home_enabled: true })
    expect(html.get('#user-home').text()).toBe('Hello')
    const url = home({ home_content: ' https://example.org/ ' })
    expect(url.get('iframe').attributes('src')).toBe('https://example.org/')
    const compact = home({ compact_home_enabled: true, home_content: '  ' })
    expect(compact.get('[data-testid="compact-home"]').exists()).toBe(true)
    for (const page of [html, url, compact]) expect(page.find('.sky').exists()).toBe(false)
  })

  it.each([
    [false, false, '/login'], [true, false, '/dashboard'], [true, true, '/admin/dashboard']
  ] as const)('routes visitors, users and admins to the correct destination: %s, %s', (signedIn, admin, path) => {
    auth.isAuthenticated = signedIn
    auth.isAdmin = admin
    const page = home({ site_name: 'Other site', site_logo: '/other.png', registration_enabled: true,
      model_plaza_enabled: true, model_plaza_require_auth: true, doc_url: 'javascript:invalid' })
    expect(page.get('.brand').text()).toBe('Other site')
    expect(page.get('.brand img').attributes('src')).toBe('/other.png')
    expect(page.find('[name="oj-scene"], [popover], .terminal-container, a[target="_blank"]').exists()).toBe(false)
    const links = page.findAllComponents(RouterLinkStub).map(link => link.props('to'))
    expect(links).toContain(path)
    expect(links.includes('/register')).toBe(!signedIn)
    expect(links.includes('/model-plaza')).toBe(signedIn)
  })

  it('hides registration when disabled and uses the star mark without a valid logo', () => {
    const page = home({ site_logo: 'javascript:invalid', registration_enabled: false })
    expect(page.find('.brand img').exists()).toBe(false)
    expect(page.get('.brand svg').exists()).toBe(true)
    expect(page.findAllComponents(RouterLinkStub).map(link => link.props('to'))).not.toContain('/register')
  })

  it.each(['Login', 'Register', 'ForgotPassword', 'EmailVerify'])('preserves native slots and scopes layout: %s', name => {
    const page = mount(AuthLayout, {
      global: context(name), slots: { default: '<form id="native" />', footer: '<a id="switch">Switch</a>' }
    })
    const themed = name === 'Login' || name === 'Register'
    expect(page.find('.sky').exists()).toBe(themed)
    expect(page.find('.card-glass').exists()).toBe(!themed)
    expect(page.findAll('#native')).toHaveLength(1)
    expect(page.get('#switch').text()).toBe('Switch')
    if (themed) {
      expect(page.get('.brand').text()).toBe(app.siteName)
      expect(page.get('.brand img').attributes('src')).toBe(app.siteLogo)
    }
  })
})
