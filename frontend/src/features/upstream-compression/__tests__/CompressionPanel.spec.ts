import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import type { Account } from '@/types'
import zh from '@/i18n/locales/zh/orangeUpstreamCompression'
import CompressionPanel from '../CompressionPanel.vue'
import { summarize } from '../types'

const api = vi.hoisted(() => ({ read: vi.fn(), test: vi.fn(), apply: vi.fn(), stats: vi.fn() }))
vi.mock('@/api/orange', () => ({ compressionAPI: () => api }))

const account = { id: 5, platform: 'openai', type: 'apikey', proxy_id: null } as Account
function panel(a = account) {
  return mount(CompressionPanel, {
    props: { account: a, selectedModel: 'test-text' },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] }
  })
}
const policy = { version: 0, mode: 'inherit', results: { zstd: {}, gzip: {} } }
afterEach(() => vi.resetAllMocks())

describe('upstream compression', () => {
  it('computes weighted traffic savings and excludes incomplete samples', () => {
    expect(summarize([
      { encoding: 'zstd', count: 1, raw: 2048, sent: 768 },
      { encoding: 'identity', count: 1, raw: 3072, sent: 3072 },
      { encoding: 'excluded', count: 1, raw: 65536, sent: 20 }
    ])).toEqual({ raw: 5120, sent: 3840, saved: 1280, percent: '25.0%', valid: 2, compressed: 1, excluded: 1 })
    expect(summarize([]).percent).toBe('—')
    expect(summarize([{ encoding: 'zstd', count: 1, raw: 100000, sent: 99999 }]).percent).toBe('<0.1%')
  })

  it('does not mount on OAuth or unsupported protocols', () => {
    for (const a of [{ ...account, type: 'oauth' }, { ...account, platform: 'gemini' }]) {
      const w = panel(a as Account)
      expect(w.find('details').exists()).toBe(false)
      w.unmount()
    }
  })

  it('blocks a test when the edited URL is unsaved', async () => {
    const w = panel()
    await w.setProps({ baseUrl: 'https://changed.example.test' })
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    expect(w.text()).toContain('请先保存账号')
    expect(api.read).not.toHaveBeenCalled()
    w.unmount()
  })

  it.each(['auto', 'zstd', 'gzip'])('applies %s with no model, no test and no fabricated pass', async (mode) => {
    api.read.mockResolvedValue({ policy })
    const codec = mode === 'gzip' ? 'gzip' : 'zstd'
    api.apply.mockResolvedValue({ policy: { ...policy, version: 1, mode, results: { ...policy.results, [codec]: { enabled: true } } } })
    const w = panel()
    await w.setProps({ selectedModel: '' })
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    await flushPromises()
    expect(w.get('details details').element.open).toBe(false)
    expect(w.get('input').element.value).toBe('')
    expect(w.get(`option[value=${mode}]`).attributes('disabled')).toBeUndefined()
    await w.get('select[aria-label="压缩策略"]').setValue(mode)
    await w.get('button.btn-primary').trigger('click')
    await flushPromises()
    expect(api.test).not.toHaveBeenCalled()
    expect(api.apply).toHaveBeenCalledWith('responses', mode, 0, expect.any(AbortSignal))
    expect(w.text()).toContain('未测试 · 已启用')
    w.unmount()
  })

  it('keeps rejected codecs blocked while allowing an untested alternative', async () => {
    api.read.mockResolvedValue({ policy: { ...policy, results: { zstd: { result: 'rejected', rejected: true }, gzip: {} } } })
    const w = panel()
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    await flushPromises()
    expect(w.get('option[value=zstd]').attributes('disabled')).toBeDefined()
    expect(w.get('option[value=gzip]').attributes('disabled')).toBeUndefined()
    expect(w.get('option[value=auto]').attributes('disabled')).toBeUndefined()
    expect(w.text()).toContain('明确拒绝的算法')
    w.unmount()
  })

  it('only tests on demand and applies a server-approved result separately', async () => {
    api.read.mockResolvedValue({ policy })
    const tested = { ...policy, version: 1, results: { zstd: { result: 'passed' }, gzip: {} } }
    api.test.mockResolvedValue({ policy: tested, attempts: [{ encoding: 'zstd', raw: 245, sent: 149, result: 'passed' }] })
    api.apply.mockResolvedValue({ policy: { ...tested, version: 2, mode: 'auto' } })
    api.stats.mockResolvedValue([{ encoding: 'zstd', count: 1, raw: 1024, sent: 512 }])
    const w = panel()
    const click = (label: string) => w.findAll('button').find(b => b.text() === label)!.trigger('click')
    expect(api.read).not.toHaveBeenCalled()
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    await flushPromises()
    expect(api.read).toHaveBeenCalledWith('responses', expect.any(AbortSignal))
    expect(w.get('option[value=zstd]').attributes('disabled')).toBeUndefined()
    expect(api.test).not.toHaveBeenCalled()
    w.get('details details').element.open = true
    await w.get('details details').trigger('toggle')
    await click('快速测试')
    await flushPromises()
    expect(api.test).toHaveBeenCalledWith('responses', 'auto', 0, 'test-text', expect.any(AbortSignal))
    expect(w.text()).toContain('245 B → 149 B')
    expect(api.apply).not.toHaveBeenCalled()
    await click('应用策略')
    await flushPromises()
    expect(api.apply).toHaveBeenCalledWith('responses', 'auto', 1, expect.any(AbortSignal))
    await click('近 7 天')
    await flushPromises()
    expect(api.stats).toHaveBeenCalledWith(168, expect.any(AbortSignal))
    expect(w.text()).toContain('50.0%')
    w.unmount()
  })
})
