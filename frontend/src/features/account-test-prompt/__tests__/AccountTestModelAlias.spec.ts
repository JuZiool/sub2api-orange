import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import AccountTestModal from '@/components/admin/account/AccountTestModal.vue'
import { ORANGE_ACCOUNT_TEST_PROMPT_STORAGE_KEY } from '@/composables/useOrangeAccountTestPrompt'
import type { Account } from '@/types'

const getAvailableModels = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin', () => ({ adminAPI: { accounts: { getAvailableModels } } }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

enableAutoUnmount(afterEach)
afterEach(() => {
  localStorage.removeItem(ORANGE_ACCOUNT_TEST_PROMPT_STORAGE_KEY)
  vi.unstubAllGlobals()
})

const alias = { paint: ' gpt-image-2 ' }
const patterns = { '*': 'gpt-5.5', 'paint-*': 'gpt-image-2', 'paint-chat': 'gpt-5.5' }
const passthrough = { openai_passthrough: true }
const filtered = { ...passthrough, openai_passthrough_model_filter: true }
it.each([
  { name: '普通生图别名', model: 'paint', mapping: alias, extra: {}, image: true },
  { name: '手动输入匹配最长前缀', model: 'paint-cat', mapping: patterns, extra: {}, image: true, manual: true },
  { name: '精确文本别名优先于生图通配符', model: 'paint-chat', mapping: patterns, extra: {}, image: false },
  { name: '筛选透传忽略生图通配符', model: 'paint-cat', mapping: patterns, extra: filtered, image: false },
  { name: '透传忽略旧映射', model: 'paint', mapping: alias, extra: passthrough, image: false },
  { name: '透传筛选只使用公开名', model: 'paint', mapping: alias, extra: filtered, image: false },
  { name: '旧透传开关', model: 'paint', mapping: alias, extra: { openai_oauth_passthrough: true }, image: false },
  { name: '无映射的文本模型', model: 'paint', mapping: undefined, extra: {}, image: false },
  { name: '无映射的生图模型', model: 'gpt-image-2', mapping: undefined, extra: {}, image: true },
  { name: '图片名称映射到文本', model: 'gpt-image-2', mapping: { 'gpt-image-2': 'gpt-5.5' }, extra: {}, image: false }
])('$name 时只发送对应的提示词', async ({ model, mapping, extra, image, manual }) => {
  localStorage.setItem(ORANGE_ACCOUNT_TEST_PROMPT_STORAGE_KEY, '已记忆的文本')
  getAvailableModels.mockResolvedValue(manual ? [] : [{ id: model, display_name: model }])
  const send = vi.fn<typeof fetch>().mockResolvedValue(new Response('data: {"type":"test_complete","success":true}\n'))
  vi.stubGlobal('fetch', send)
  const wrapper = mount(AccountTestModal, {
    props: {
      show: false,
      account: {
        id: 1, platform: 'openai', type: 'apikey', extra,
        credentials: { model_mapping: mapping }
      } as Account
    },
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Icon: true, CompressionPanel: true
      }
    }
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  if (manual) {
    await wrapper.get('button.select-trigger').trigger('click')
    await flushPromises()
    const search = document.body.querySelector<HTMLInputElement>('.select-search-input')!
    search.value = model
    search.dispatchEvent(new Event('input'))
    await flushPromises()
    document.body.querySelector<HTMLElement>('.select-option')!.click()
    await flushPromises()
  }

  expect(wrapper.findAll('textarea')).toHaveLength(1)
  const textField = wrapper.find('[data-test="orange-test-prompt-field"]')
  expect(textField.exists()).toBe(!image)
  if (image) await wrapper.get('textarea').setValue('画一只猫')
  await wrapper.findAll('button').find(button => button.text() === 'admin.accounts.startTest')!.trigger('click')
  await flushPromises()
  expect(send).toHaveBeenCalledOnce()
  expect(JSON.parse(String(send.mock.calls[0][1]?.body))).toEqual({
    model_id: model, mode: 'default', prompt: image ? '画一只猫' : '已记忆的文本'
  })
  expect(localStorage.getItem(ORANGE_ACCOUNT_TEST_PROMPT_STORAGE_KEY)).toBe('已记忆的文本')
})
